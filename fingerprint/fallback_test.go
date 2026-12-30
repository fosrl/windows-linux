package fingerprint

import "testing"

func TestFallbackCheck(t *testing.T) {
	on, off := new(true), new(false)
	var c fallbackCheck
	for _, step := range []struct {
		name            string
		api, powerShell *bool
		want            *bool
	}{
		{"nothing read", nil, nil, nil},
		{"API never worked", nil, off, off},
		{"API wins", on, off, on},
		{"API failed after working", nil, off, nil},
		{"API works again", off, on, off},
	} {
		got := c.value(step.api, step.powerShell)
		if (got == nil) != (step.want == nil) || disagree(got, step.want) {
			t.Errorf("%s: got %v, want %v", step.name, got, step.want)
		}
	}
}

// A failed API read must not bring back an older PowerShell value.
func TestFailedReadKeepsAPIValue(t *testing.T) {
	var c fallbackCheck
	powerShell := new(false)
	missed := map[string]int{}
	report := func(previous map[string]any, api *bool) map[string]any {
		next := map[string]any{}
		if v := c.value(api, powerShell); v != nil {
			next["diskEncrypted"] = *v
		}
		return mergePostures(previous, next, missed)
	}

	reported := report(nil, new(true))
	for i := range maxMissedReads {
		reported = report(reported, nil)
		if reported["diskEncrypted"] != true {
			t.Fatalf("failed read %d: got %v, want true", i+1, reported["diskEncrypted"])
		}
	}
	if reported = report(reported, nil); len(reported) != 0 {
		t.Errorf("after %d failed reads: got %v, want nothing", maxMissedReads+1, reported)
	}
}
