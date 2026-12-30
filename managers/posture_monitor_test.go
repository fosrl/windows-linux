package managers

import (
	"errors"
	"testing"
)

func TestPosturePusherSendsOnlyChanges(t *testing.T) {
	var sent []map[string]any
	var fail error
	p := &posturePusher{push: func(postures map[string]any) error {
		if fail != nil {
			return fail
		}
		sent = append(sent, postures)
		return nil
	}}
	on := map[string]any{"firewallEnabled": true}
	off := map[string]any{"firewallEnabled": false}

	p.started(on)
	p.update(map[string]any{"firewallEnabled": true})
	if len(sent) != 0 {
		t.Fatalf("sent values the tunnel already had: %v", sent)
	}

	fail = errors.New("not listening yet")
	p.update(off)
	fail = nil
	p.update(off)
	p.update(off)
	if len(sent) != 1 || sent[0]["firewallEnabled"] != false {
		t.Fatalf("want the change sent once after the failed try, got %v", sent)
	}
}

func TestPosturePusherSendsToATunnelItDidNotStart(t *testing.T) {
	sent := 0
	p := &posturePusher{push: func(map[string]any) error { sent++; return nil }}
	p.update(map[string]any{"firewallEnabled": true})
	if sent != 1 {
		t.Fatalf("sent %d times, want 1", sent)
	}
}
