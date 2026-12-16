package webhooks

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

const maxWebhookResponseHeaderBytes = 32 << 10

var (
	// Public IPv6 addresses are only allocated from 2000::/3.
	webhookGlobalIPv6 = netip.MustParsePrefix("2000::/3")
	// NAT64 gateways connect to the IPv4 address in the last 32 bits.
	webhookNAT64 = netip.MustParsePrefix("64:ff9b::/96")
)

// webhookBlockedRanges contains addresses that are not reachable from the
// internet: IANA special-purpose ranges and Azure's platform endpoint. IPv6
// outside 2000::/3 is always blocked, so only ranges inside it are listed.
// note: review this list when IANA updates its special-purpose registries.
var webhookBlockedRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),        // "This network", includes 0.0.0.0
	netip.MustParsePrefix("10.0.0.0/8"),       // Private network
	netip.MustParsePrefix("100.64.0.0/10"),    // Carrier-grade NAT, includes Alibaba Cloud metadata
	netip.MustParsePrefix("127.0.0.0/8"),      // Loopback
	netip.MustParsePrefix("168.63.129.16/32"), // Azure platform endpoint, only reachable from Azure VMs
	netip.MustParsePrefix("169.254.0.0/16"),   // Link-local, includes most cloud metadata services
	netip.MustParsePrefix("172.16.0.0/12"),    // Private network
	netip.MustParsePrefix("192.0.0.0/24"),     // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),     // Documentation (TEST-NET-1)
	netip.MustParsePrefix("192.88.99.0/24"),   // Deprecated 6to4 relay anycast
	netip.MustParsePrefix("192.168.0.0/16"),   // Private network
	netip.MustParsePrefix("198.18.0.0/15"),    // Benchmarking
	netip.MustParsePrefix("198.51.100.0/24"),  // Documentation (TEST-NET-2)
	netip.MustParsePrefix("203.0.113.0/24"),   // Documentation (TEST-NET-3)
	netip.MustParsePrefix("224.0.0.0/4"),      // Multicast
	netip.MustParsePrefix("240.0.0.0/4"),      // Reserved, includes broadcast
	netip.MustParsePrefix("2001::/23"),        // IETF protocol assignments, includes Teredo
	netip.MustParsePrefix("2001:db8::/32"),    // Documentation
	netip.MustParsePrefix("2002::/16"),        // 6to4, embeds IPv4 addresses
	netip.MustParsePrefix("3fff::/20"),        // Documentation
}

// webhookIPAllowed reports whether ip is public or inside allowedCIDRs.
func webhookIPAllowed(ip netip.Addr, allowedCIDRs []netip.Prefix) bool {
	ip = ip.Unmap()
	for _, prefix := range allowedCIDRs {
		if prefix.Contains(ip) {
			return true
		}
	}
	if webhookNAT64.Contains(ip) {
		addr := ip.As16()
		ip = netip.AddrFrom4([4]byte(addr[12:]))
	}
	if !ip.Is4() && !webhookGlobalIPv6.Contains(ip) {
		return false
	}
	for _, prefix := range webhookBlockedRanges {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// checkWebhookAddress rejects socket addresses that webhooks may not reach.
func checkWebhookAddress(address string, allowedCIDRs []netip.Prefix) error {
	endpoint, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("invalid webhook address %q: %w", address, err)
	}
	// A zone such as %eth0 only selects the interface of a link-local address,
	// so the policy applies to the address itself.
	ip := endpoint.Addr().WithZone("")
	if !webhookIPAllowed(ip, allowedCIDRs) {
		return fmt.Errorf(
			"webhook destination %s is not allowed; if you trust it, add it to PBW_WEBHOOK_ALLOWED_CIDRS", ip,
		)
	}
	return nil
}

func newHTTPClient(allowedCIDRs []netip.Prefix) *http.Client {
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		// Control checks the resolved socket address immediately before connect.
		// No second DNS lookup can replace the checked IP, including on redirects.
		Control: func(_, address string, _ syscall.RawConn) error {
			return checkWebhookAddress(address, allowedCIDRs)
		},
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// An environment proxy could resolve and access destinations without these checks.
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext
	transport.MaxResponseHeaderBytes = maxWebhookResponseHeaderBytes
	return &http.Client{Transport: transport, Timeout: 30 * time.Second}
}
