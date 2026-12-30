package fingerprint

// productOn reports whether any of these Windows Security Center products is on.
// The second byte of productState is 0x10 or 0x11 while a product is running;
// the last says whether its definitions are up to date, which isn't required.
func productOn(states []uint32) bool {
	for _, state := range states {
		if running := state >> 8 & 0xff; running == 0x10 || running == 0x11 {
			return true
		}
	}
	return false
}
