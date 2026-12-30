package fingerprint

import (
	"reflect"
	"testing"
)

func TestMergePosturesKeepsLastValueThroughFailedReads(t *testing.T) {
	missed := map[string]int{}
	current := map[string]any{"firewallEnabled": true, "diskEncrypted": true}
	for i := 1; i <= maxMissedReads; i++ {
		current = mergePostures(current, map[string]any{"diskEncrypted": true}, missed)
		if current["firewallEnabled"] != true {
			t.Fatalf("value dropped after %d failed reads", i)
		}
	}
	current = mergePostures(current, map[string]any{"diskEncrypted": true}, missed)
	if want := map[string]any{"diskEncrypted": true}; !reflect.DeepEqual(current, want) {
		t.Fatalf("got %v, want %v", current, want)
	}
}

func TestMergePosturesReportsChangesAtOnce(t *testing.T) {
	missed := map[string]int{"firewallEnabled": 3}
	got := mergePostures(map[string]any{"firewallEnabled": true}, map[string]any{"firewallEnabled": false}, missed)
	if got["firewallEnabled"] != false || len(missed) != 0 {
		t.Fatalf("got %v, missed %v", got, missed)
	}
}

func TestUnreadChecksAreLeftOut(t *testing.T) {
	off := false
	got := (&PostureChecks{FirewallEnabled: &off}).ToMap()
	if want := map[string]any{"firewallEnabled": false}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
