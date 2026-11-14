package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

func TestRateLimitWithTrustedProxies(t *testing.T) {
	tests := []struct {
		name       string
		proxies    []string
		peer       string
		firstXFF   string
		rotatedXFF string
		otherPeer  string
		otherXFF   string
	}{
		{
			name: "direct client with forged headers", peer: "203.0.113.10:1234",
			firstXFF: "198.51.100.1", rotatedXFF: "198.51.100.2",
			otherPeer: "203.0.113.11:1234", otherXFF: "198.51.100.1",
		},
		{
			name: "direct client with only X-Real-IP", peer: "203.0.113.10:1234",
			otherPeer: "203.0.113.11:1234",
		},
		{
			name: "untrusted peer with forged headers", proxies: []string{"172.20.0.10/32"},
			peer: "203.0.113.10:1234", firstXFF: "198.51.100.1", rotatedXFF: "198.51.100.2",
			otherPeer: "203.0.113.11:1234", otherXFF: "198.51.100.1",
		},
		{
			name: "trusted proxy appends actual client", proxies: []string{"172.20.0.10/32"},
			peer: "172.20.0.10:1234", firstXFF: "198.51.100.1, 203.0.113.10", rotatedXFF: "198.51.100.2, 203.0.113.10",
			otherPeer: "172.20.0.10:1234", otherXFF: "198.51.100.1, 203.0.113.11",
		},
		{
			name: "multiple trusted proxies", proxies: []string{"172.20.0.10/32", "10.50.0.0/24"},
			peer: "172.20.0.10:1234", firstXFF: "198.51.100.1, 203.0.113.10, 10.50.0.20", rotatedXFF: "198.51.100.2, 203.0.113.10, 10.50.0.20",
			otherPeer: "172.20.0.10:1234", otherXFF: "198.51.100.1, 203.0.113.11, 10.50.0.20",
		},
		{
			name: "trusted IPv6 proxy", proxies: []string{"2001:db8:1234::/48"},
			peer: "[2001:db8:1234::10]:1234", firstXFF: "198.51.100.1, 2001:db8:abcd::1", rotatedXFF: "198.51.100.2, 2001:db8:abcd::1",
			otherPeer: "[2001:db8:1234::10]:1234", otherXFF: "198.51.100.1, 2001:db8:abcd::2",
		},
		{
			name: "unconfigured proxy shares peer limit", peer: "172.20.0.10:1234",
			firstXFF: "203.0.113.10", rotatedXFF: "203.0.113.11",
			otherPeer: "172.20.0.11:1234", otherXFF: "203.0.113.10",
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
			handled := 0
			app.POST("/auth/login", func(c echo.Context) error {
				handled++
				return c.NoContent(http.StatusOK)
			}, (Middleware{}).RateLimit(RateLimitConfig{
				Limit: 5,
				// Keep the window open throughout the test without sleeps.
				Period: time.Hour,
			}))

			request := func(peer, xff, realIP string, want int) {
				t.Helper()
				r := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
				r.RemoteAddr = peer
				if xff != "" {
					r.Header.Set(echo.HeaderXForwardedFor, xff)
				}
				r.Header.Set(echo.HeaderXRealIP, realIP)
				response := httptest.NewRecorder()
				app.ServeHTTP(response, r)
				if response.Code != want {
					t.Fatalf("peer %q, X-Forwarded-For %q, X-Real-IP %q: status = %d, want %d",
						peer, xff, realIP, response.Code, want)
				}
			}

			for range 5 {
				request(tt.peer, tt.firstXFF, "198.51.100.1", http.StatusOK)
			}

			request(tt.peer, tt.rotatedXFF, "198.51.100.2", http.StatusTooManyRequests)
			request(tt.peer, tt.firstXFF, "198.51.100.1", http.StatusTooManyRequests)

			// A separate client retains its own allowance, even behind the same trusted proxy.
			for i := 0; i < 5; i++ {
				request(tt.otherPeer, tt.otherXFF, "198.51.100.1", http.StatusOK)
			}
			request(tt.otherPeer, tt.otherXFF, "198.51.100.1", http.StatusTooManyRequests)
			if handled != 10 {
				t.Fatalf("handler called %d times, want 10", handled)
			}
		})
	}
}
