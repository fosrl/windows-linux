package ui

import (
	"reflect"
	"strings"
	"testing"

	olmdns "github.com/fosrl/olm/dns"
)

func TestParseMatchDomainEntries(t *testing.T) {
	yes, no := true, false
	got, err := parseMatchDomainEntries([]MatchDomainEntry{
		{Domain: " *.corp.internal ", Servers: []string{" 10.0.0.53", "", "10.0.0.54:5353"}, Tunnel: &yes},
		{Domain: "", Servers: []string{""}},
		{Domain: "*.lan", Servers: []string{"fd00::1"}, Tunnel: &no},
		{Domain: "*.proxy.internal"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []olmdns.MatchDomain{
		{Domain: "*.corp.internal", Servers: []string{"10.0.0.53", "10.0.0.54:5353"}, Tunnel: &yes},
		{Domain: "*.lan", Servers: []string{"fd00::1"}, Tunnel: &no},
		{Domain: "*.proxy.internal"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !got[2].IsPlain() {
		t.Error("an entry without servers or tunnel should stay plain")
	}
}

func TestParseMatchDomainEntriesErrors(t *testing.T) {
	yes := true
	cases := []struct {
		name    string
		entry   MatchDomainEntry
		message string
	}{
		{"servers without a domain", MatchDomainEntry{Servers: []string{"10.0.0.53"}}, "Enter a domain"},
		{"two domains in one row", MatchDomainEntry{Domain: "*.a, *.b"}, "one domain per row"},
		{"hostname as server", MatchDomainEntry{Domain: "*.a", Servers: []string{"dns.example.com"}}, "isn't an IP address"},
		{"IPv6 through the tunnel", MatchDomainEntry{Domain: "*.a", Servers: []string{"[fd00::1]:53"}, Tunnel: &yes}, "IPv4"},
	}
	for _, c := range cases {
		_, err := parseMatchDomainEntries([]MatchDomainEntry{c.entry})
		if err == nil || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: err = %v, want one containing %q", c.name, err, c.message)
		}
	}
}
