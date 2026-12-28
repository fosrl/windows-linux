package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	olmdns "github.com/fosrl/olm/dns"
)

func TestConfigFileReadsMatchDomainStringsAndObjects(t *testing.T) {
	path := filepath.Join(t.TempDir(), ConfigFileName)
	data := `{
  "dnsMatchDomains": ["*.proxy.internal", {"domain": "*.corp.internal", "servers": ["10.0.0.53"], "tunnel": true}],
  "orgs": {"acme": {"dnsMatchDomains": [{"domain": "*.lan", "servers": ["192.168.1.1"], "tunnel": false}]}}
}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, ok := loadConfigFile(path)
	if !ok {
		t.Fatal("config file didn't load")
	}
	tunnel, local := true, false
	want := []olmdns.MatchDomain{
		{Domain: "*.proxy.internal"},
		{Domain: "*.corp.internal", Servers: []string{"10.0.0.53"}, Tunnel: &tunnel},
	}
	if !reflect.DeepEqual(cfg.MatchDomains, want) {
		t.Errorf("global: got %+v, want %+v", cfg.MatchDomains, want)
	}

	cm := &ConfigManager{config: cfg}
	wantOrg := []olmdns.MatchDomain{{Domain: "*.lan", Servers: []string{"192.168.1.1"}, Tunnel: &local}}
	if got := cm.EffectiveSettings("acme", nil).MatchDomains; !reflect.DeepEqual(got, wantOrg) {
		t.Errorf("org: got %+v, want %+v", got, wantOrg)
	}
	if got := cm.EffectiveSettings("other", nil).MatchDomains; !reflect.DeepEqual(got, want) {
		t.Errorf("other org: got %+v, want %+v", got, want)
	}

	// Entries without servers or a tunnel setting are saved as strings, so
	// older versions can still read the file.
	out, err := json.Marshal(cfg.MatchDomains)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != `["*.proxy.internal",{"domain":"*.corp.internal","servers":["10.0.0.53"],"tunnel":true}]` {
		t.Errorf("saved as %s", got)
	}
}

func TestServerMatchDomainRoutesWin(t *testing.T) {
	cm := &ConfigManager{config: &Config{
		MatchDomains: olmdns.MatchDomainsFromStrings([]string{"*.mine.internal"}),
	}}

	var server ClientSettings
	if err := json.Unmarshal([]byte(`{
  "matchDomains": ["*.proxy.internal", "*.corp.internal"],
  "matchDomainRoutes": [{"domain": "*.proxy.internal"}, {"domain": "*.corp.internal", "servers": ["10.0.0.53"], "tunnel": true}]
}`), &server); err != nil {
		t.Fatal(err)
	}
	got := cm.EffectiveSettings("acme", &server).MatchDomains
	if len(got) != 2 || len(got[1].Servers) != 1 || got[1].Tunnel == nil || !*got[1].Tunnel {
		t.Errorf("server routes not used: %+v", got)
	}

	// A server that predates matchDomainRoutes only sends the patterns.
	older := &ClientSettings{MatchDomains: []string{"*.proxy.internal"}}
	want := olmdns.MatchDomainsFromStrings([]string{"*.proxy.internal"})
	if got := cm.EffectiveSettings("acme", older).MatchDomains; !reflect.DeepEqual(got, want) {
		t.Errorf("older server: got %+v, want %+v", got, want)
	}
}

func TestOrgMatchDomainsFollowOwnSettings(t *testing.T) {
	global := olmdns.MatchDomainsFromStrings([]string{"*.corp.internal"})
	cm := &ConfigManager{
		configPath: t.TempDir() + "/pangolin.json",
		config:     &Config{MatchDomains: global},
	}

	// Own settings start with a copy of the global list.
	if !cm.GiveOrgOwnSettings("a") {
		t.Fatal("GiveOrgOwnSettings failed")
	}
	if got := cm.GetOrgConfig("a").MatchDomains; !reflect.DeepEqual(got, global) {
		t.Errorf("copied list = %+v, want %+v", got, global)
	}

	// An empty list of the org's own matches every domain and survives a save.
	if !cm.UpdateOrgConfig("a", OrgConfig{MatchDomains: []olmdns.MatchDomain{}}) {
		t.Fatal("UpdateOrgConfig failed")
	}
	reloaded := &ConfigManager{configPath: cm.configPath}
	reloaded.config = reloaded.load()
	if got := reloaded.GetOrgConfig("a").MatchDomains; got == nil || len(got) != 0 {
		t.Errorf("own empty list after reload = %#v, want an empty list", got)
	}
	if got := reloaded.EffectiveSettings("a", nil).MatchDomains; len(got) != 0 {
		t.Errorf("effective = %+v, want no match domains", got)
	}

	// Reset gives the org the global list again.
	if !cm.ResetOrgConfig("a") {
		t.Fatal("ResetOrgConfig failed")
	}
	if got := cm.EffectiveSettings("a", nil).MatchDomains; !reflect.DeepEqual(got, global) {
		t.Errorf("after reset = %+v, want %+v", got, global)
	}
}
