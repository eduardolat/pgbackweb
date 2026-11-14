package middleware

import (
	"fmt"
	"net"
	"strings"

	"github.com/labstack/echo/v4"
)

// NewIPExtractor uses the socket peer unless explicitly trusted proxies supply
// X-Forwarded-For. Invalid proxy IP addresses or CIDRs return an error.
func NewIPExtractor(trustedProxies []string) (echo.IPExtractor, error) {
	if len(trustedProxies) == 0 {
		return echo.ExtractIPDirect(), nil
	}

	// Echo trusts private, loopback and link-local addresses by default.
	// Only explicitly configured proxies may supply client addresses.
	options := []echo.TrustOption{
		echo.TrustPrivateNet(false),
		echo.TrustLoopback(false),
		echo.TrustLinkLocal(false),
	}
	for _, proxy := range trustedProxies {
		address := strings.TrimSpace(proxy)
		if ip := net.ParseIP(address); ip != nil {
			address = ip.String()
			if ip.To4() != nil {
				address += "/32"
			} else {
				address += "/128"
			}
		}
		_, network, err := net.ParseCIDR(address)
		if err != nil {
			return nil, fmt.Errorf("invalid PBW_TRUSTED_PROXIES entry %q: %w", proxy, err)
		}
		options = append(options, echo.TrustIPRange(network))
	}

	return echo.ExtractIPFromXFFHeader(options...), nil
}
