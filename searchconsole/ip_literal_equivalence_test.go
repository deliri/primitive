package searchconsole

import (
	"net"
	"strconv"
	"testing"
)

// Counterexample: on every host the label rule can admit, the value-only
// netip check refuses exactly the IP literals net.ParseIP refused.
func TestIPLiteralCheckMatchesNetParseIP(t *testing.T) {
	t.Parallel()
	hosts := []string{"1.2.3.4", "255.255.255.255", "0.0.0.0", "01.2.3.4", "1.2.3", "1.2.3.4.5", "256.1.1.1", "1.2.3.04", "example.com", "1.2.3.a", "1-2.3.4", "999.999.999.999"}
	for a := range 300 {
		hosts = append(hosts, strconv.Itoa(a)+"."+strconv.Itoa(a%7)+"."+strconv.Itoa(a/2)+"."+strconv.Itoa(a%256))
	}
	for _, host := range hosts {
		if got, want := isIPLiteral(host), net.ParseIP(host) != nil; got != want {
			t.Fatalf("isIPLiteral(%q) = %t, net.ParseIP says %t", host, got, want)
		}
	}
}

func FuzzIPLiteralCheckMatchesNetParseIP(f *testing.F) {
	f.Add("1.2.3.4")
	f.Add("01.2.3.4")
	f.Add("example.com")
	f.Fuzz(func(t *testing.T, host string) {
		for _, b := range []byte(host) {
			if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-' || b == '.') {
				return
			}
		}
		if got, want := isIPLiteral(host), net.ParseIP(host) != nil; got != want {
			t.Fatalf("isIPLiteral(%q) = %t, net.ParseIP says %t", host, got, want)
		}
	})
}
