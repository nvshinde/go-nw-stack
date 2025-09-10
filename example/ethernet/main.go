package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/nvshinde/go-nw-stack/pkg/ethernet"
	"github.com/nvshinde/go-nw-stack/pkg/net"
	"github.com/nvshinde/go-nw-stack/pkg/raw/pfpacket"
)

func main() {
	iface := flag.String("iface", "eth0", "interface to bind")
	flag.Parse()

	rawDev, err := pfpacket.NewPFPacket(*iface)
	if err != nil {
		log.Fatalf("NewPFPacket(%q) failed: %v", *iface, err)
	}
	defer rawDev.Close()

	ethDev, err := ethernet.NewDevice(rawDev)
	if err != nil {
		log.Fatalf("ethernet.NewDevice failed: %v", err)
	}
	defer ethDev.Close()

	log.Printf("using device=%s hwaddr=%s mtu=%d",
		ethDev.Name(),
		ethDev.Address().String(),
		ethDev.MTU(),
	)

	go func() {
		buf := make([]byte, 2048)

		for {
			n, err := ethDev.Read(buf)
			if err != nil {
				log.Printf("Read error: %v", err)
				return
			}
			frame := buf[:n]

			ethDev.RxHandler(frame,
				func(link net.LinkDevice,
					proto net.EthernetType,
					payload []byte,
					src, dst net.HardwareAddress,
				) {
					log.Printf("rx: dev=%s proto=%s src=%s dst=%s len=%d",
						link.Name(),
						proto.String(),
						src.String(),
						dst.String(),
						len(payload),
					)
				},
			)
		}
	}()

	// tx
	dummy := []byte("hello from go-nw-stack")
	if err := ethDev.Tx(
		net.EthernetTypeIP,
		dummy,
		ethDev.BroadcastAddress().Bytes(),
	); err != nil {
		log.Printf("Tx error: %v", err)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	log.Println("exiting")
}
