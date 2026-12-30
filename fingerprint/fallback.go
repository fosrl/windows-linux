package fingerprint

// fallbackCheck is a posture check read through a Windows API, with the value
// from the last PowerShell run to stand in on machines where the API doesn't
// work.
type fallbackCheck struct {
	apiWorks bool // the API has read this check since the service started
}

// value returns what to report. Once the API has read the check, a failed read
// is unknown instead of the PowerShell value, which can be hours older than
// what the API last said. The cache then keeps the API's last value for a while.
func (c *fallbackCheck) value(api, powerShell *bool) *bool {
	if api != nil {
		c.apiWorks = true
	}
	if c.apiWorks {
		return api
	}
	return powerShell
}

// disagree reports whether both were read and differ.
func disagree(a, b *bool) bool {
	return a != nil && b != nil && *a != *b
}
