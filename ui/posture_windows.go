package ui

// postureSettings is the button label and link that open where a posture check
// is fixed. The TPM has none: it is turned on in the device's firmware.
func postureSettings(checkID string) (label, url string) {
	switch checkID {
	case "osVersion":
		return "Open Windows Update", "ms-settings:windowsupdate"
	case "diskEncrypted":
		return "Open Settings", "ms-settings:deviceencryption"
	case "firewallEnabled":
		return "Open Windows Security", "windowsdefender://network/"
	case "windowsAntivirusEnabled":
		return "Open Windows Security", "windowsdefender://threat/"
	}
	return "", ""
}
