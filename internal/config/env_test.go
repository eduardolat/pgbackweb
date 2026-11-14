package config

import (
	"slices"
	"testing"

	"github.com/caarlos0/env/v11"
)

func TestTrustedProxiesEnvironment(t *testing.T) {
	tests := []struct {
		name  string
		value string
		set   bool
		want  []string
	}{
		{name: "unset"},
		{name: "empty", set: true},
		{
			name:  "comma-separated addresses and CIDRs",
			value: "172.20.0.10,10.50.0.0/24,2001:db8:1234::/48",
			set:   true,
			want:  []string{"172.20.0.10", "10.50.0.0/24", "2001:db8:1234::/48"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			environment := map[string]string{
				"PBW_ENCRYPTION_KEY":       "test-key",
				"PBW_POSTGRES_CONN_STRING": "postgresql://localhost/test",
			}
			if tt.set {
				environment["PBW_TRUSTED_PROXIES"] = tt.value
			}
			parsed, err := env.ParseAsWithOptions[Env](env.Options{Environment: environment})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(parsed.PBW_TRUSTED_PROXIES, tt.want) {
				t.Fatalf("trusted proxies = %v, want %v", parsed.PBW_TRUSTED_PROXIES, tt.want)
			}
		})
	}
}
