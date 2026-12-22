package xray

import (
	"strings"
	"testing"
)

func TestMultiplierAliasesAndCounting(t *testing.T) {
	cfg := &Config{
		InboundConfigs: []InboundConfig{
			{Tag: "de", Settings: []byte(`{"clients":[{"email":"ali","id":"1"}]}`)},
			{Tag: "tr", Settings: []byte(`{"clients":[{"email":"ali","id":"1"}]}`)},
		},
		RouterConfig: []byte(`{"rules":[{"user":["ali"],"outboundTag":"x"}]}`),
	}
	if err := cfg.ApplyMultipliers(map[string]int{"tr": 200}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tagPercents.Store(nil) })
	if got := string(cfg.InboundConfigs[0].Settings); strings.Contains(got, "~vx") {
		t.Errorf("inbound without multiplier changed: %s", got)
	}
	if got := string(cfg.InboundConfigs[1].Settings); !strings.Contains(got, `"ali~vx200"`) {
		t.Errorf("alias missing: %s", got)
	}
	if got := string(cfg.RouterConfig); !strings.Contains(got, `"ali~vx200"`) {
		t.Errorf("routing rule does not match the alias: %s", got)
	}
	if got := aliasFor("tr", "ali~vx200"); got != "ali~vx200" {
		t.Errorf("aliasing twice = %q", got)
	}

	// 1 GB at x1 plus 1 GB at x2 must count as 3 GB.
	counted := map[string]*ClientTraffic{}
	processClientTraffic([]string{"", "ali", "downlink"}, 1<<30, counted)
	processClientTraffic([]string{"", "ali~vx200", "downlink"}, 1<<30, counted)
	if len(counted) != 1 || counted["ali"].Down != 3<<30 {
		t.Fatalf("counted = %+v", counted)
	}
}

// Any multiplier the panel accepts must be read back from its alias, not only 2 to 4 digits.
func TestMultiplierAliasRoundTripsOutsideTwoToFourDigits(t *testing.T) {
	for _, percent := range []int{5, 175, 15000} {
		if name, got := SplitAlias(alias("ali", percent)); name != "ali" || got != percent {
			t.Errorf("percent %d read back as %q %d", percent, name, got)
		}
	}
}
