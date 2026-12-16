package config

import (
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
)

func TestParseIPPrefixes(t *testing.T) {
	tests := []struct {
		name    string
		values  []string
		want    []netip.Prefix
		wantErr bool
	}{
		{name: "empty"},
		{name: "empty entries", values: []string{"", " "}},
		{
			name:   "addresses and CIDRs with spaces",
			values: []string{" 172.20.0.10", "10.50.0.0/24 ", "2001:db8::1", "2001:db8:1234::/48"},
			want:   prefixes("172.20.0.10/32", "10.50.0.0/24", "2001:db8::1/128", "2001:db8:1234::/48"),
		},
		{
			name:   "IPv4-mapped IPv6 stored as IPv4",
			values: []string{"::ffff:172.20.0.10", "::ffff:10.0.0.0/104"},
			want:   prefixes("172.20.0.10/32", "10.0.0.0/8"),
		},
		{name: "hostname", values: []string{"10.0.0.0/8", "proxy.example.com"}, wantErr: true},
		{name: "port", values: []string{"172.20.0.10:8080"}, wantErr: true},
		{name: "invalid mask", values: []string{"10.0.0.0/33"}, wantErr: true},
		{name: "IPv6 zone", values: []string{"fe80::1%eth0"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseIPPrefixes(tt.values)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error = %v", err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateEnvIPLists(t *testing.T) {
	for _, name := range []string{"PBW_TRUSTED_PROXIES", "PBW_WEBHOOK_ALLOWED_CIDRS"} {
		for _, tt := range []struct {
			value   string
			wantErr bool
		}{
			{value: "10.0.0.0/8, 172.20.0.10,"},
			{value: "10.0.0.0/8, proxy.example.com", wantErr: true},
		} {
			t.Run(name+"/"+tt.value, func(t *testing.T) {
				parsed, err := env.ParseAsWithOptions[Env](env.Options{Environment: map[string]string{
					"PBW_ENCRYPTION_KEY":       "test-key",
					"PBW_POSTGRES_CONN_STRING": "postgresql://localhost/test",
					name:                       tt.value,
				}})
				if err != nil {
					t.Fatal(err)
				}
				err = validateEnv(parsed)
				if (err != nil) != tt.wantErr || (err != nil && !strings.Contains(err.Error(), name)) {
					t.Fatalf("error = %v, want error naming %s = %v", err, name, tt.wantErr)
				}
			})
		}
	}
}

func prefixes(values ...string) []netip.Prefix {
	result := make([]netip.Prefix, len(values))
	for i, value := range values {
		result[i] = netip.MustParsePrefix(value)
	}
	return result
}
