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
