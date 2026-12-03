package main

import (
	"log"
	"net"
	"strings"
)

// Advertise only addresses reachable through the configured HTTP listener.
func logServerURLs(addr string) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsUnspecified() {
		log.Printf("[Backend] URL: http://%s", net.JoinHostPort(host, port))
		return
	}

	log.Printf("[Backend] Local: http://localhost:%s", port)
	interfaces, err := net.Interfaces()
	if err != nil {
		log.Printf("[Backend] Could not discover LAN addresses: %v", err)
		return
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		// Container bridges are not the laptop's Wi-Fi/Ethernet LAN.
		if strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "br-") ||
			strings.HasPrefix(iface.Name, "veth") || strings.HasPrefix(iface.Name, "virbr") {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			localIP, _, err := net.ParseCIDR(address.String())
			if err != nil || localIP.To4() == nil || !localIP.IsGlobalUnicast() {
				continue
			}
			log.Printf("[Backend] Network (%s): http://%s", iface.Name, net.JoinHostPort(localIP.String(), port))
		}
	}
}
