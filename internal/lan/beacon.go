package lan

import (
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"strings"
	"time"
)

const beaconPort = 4319
const prefix = "SORYVU/1 "

type Candidate struct{ IP, Pin string }

func broadcastIP(ip net.IP) net.IP {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || !ip.Equal(n.IP) || len(n.Mask) != 4 {
			continue
		}
		ones, _ := n.Mask.Size()
		if ones < 1 || ones > 30 {
			continue
		}
		dst := append(net.IP(nil), ip.To4()...)
		for i := range dst {
			dst[i] |= ^n.Mask[i]
		}
		return dst
	}
	return net.IPv4bcast
}
func (h *Host) Visible() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.beacon != nil }
func (h *Host) Hide() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hide()
}
func (h *Host) hide() {
	if h.beacon != nil {
		h.beaconTimer.Stop()
		if h.beaconStop != nil {
			close(h.beaconStop)
			h.beaconStop = nil
		}
		h.beacon.Close()
		h.beacon = nil
	}
}
func (h *Host) Show() error {
	addr, _, _ := net.SplitHostPort(strings.TrimPrefix(h.URL, "https://"))
	ip := net.ParseIP(addr)
	if !ip.IsPrivate() {
		return errors.New("Pilih IP LAN privat untuk discovery")
	}
	return h.announce(ip, &net.UDPAddr{IP: broadcastIP(ip), Port: beaconPort}, time.Minute)
}
func (h *Host) announce(ip net.IP, dst *net.UDPAddr, duration time.Duration) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hide()
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if e != nil {
		return e
	}
	payload := []byte(prefix + h.Pin)
	if _, e = c.WriteToUDP(payload, dst); e != nil {
		c.Close()
		return e
	}
	stopCh := make(chan struct{})
	h.beacon = c
	h.beaconStop = stopCh
	stop := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.beacon == c {
			h.hide()
		}
	}
	h.beaconTimer = time.AfterFunc(duration, stop)
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		defer stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				if _, e := c.WriteToUDP(payload, dst); e != nil {
					return
				}
			}
		}
	}()
	return nil
}

func candidate(ip netip.Addr, data string) (Candidate, bool) {
	pin, ok := strings.CutPrefix(data, prefix)
	if !ok || len(pin) != 24 || !ip.Is4() || !ip.IsPrivate() {
		return Candidate{}, false
	}
	if _, e := hex.DecodeString(pin); e != nil {
		return Candidate{}, false
	}
	return Candidate{ip.String(), pin}, true
}

// Listen only during a user-requested search. Never join a result automatically.
func Nearby() ([]Candidate, error) {
	c, e := net.ListenUDP("udp4", &net.UDPAddr{Port: beaconPort})
	if e != nil {
		return nil, e
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	var buf [128]byte
	var hosts []Candidate
	seen := map[Candidate]bool{}
	for len(hosts) < 12 {
		n, from, e := c.ReadFromUDPAddrPort(buf[:])
		if e != nil {
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				break
			}
			return nil, e
		}
		item, ok := candidate(from.Addr(), string(buf[:n]))
		if ok && !seen[item] {
			seen[item] = true
			hosts = append(hosts, item)
		}
	}
	return hosts, nil
}
