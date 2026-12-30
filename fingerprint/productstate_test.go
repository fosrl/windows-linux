package fingerprint

import "testing"

func TestProductOn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		states []uint32
		want   bool
	}{
		{"none", nil, false},
		{"Defender on", []uint32{397568}, true},                      // 0x061100
		{"Defender off", []uint32{393472}, false},                    // 0x060100
		{"on, definitions out of date", []uint32{397584}, true},      // 0x061110
		{"Defender off, another on", []uint32{393472, 266240}, true}, // 0x041000
	} {
		if got := productOn(tc.states); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
