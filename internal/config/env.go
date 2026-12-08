package config

import (
	"fmt"
	"net/netip"
	"strings"
	"sync"

	"github.com/caarlos0/env/v11"
	"github.com/eduardolat/pgbackweb/internal/validate"
	"github.com/joho/godotenv"
)

type Env struct {
	PBW_ENCRYPTION_KEY        string   `env:"PBW_ENCRYPTION_KEY,required"`
	PBW_POSTGRES_CONN_STRING  string   `env:"PBW_POSTGRES_CONN_STRING,required"`
	PBW_LISTEN_HOST           string   `env:"PBW_LISTEN_HOST" envDefault:"0.0.0.0"`
	PBW_LISTEN_PORT           string   `env:"PBW_LISTEN_PORT" envDefault:"8085"`
	PBW_PATH_PREFIX           string   `env:"PBW_PATH_PREFIX" envDefault:""`
	PBW_TRUSTED_PROXIES       []string `env:"PBW_TRUSTED_PROXIES"`
	PBW_WEBHOOK_ALLOWED_CIDRS []string `env:"PBW_WEBHOOK_ALLOWED_CIDRS"`
}

var (
	getEnvRes  Env
	getEnvErr  error
	getEnvOnce sync.Once
)

// GetEnv returns the environment variables.
//
// If there is an error, it will log it and exit the program.
func GetEnv(disableLogs ...bool) (Env, error) {
	getEnvOnce.Do(func() {
		_ = godotenv.Load()

		parsedEnv, err := env.ParseAs[Env]()
		if err != nil {
			getEnvErr = err
			return
		}

		if err := validateEnv(parsedEnv); err != nil {
			getEnvErr = err
			return
		}

		getEnvRes = parsedEnv
	})

	return getEnvRes, getEnvErr
}

// ParseIPPrefixes parses a list of IP addresses and CIDRs, ignoring spaces
// and empty entries. A single IP address covers only itself. It returns no
// prefixes when any entry is invalid.
func ParseIPPrefixes(values []string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			addr, addrErr := netip.ParseAddr(value)
			if addrErr != nil || addr.Zone() != "" {
				return nil, fmt.Errorf("%q is not a valid IP address or CIDR", value)
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		// IPv4 connections are matched as plain IPv4, so IPv4-mapped IPv6
		// entries are stored as IPv4.
		if addr := prefix.Addr(); addr.Is4In6() && prefix.Bits() >= 96 {
			prefix = netip.PrefixFrom(addr.Unmap(), prefix.Bits()-96)
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

// validateEnv runs additional validations on the environment variables.
func validateEnv(env Env) error {
	if !validate.ListenHost(env.PBW_LISTEN_HOST) {
		return fmt.Errorf("invalid listen address %s", env.PBW_LISTEN_HOST)
	}

	if !validate.Port(env.PBW_LISTEN_PORT) {
		return fmt.Errorf("invalid listen port %s, valid values are 1-65535", env.PBW_LISTEN_PORT)
	}

	if !validate.PathPrefix(env.PBW_PATH_PREFIX) {
		return fmt.Errorf("invalid path prefix %s, must start with / and not end with / (or be empty)", env.PBW_PATH_PREFIX)
	}

	if _, err := ParseIPPrefixes(env.PBW_TRUSTED_PROXIES); err != nil {
		return fmt.Errorf("invalid PBW_TRUSTED_PROXIES: %w", err)
	}

	if _, err := ParseIPPrefixes(env.PBW_WEBHOOK_ALLOWED_CIDRS); err != nil {
		return fmt.Errorf("invalid PBW_WEBHOOK_ALLOWED_CIDRS: %w", err)
	}

	return nil
}
