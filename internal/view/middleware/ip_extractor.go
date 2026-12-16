package middleware

import (
	"net"

	"github.com/eduardolat/pgbackweb/internal/config"
	"github.com/labstack/echo/v4"
)

// NewIPExtractor uses the socket peer unless explicitly trusted proxies supply
// X-Forwarded-For.
func NewIPExtractor(trustedProxies []string) echo.IPExtractor {
	// GetEnv rejects invalid entries; if any remain, no proxy is trusted.
	proxies, _ := config.ParseIPPrefixes(trustedProxies)
	if len(proxies) == 0 {
		return echo.ExtractIPDirect()
	}

	// Echo trusts private, loopback and link-local addresses by default.
	// Only explicitly configured proxies may supply client addresses.
	options := []echo.TrustOption{
		echo.TrustPrivateNet(false),
		echo.TrustLoopback(false),
		echo.TrustLinkLocal(false),
	}
	for _, proxy := range proxies {
		options = append(options, echo.TrustIPRange(&net.IPNet{
			IP:   proxy.Addr().AsSlice(),
			Mask: net.CIDRMask(proxy.Bits(), proxy.Addr().BitLen()),
		}))
	}

	return echo.ExtractIPFromXFFHeader(options...)
}
