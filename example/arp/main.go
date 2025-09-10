package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/nvshinde/go-nw-stack/pkg/arp"
	"github.com/nvshinde/go-nw-stack/pkg/ethernet"
	stackip "github.com/nvshinde/go-nw-stack/pkg/ip"
	stacknet "github.com/nvshinde/go-nw-stack/pkg/net"
	"github.com/nvshinde/go-nw-stack/pkg/raw/pfpacket"
)

type ipv4Interface struct {
	dev *stacknet.Device
	ip  stackip.Address
}

func (i *ipv4Interface) Type() stacknet.EthernetType {
	return stacknet.EthernetTypeIP
}

func (i *ipv4Interface) Address() stacknet.ProtocolAddress {
	return i.ip
}

func (i *ipv4Interface) Device() *stacknet.Device {
	return i.dev
}

// Tx is not used by ARP (ARP sends via dev.Tx on EthernetTypeARP),
// so we just stub it out here.
func (i *ipv4Interface) Tx(proto stacknet.ProtocolNumber, data []byte, dst stacknet.ProtocolAddress) error {
	return fmt.Errorf("ipv4Interface.Tx not implemented (not needed for ARP example)")
}

// parseIPv4 converts "192.168.1.10" to stackip.Address.
func parseIPv4(s string) (stackip.Address, error) {
	ip := net.ParseIP(s)
	if ip == nil {
		return stackip.EmptyAddress, fmt.Errorf("invalid IPv4 address: %s", s)
	}
	ip = ip.To4()
	if ip == nil {
		return stackip.EmptyAddress, fmt.Errorf("not an IPv4 address: %s", s)
	}
	var addr stackip.Address
	copy(addr[:], ip)
	return addr, nil
}

func main() {
	ifaceName := flag.String("iface", "eth0", "interface to bind PF_PACKET socket to")
	srcIPStr := flag.String("src", "192.168.1.10", "local IPv4 address to use in ARP (must be on same L2 segment)")
	dstIPStr := flag.String("dst", "192.168.1.1", "target IPv4 address to resolve via ARP")
	flag.Parse()

	rawDev, err := pfpacket.NewPFPacket(*ifaceName)
	if err != nil {
		log.Fatalf("NewPFPacket(%q) failed: %v", *ifaceName, err)
	}
	defer rawDev.Close()

	ethDev, err := ethernet.NewDevice(rawDev)
	if err != nil {
		log.Fatalf("ethernet.NewDevice failed: %v", err)
	}

	log.Printf("link dev=%s hwaddr=%s", ethDev.Name(), ethDev.Address().String())

	netDev, err := stacknet.RegisterDevice(ethDev)
	if err != nil {
		log.Fatalf("net.RegisterDevice failed: %v", err)
	}
	defer netDev.Shutdown()

	srcIP, err := parseIPv4(*srcIPStr)
	if err != nil {
		log.Fatalf("parse src ip failed: %v", err)
	}
	iface := &ipv4Interface{
		dev: netDev,
		ip:  srcIP,
	}
	netDev.RegisterInterface(iface)

	dstIP, err := parseIPv4(*dstIPStr)
	if err != nil {
		log.Fatalf("parse dst ip failed: %v", err)
	}

	log.Printf("resolving ARP: %s -> hwaddr on dev=%s", dstIP.String(), ethDev.Name())

	// 6) Try to resolve via ARP. First call will typically:
	//    - send an ARP request (broadcast)
	//    - return error "address resolution in progress"
	//
	// The background RX goroutine started in net.RegisterDevice will
	// receive the ARP reply, ARP's rxHandler will update the ARP table,
	// and subsequent Resolve() calls will succeed.
	var hw []byte
	const (
		maxAttempts = 10
		interval    = 500 * time.Millisecond
	)
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		hw, err = arp.Resolve(iface, dstIP.Bytes(), nil)
		if err == nil {
			break
		}
		if !strings.Contains(err.Error(), "address resolution in progress") {
			log.Fatalf("ARP resolve failed: %v", err)
		}
		log.Printf("ARP in progress (attempt %d/%d)...", attempt, maxAttempts)
		time.Sleep(interval)
	}

	if err != nil {
		log.Fatalf("ARP resolve timed out after %d attempts", maxAttempts)
	}

	mac := ethernet.NewAddress(hw)
	log.Printf("ARP resolved: %s is at %s", dstIP.String(), mac.String())
}
