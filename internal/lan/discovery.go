package lan

import (
	"context"
	"net"
	"time"
)

// Discover uses the LAN resolver. DNS only supplies an address, never trust.
func Discover() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	names := []string{"soryvu.local", "soryvu"}
	_, records, _ := net.DefaultResolver.LookupSRV(ctx, "soryvu", "tcp", "local.")
	added := 0
	for _, r := range records {
		if added >= 6 {
			break
		}
		if r.Port == Port && r.Target != "" && r.Target != "." {
			names = append([]string{r.Target}, names...)
			added++
		}
	}
	result := make(chan string, len(names))
	for _, name := range names {
		go func() {
			ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip4", name)
			for _, ip := range ips {
				if ip.Is4() && ip.IsPrivate() {
					result <- ip.String()
					return
				}
			}
			result <- ""
		}()
	}
	for range names {
		select {
		case ip := <-result:
			if ip != "" {
				return ip
			}
		case <-ctx.Done():
			return ""
		}
	}
	return ""
}
