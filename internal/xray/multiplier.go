package xray

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// The core counts traffic per user name only, so a user on an inbound with a traffic
// multiplier is served under an alias that carries the percentage.
var aliasPattern = regexp.MustCompile(`^(.+)~vx([0-9]{2,4})$`)

var tagPercents atomic.Pointer[map[string]int]

// SplitAlias returns the client name and the percentage its traffic is counted at.
func SplitAlias(email string) (string, int) {
	if m := aliasPattern.FindStringSubmatch(email); m != nil {
		if percent, err := strconv.Atoi(m[2]); err == nil {
			return m[1], percent
		}
	}
	return email, 100
}

// BaseEmail strips the multiplier alias, if any.
func BaseEmail(email string) string {
	base, _ := SplitAlias(email)
	return base
}

func alias(email string, percent int) string {
	return fmt.Sprintf("%s~vx%d", BaseEmail(email), percent)
}

// aliasFor is the name the core knows email by on the inbound tag.
func aliasFor(tag, email string) string {
	if percents := tagPercents.Load(); percents != nil && email != "" {
		if percent, ok := (*percents)[tag]; ok {
			return alias(email, percent)
		}
	}
	return email
}

// ApplyMultipliers renames the users of the listed inbound tags to their aliases and
// makes routing rules that name a user match the aliases as well.
func (c *Config) ApplyMultipliers(percents map[string]int) error {
	active := maps.Clone(percents)
	maps.DeleteFunc(active, func(_ string, percent int) bool { return percent == 100 })
	tagPercents.Store(&active)
	if len(active) == 0 {
		return nil
	}
	for i := range c.InboundConfigs {
		inbound := &c.InboundConfigs[i]
		percent, ok := active[inbound.Tag]
		if !ok {
			continue
		}
		var settings map[string]json.RawMessage
		var clients []map[string]any
		if json.Unmarshal(inbound.Settings, &settings) != nil || len(settings["clients"]) == 0 {
			continue
		}
		if err := json.Unmarshal(settings["clients"], &clients); err != nil {
			return fmt.Errorf("multiplier for inbound %q: %w", inbound.Tag, err)
		}
		for _, client := range clients {
			if email, _ := client["email"].(string); email != "" {
				client["email"] = alias(email, percent)
			}
		}
		raw, err := json.Marshal(clients)
		if err != nil {
			return err
		}
		settings["clients"] = raw
		if inbound.Settings, err = json.MarshalIndent(settings, "", "  "); err != nil {
			return err
		}
	}
	return c.aliasRoutingUsers(slices.Compact(slices.Sorted(maps.Values(active))))
}

func (c *Config) aliasRoutingUsers(percents []int) error {
	if len(c.RouterConfig) == 0 {
		return nil
	}
	var router map[string]json.RawMessage
	var rules []map[string]any
	if json.Unmarshal(c.RouterConfig, &router) != nil || len(router["rules"]) == 0 {
		return nil
	}
	if err := json.Unmarshal(router["rules"], &rules); err != nil {
		return fmt.Errorf("multiplier routing rules: %w", err)
	}
	for _, rule := range rules {
		users, ok := rule["user"].([]any)
		if !ok {
			continue
		}
		for _, user := range users {
			name, ok := user.(string)
			if !ok || strings.HasPrefix(name, "regexp:") {
				continue
			}
			for _, percent := range percents {
				rule["user"] = append(rule["user"].([]any), alias(name, percent))
			}
		}
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	router["rules"] = raw
	c.RouterConfig, err = json.MarshalIndent(router, "", "  ")
	return err
}
