package lan

import (
	"net"
	"net/netip"
	"os"
	"testing"
	"time"
)

func TestCandidate(t *testing.T) {
	ip := netip.MustParseAddr("192.168.1.2")
	data := prefix + "0123456789abcdef01234567"
	if h, ok := candidate(ip, data); !ok || h.IP != ip.String() {
		t.Fatal(h)
	}
	for _, bad := range []string{"", data + "!", data[:len(data)-1] + "z"} {
		if _, ok := candidate(ip, bad); ok {
			t.Fatal("invalid announcement")
		}
	}
	if _, ok := candidate(netip.MustParseAddr("203.0.113.5"), data); ok {
		t.Fatal("non-private sender")
	}
}
func TestOptIn(t *testing.T) {
	h := New()
	defer h.Close()
	if h.Visible() {
		t.Fatal("visible on startup")
	}
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	dst := c.LocalAddr().(*net.UDPAddr)
	if e = h.announce(dst.IP, dst, 100*time.Millisecond); e != nil {
		t.Fatal(e)
	}
	if !h.Visible() {
		t.Fatal("hidden")
	}
	time.Sleep(220 * time.Millisecond)
	if h.Visible() {
		t.Fatal("timeout")
	}
	if e = h.announce(dst.IP, dst, time.Minute); e != nil {
		t.Fatal(e)
	}
	h.Hide()
	if h.Visible() {
		t.Fatal("hide")
	}
}
func TestLocalDiscovery(t *testing.T) {
	ip := os.Getenv("SORYVU_DISCOVERY_IP")
	if ip == "" {
		t.Skip("isolated LAN adapter required")
	}
	h, e := Listen(ip)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	if h.Visible() {
		t.Fatal("host opened discovery on launch")
	}
	if e = h.Show(); e != nil {
		t.Fatal(e)
	}
	got, e := Nearby()
	if e != nil || len(got) != 1 || got[0].IP != ip || got[0].Pin != h.Pin {
		t.Fatal("discovery mismatch", len(got), e)
	}
	h.Hide()
	got, e = Nearby()
	if e != nil || len(got) != 0 {
		t.Fatal("still visible", e)
	}
}
