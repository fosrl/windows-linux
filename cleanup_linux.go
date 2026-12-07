package main

// uninstallDNSCleanup has nothing to do on Linux: the DNS override is tied to
// the tunnel interface and goes away with it.
func uninstallDNSCleanup() error {
	return nil
}
