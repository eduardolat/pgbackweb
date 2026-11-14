package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestNewIPExtractor(t *testing.T) {
	trusted := []string{"172.20.0.10/32", "10.50.0.0/24", "2001:db8:1234::/48"}
	tests := []struct {
		name    string
		proxies []string
		peer    string
		xff     []string
		realIP  string
		want    string
	}{
		{
			name: "direct IPv4", peer: "203.0.113.10:1234", want: "203.0.113.10",
		},
		{
			name: "direct IPv6", peer: "[2001:db8::10]:1234", want: "2001:db8::10",
		},
		{
			name: "default ignores both headers", peer: "203.0.113.10:1234",
			xff: []string{"198.51.100.1"}, realIP: "198.51.100.2", want: "203.0.113.10",
		},
		{
			name: "default ignores X-Real-IP alone", peer: "203.0.113.10:1234",
			realIP: "198.51.100.2", want: "203.0.113.10",
		},
		{
			name: "untrusted peer ignores headers", proxies: trusted, peer: "203.0.113.10:1234",
			xff: []string{"198.51.100.1"}, realIP: "198.51.100.2", want: "203.0.113.10",
		},
		{
			name: "private peer is not implicitly trusted", proxies: trusted, peer: "192.168.1.10:1234",
			xff: []string{"198.51.100.1"}, want: "192.168.1.10",
		},
		{
			name: "loopback peer is not implicitly trusted", proxies: trusted, peer: "127.0.0.1:1234",
			xff: []string{"198.51.100.1"}, want: "127.0.0.1",
		},
		{
			name: "link-local peer is not implicitly trusted", proxies: trusted, peer: "169.254.1.10:1234",
			xff: []string{"198.51.100.1"}, want: "169.254.1.10",
		},
		{
			name: "IPv6 private peer is not implicitly trusted", proxies: trusted, peer: "[fd00::10]:1234",
			xff: []string{"198.51.100.1"}, want: "fd00::10",
		},
		{
			name: "IPv6 loopback peer is not implicitly trusted", proxies: trusted, peer: "[::1]:1234",
			xff: []string{"198.51.100.1"}, want: "::1",
		},
		{
			name: "IPv6 link-local peer is not implicitly trusted", proxies: trusted, peer: "[fe80::10]:1234",
			xff: []string{"198.51.100.1"}, want: "fe80::10",
		},
		{
			name: "trusted IPv4 proxy", proxies: trusted, peer: "172.20.0.10:1234",
			xff: []string{"198.51.100.1"}, want: "198.51.100.1",
		},
		{
			name: "second CIDR", proxies: trusted, peer: "10.50.0.20:1234",
			xff: []string{"198.51.100.1"}, want: "198.51.100.1",
		},
		{
			name: "trusted IPv6 proxy and client", proxies: trusted, peer: "[2001:db8:1234::10]:1234",
			xff: []string{"2001:db8:abcd::1"}, want: "2001:db8:abcd::1",
		},
		{
			name: "individual IPv4 with whitespace", proxies: []string{" 172.20.0.10 "}, peer: "172.20.0.10:1234",
			xff: []string{"198.51.100.1"}, want: "198.51.100.1",
		},
		{
			name: "individual IPv6", proxies: []string{"2001:db8:1234::10"}, peer: "[2001:db8:1234::10]:1234",
			xff: []string{"198.51.100.1"}, want: "198.51.100.1",
		},
		{
			name: "IPv4-mapped individual address", proxies: []string{"::ffff:172.20.0.10"}, peer: "172.20.0.10:1234",
			xff: []string{"198.51.100.1"}, want: "198.51.100.1",
		},
		{
			name: "IPv4-mapped address does not trust an IPv6 subnet", proxies: []string{"::ffff:172.20.0.10"}, peer: "[::1]:1234",
			xff: []string{"198.51.100.1"}, want: "::1",
		},
		{
			name: "outside configured CIDR", proxies: trusted, peer: "10.50.1.20:1234",
			xff: []string{"198.51.100.1"}, want: "10.50.1.20",
		},
		{
			name: "missing header", proxies: trusted, peer: "172.20.0.10:1234", want: "172.20.0.10",
		},
		{
			name: "X-Real-IP is not a fallback", proxies: trusted, peer: "172.20.0.10:1234",
			realIP: "198.51.100.1", want: "172.20.0.10",
		},
		{
			name: "multiple trusted hops and spoofed leading IP", proxies: trusted, peer: "172.20.0.10:1234",
			xff: []string{"198.51.100.99, 203.0.113.10, 10.50.0.20"}, want: "203.0.113.10",
		},
		{
			name: "multiple header lines", proxies: trusted, peer: "172.20.0.10:1234",
			xff: []string{"198.51.100.99, 203.0.113.10", "10.50.0.20"}, want: "203.0.113.10",
		},
		{
			name: "untrusted intermediate proxy", proxies: trusted, peer: "172.20.0.10:1234",
			xff: []string{"198.51.100.1, 192.168.1.10"}, want: "192.168.1.10",
		},
		{
			name: "malformed nearest forwarded hop", proxies: trusted, peer: "172.20.0.10:1234",
			xff: []string{"198.51.100.1, invalid"}, want: "172.20.0.10",
		},
		{
			name: "empty header", proxies: trusted, peer: "172.20.0.10:1234",
			xff: []string{""}, want: "172.20.0.10",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extractor, err := NewIPExtractor(tt.proxies)
			if err != nil {
				t.Fatal(err)
			}
			app := echo.New()
			app.IPExtractor = extractor
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.RemoteAddr = tt.peer
			for _, value := range tt.xff {
				request.Header.Add(echo.HeaderXForwardedFor, value)
			}
			request.Header.Set(echo.HeaderXRealIP, tt.realIP)
			ctx := app.NewContext(request, httptest.NewRecorder())
			if got := ctx.RealIP(); got != tt.want {
				t.Fatalf("RealIP() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewIPExtractorRejectsInvalidProxies(t *testing.T) {
	for _, value := range []string{"", " ", "proxy.example.com", "172.20.0.10:8080", "10.0.0.0/33", "2001:db8::/129", "not-an-ip"} {
		t.Run(value, func(t *testing.T) {
			extractor, err := NewIPExtractor([]string{"172.20.0.10/32", value})
			if err == nil || extractor != nil {
				t.Fatal("invalid configuration must return an error and no extractor")
			}
		})
	}
}
