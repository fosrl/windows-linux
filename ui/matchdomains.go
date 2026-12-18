package ui

import (
	"fmt"
	"net/netip"
	"strings"

	olmdns "github.com/fosrl/olm/dns"
	"github.com/fosrl/windows-linux/config"
)

// MatchDomainEntry is one row of the match domains editor on the Connection
// tab. It mirrors olm's dns.MatchDomain, which writes plain entries as bare
// strings, so the frontend always gets objects instead.
type MatchDomainEntry struct {
	Domain string `json:"domain"`
	// Servers are the DNS servers for the domain, as IP addresses with an
	// optional port. Empty uses the upstream DNS servers.
	Servers []string `json:"servers"`
	// Tunnel is nil to follow the DNS Over Tunnel setting, true to send the
	// queries through the tunnel and false to send them over the local network.
	Tunnel *bool `json:"tunnel"`
}

func matchDomainEntries(domains []olmdns.MatchDomain) []MatchDomainEntry {
	entries := make([]MatchDomainEntry, 0, len(domains))
	for _, d := range domains {
		servers := append([]string{}, d.Servers...)
		entries = append(entries, MatchDomainEntry{Domain: d.Domain, Servers: servers, Tunnel: d.Tunnel})
	}
	return entries
}

// parseMatchDomainEntries checks the editor's rows and turns them into match
// domains. Rows left completely empty are dropped. The error names the row's
// domain, so the sheet can show it.
func parseMatchDomainEntries(entries []MatchDomainEntry) ([]olmdns.MatchDomain, error) {
	domains := make([]olmdns.MatchDomain, 0, len(entries))
	for _, entry := range entries {
		domain := strings.TrimSpace(entry.Domain)
		servers := make([]string, 0, len(entry.Servers))
		for _, server := range entry.Servers {
			if server = strings.TrimSpace(server); server != "" {
				servers = append(servers, server)
			}
		}
		if domain == "" {
			if len(servers) == 0 {
				continue
			}
			return nil, fmt.Errorf("Enter a domain for the DNS servers %s", strings.Join(servers, ", "))
		}
		if strings.ContainsAny(domain, " \t,") {
			return nil, fmt.Errorf("%q isn't a domain. Enter one domain per row, like *.corp.internal", domain)
		}
		for _, server := range servers {
			if _, err := olmdns.NormalizeDNSServer(server); err != nil {
				return nil, fmt.Errorf("%s: %q isn't an IP address (e.g., 10.0.0.53 or 10.0.0.53:5353)", domain, server)
			}
			if entry.Tunnel != nil && *entry.Tunnel && !isIPv4Server(server) {
				return nil, fmt.Errorf("%s: DNS servers reached through the tunnel must be IPv4 addresses", domain)
			}
		}
		if len(servers) == 0 {
			servers = nil
		}
		domains = append(domains, olmdns.MatchDomain{Domain: domain, Servers: servers, Tunnel: entry.Tunnel})
	}
	return domains, nil
}

func isIPv4Server(server string) bool {
	if addr, err := netip.ParseAddr(strings.Trim(server, "[]")); err == nil {
		return addr.Unmap().Is4()
	}
	if ap, err := netip.ParseAddrPort(server); err == nil {
		return ap.Addr().Unmap().Is4()
	}
	return false
}

// matchDomainsSaveToOrg reports whether the match domains editor saves to the
// org rather than to the settings for all organizations: when the org has its
// own settings, or a match domains list of its own that it would keep using.
func matchDomainsSaveToOrg(org config.OrgConfig) bool {
	return org.HasOwnSettings() || org.MatchDomains != nil
}

// applyMatchDomains validates and saves the match domains editor. Like the
// rest of the Connection tab, the list goes to the current org's own settings
// if it has them, otherwise to the ones for all organizations.
func applyMatchDomains(entries []MatchDomainEntry) SettingsResult {
	if configManager == nil || configManager.GetUserSettingsDisabled() {
		return SettingsResult{Settings: currentSettings()}
	}
	current := currentSettings()
	for _, field := range current.Managed {
		if field == "matchDomains" {
			return SettingsResult{Settings: current}
		}
	}
	domains, err := parseMatchDomainEntries(entries)
	if err != nil {
		return SettingsResult{Settings: current, Field: "matchDomains", Error: err.Error()}
	}

	var saved bool
	orgID, _ := currentOrgInfo()
	if orgID != "" && matchDomainsSaveToOrg(configManager.GetOrgConfig(orgID)) {
		// Non-nil even when empty, so the org keeps matching every domain
		// rather than going back to the global list.
		saved = configManager.UpdateOrgConfig(orgID, config.OrgConfig{MatchDomains: domains})
	} else {
		if len(domains) == 0 {
			domains = nil
		}
		saved = configManager.SetMatchDomains(domains)
	}
	if !saved {
		showError(settingsWindowOrNil(), "Save Failed", "Failed to save settings. Please try again.")
	}
	return SettingsResult{Settings: currentSettings()}
}
