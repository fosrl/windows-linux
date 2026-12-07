package main

import (
	dnsOverride "github.com/fosrl/olm/dns/override"
)

// uninstallDNSCleanup removes the machine-wide NRPT rule a tunnel adds, in
// case a tunnel that crashed left it behind.
func uninstallDNSCleanup() error {
	return dnsOverride.CleanupStaleState("")
}
