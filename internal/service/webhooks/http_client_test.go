package webhooks

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebhookIPAllowed(t *testing.T) {
	tests := []struct {
		name string
		ips  []string
		want bool
	}{
		{"public", []string{
			"8.8.8.8", "1.1.1.1", "::ffff:8.8.8.8", "2606:4700:4700::1111",
			"64:ff9b::808:808", // IPv6-only networks reach public IPv4 through NAT64.
		}, true},
		{"non-public", []string{
			"0.0.0.0", "0.1.2.3", "10.0.0.1", "100.100.100.200", "127.0.0.1", "168.63.129.16",
			"169.254.169.254", "172.16.0.1", "172.31.255.255", "192.168.1.1",
			"192.0.0.1", "192.0.2.1", "192.88.99.1", "198.18.0.1", "198.19.255.255",
			"198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
			"::", "::1", "::ffff:127.0.0.1", "::ffff:169.254.169.254", "::127.0.0.1",
			"64:ff9b::a00:1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a00:1", "100::1", "2001::1", "2001:2::1",
			"2001:db8::1", "2002:7f00:1::1", "3fff::1", "5f00::1", "fc00::1", "fd00:ec2::254", "fe80::1",
			"fec0::1", "ff02::1",
		}, false},
	}
	for _, tt := range tests {
		for _, address := range tt.ips {
			t.Run(tt.name+"/"+address, func(t *testing.T) {
				if got := webhookIPAllowed(netip.MustParseAddr(address), nil); got != tt.want {
					t.Fatalf("allowed = %v, want %v", got, tt.want)
				}
			})
		}
	}

	allowed := []netip.Prefix{
		netip.MustParsePrefix("10.50.0.25/32"), netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("fd00::/64"), netip.MustParsePrefix("64:ff9b::a00:1/128"),
	}
	for _, tt := range []struct {
		ip   string
		want bool
	}{
		{"10.50.0.25", true}, {"10.50.0.26", false}, {"127.0.0.1", true},
		{"::ffff:127.0.0.1", true}, {"fd00::1234", true}, {"fd00:1::1", false},
		{"8.8.8.8", true}, {"169.254.169.254", false}, {"64:ff9b::a00:1", true}, {"64:ff9b::a00:2", false},
	} {
		t.Run("explicit/"+tt.ip, func(t *testing.T) {
			if got := webhookIPAllowed(netip.MustParseAddr(tt.ip), allowed); got != tt.want {
				t.Fatalf("allowed = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckWebhookAddress(t *testing.T) {
	linkLocal := []netip.Prefix{netip.MustParsePrefix("fe80::/10")}
	tests := []struct {
		name    string
		address string
		allowed []netip.Prefix
		wantErr string
	}{
		{name: "public", address: "8.8.8.8:443"},
		{name: "allowed link-local with zone", address: "[fe80::1%eth0]:80", allowed: linkLocal},
		{
			name: "blocked link-local reports address without zone", address: "[fe80::1%eth0]:80",
			wantErr: "webhook destination fe80::1 is not allowed",
		},
		{name: "invalid address", address: "not-an-address", wantErr: "invalid webhook address"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkWebhookAddress(tt.address, tt.allowed)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestHTTPClientDestinations(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/done", http.StatusFound)
		case "/blocked-redirect":
			http.Redirect(w, r, "http://127.0.0.2/", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/large-headers":
			w.Header().Set("X-Large", strings.Repeat("x", maxWebhookResponseHeaderBytes+1))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()

	for _, url := range []string{server.URL, strings.Replace(server.URL, "127.0.0.1", "localhost", 1), strings.Replace(server.URL, "127.0.0.1", "[::ffff:127.0.0.1]", 1)} {
		t.Run("blocked/"+url, func(t *testing.T) {
			client := newHTTPClient(nil)
			defer client.CloseIdleConnections()
			response, err := client.Get(url)
			if response != nil {
				response.Body.Close()
			}
			if err == nil || !strings.Contains(err.Error(), "is not allowed") {
				t.Fatalf("expected destination rejection, got %v", err)
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatal("blocked requests reached the HTTP server")
	}

	client := newHTTPClient([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	defer client.CloseIdleConnections()
	if client.Transport.(*http.Transport).Proxy != nil || client.Timeout != 30*time.Second {
		t.Fatal("client must ignore environment proxies and retain the timeout")
	}
	for _, tt := range []struct {
		path string
		err  string
	}{
		{"/done", ""}, {"/redirect", ""}, {"/blocked-redirect", "is not allowed"},
		{"/loop", "stopped after 10 redirects"}, {"/large-headers", "response headers exceeded"},
	} {
		t.Run(tt.path, func(t *testing.T) {
			response, err := client.Get(server.URL + tt.path)
			if response != nil {
				response.Body.Close()
			}
			if tt.err == "" {
				if err != nil || response.StatusCode != http.StatusNoContent {
					t.Fatalf("expected successful delivery, got %v, %v", response, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Fatalf("expected %q, got %v", tt.err, err)
			}
		})
	}
	for _, url := range []string{"file:///not-read", "gopher://127.0.0.1/", "ftp://127.0.0.1/"} {
		response, err := client.Get(url)
		if response != nil {
			response.Body.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "unsupported protocol scheme") {
			t.Fatalf("expected scheme rejection for %s, got %v", url, err)
		}
	}
}

func TestHTTPClientHTTPS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := newHTTPClient([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	defer client.CloseIdleConnections()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots}
	response, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.StatusCode)
	}
}

func TestHTTPClientIPv6(t *testing.T) {
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	defer server.Close()
	for _, allow := range []bool{false, true} {
		var prefixes []netip.Prefix
		if allow {
			prefixes = []netip.Prefix{netip.MustParsePrefix("::1/128")}
		}
		client := newHTTPClient(prefixes)
		response, err := client.Get(server.URL)
		if response != nil {
			response.Body.Close()
		}
		client.CloseIdleConnections()
		if allow && err != nil {
			t.Fatal(err)
		}
		if !allow && (err == nil || !strings.Contains(err.Error(), "is not allowed")) {
			t.Fatalf("expected IPv6 destination rejection, got %v", err)
		}
	}
}
