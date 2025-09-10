package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/nvshinde/go-nw-stack/pkg/ethernet"
	"github.com/nvshinde/go-nw-stack/pkg/ip"
	stacknet "github.com/nvshinde/go-nw-stack/pkg/net"
	"github.com/nvshinde/go-nw-stack/pkg/raw/pfpacket"
	"github.com/nvshinde/go-nw-stack/pkg/udp"
)

func main() {
	ifaceName := flag.String("iface", "eth0", "interface to bind PF_PACKET socket to")
	ipStr := flag.String("ip", "192.168.1.10", "local IPv4 address")
	maskStr := flag.String("mask", "255.255.255.0", "netmask")
	gwStr := flag.String("gw", "", "default gateway")
	port := flag.Int("port", 9000, "UDP port to listen on")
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

	dev, err := stacknet.RegisterDevice(ethDev)
	if err != nil {
		log.Fatalf("net.RegisterDevice failed: %v", err)
	}
	defer dev.Shutdown()

	ipIface, err := ip.CreateInterface(dev, *ipStr, *maskStr, *gwStr)
	if err != nil {
		log.Fatalf("ip.CreateInterface failed: %v", err)
	}
	dev.RegisterInterface(ipIface)

	log.Printf("link dev=%s hwaddr=%s mtu=%d",
		dev.Name(),
		ethDev.Address().String(),
		ethDev.MTU(),
	)

	local := &udp.Address{
		Addr: ipIface.Address(),
		Port: uint16(*port),
	}
	conn, err := udp.Listen(local)
	if err != nil {
		log.Fatalf("udp.Listen(%s) failed: %v", local.String(), err)
	}

	log.Printf("UDP server listening on %s (iface=%s)", local.String(), dev.Name())

	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				log.Printf("ReadFrom error: %v", err)
				continue
			}
			data := append([]byte(nil), buf[:n]...)
			log.Printf("rx %d bytes from %s: %q", n, from.String(), string(data))

			// echo back
			if err := conn.WriteTo(data, from); err != nil {
				log.Printf("WriteTo(%s) error: %v", from.String(), err)
			} else {
				log.Printf("echoed %d bytes back to %s", len(data), from.String())
			}
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	log.Println("exiting")
}
