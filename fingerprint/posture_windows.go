package fingerprint

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/fosrl/newt/logger"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The posture checks are read through Windows APIs, in this process: they run
// every minute while connected, and starting PowerShell that often used a lot
// of CPU (issue #39). PowerShell only runs in gatherDevicePosture.

// PostureChecks are the device posture checks reported on Windows. A check that
// couldn't be read is nil and left out of the report: the server then says so
// instead of saying it is off.
type PostureChecks struct {
	// Platform-agnostic checks

	DiskEncrypted   *bool `json:"diskEncrypted,omitempty"`
	FirewallEnabled *bool `json:"firewallEnabled,omitempty"`
	TpmAvailable    *bool `json:"tpmAvailable,omitempty"`

	// Windows-specific posture check information

	WindowsAntivirusEnabled *bool `json:"windowsAntivirusEnabled,omitempty"`
}

const (
	// diskReadInterval is how often the disk's encryption is read. It takes a WMI
	// query, and decrypting a disk takes far longer than this.
	diskReadInterval = 10 * time.Minute
	wmiTimeout       = 10 * time.Second
)

// Values kept between reads. gatherMu guards them.
var (
	lastDiskEncrypted *bool
	lastDiskRead      time.Time
	// powerShellChecks are from the last PowerShell run, for checks the Windows
	// APIs can't read on this machine.
	powerShellChecks  PostureChecks
	diskFallback      fallbackCheck
	antivirusFallback fallbackCheck
)

// gatherPostureChecks reads the posture checks. fresh reads the disk's
// encryption even if it was read recently.
func gatherPostureChecks(fresh bool) *PostureChecks {
	if fresh || lastDiskEncrypted == nil || time.Since(lastDiskRead) >= diskReadInterval {
		lastDiskEncrypted = systemDriveEncrypted()
		lastDiskRead = time.Now()
	}
	return &PostureChecks{
		DiskEncrypted:           diskFallback.value(lastDiskEncrypted, powerShellChecks.DiskEncrypted),
		FirewallEnabled:         firewallEnabled(),
		TpmAvailable:            tpmAvailable(),
		WindowsAntivirusEnabled: antivirusFallback.value(antivirusEnabled(), powerShellChecks.WindowsAntivirusEnabled),
	}
}

const (
	localFirewallKey  = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\`
	policyFirewallKey = `SOFTWARE\Policies\Microsoft\WindowsFirewall\`
	firewallService   = `SYSTEM\CurrentControlSet\Services\MpsSvc`
	serviceDisabled   = 4
)

// firewallProfile is one of Windows Firewall's three network profiles, with
// where its on/off setting is stored. The first that is set wins.
type firewallProfile struct {
	name string
	keys []string
}

var firewallProfiles = []firewallProfile{
	{"domain", []string{
		policyFirewallKey + "DomainProfile",
		localFirewallKey + `Mdm\DomainProfile`,
		localFirewallKey + "DomainProfile",
	}},
	{"private", []string{
		policyFirewallKey + "PrivateProfile",
		policyFirewallKey + "StandardProfile",
		localFirewallKey + `Mdm\StandardProfile`,
		localFirewallKey + "StandardProfile",
	}},
	{"public", []string{
		policyFirewallKey + "PublicProfile",
		localFirewallKey + `Mdm\PublicProfile`,
		localFirewallKey + "PublicProfile",
	}},
}

// firewallEnabled reports whether Windows Firewall is on for every kind of
// network, or another firewall is on instead. It doesn't look at only the
// current network's profile: the tunnel is a network too, so connecting could
// change the answer and end the connection.
func firewallEnabled() *bool {
	on := true
	if start, err := registryDWORD(firewallService, "Start"); err == nil && start == serviceDisabled {
		on = false
	}
	for _, profile := range firewallProfiles {
		enabled, err := firewallProfileEnabled(profile)
		if err != nil {
			logger.Debug("Posture check: firewall: %s profile: %v", profile.name, err)
			return nil
		}
		on = on && enabled
	}
	if on {
		return new(true)
	}
	// Another firewall turns Windows Firewall off.
	other, err := securityCenterProductOn("FirewallProduct")
	if err != nil {
		logger.Debug("Posture check: firewall: other products: %v", err)
		return nil
	}
	return &other
}

func firewallProfileEnabled(profile firewallProfile) (bool, error) {
	for _, key := range profile.keys {
		value, err := registryDWORD(key, "EnableFirewall")
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		return value != 0, err
	}
	return false, errors.New("no setting found")
}

func registryDWORD(path, name string) (uint64, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, err
	}
	defer k.Close()
	value, _, err := k.GetIntegerValue(name)
	return value, err
}

var (
	procTbsiGetDeviceInfo   = windows.NewLazySystemDLL("tbs.dll").NewProc("Tbsi_GetDeviceInfo")
	procWscGetProviderState = windows.NewLazySystemDLL("wscapi.dll").NewProc("WscGetSecurityProviderHealth")
)

const tbsErrorTPMNotFound = 0x8028400F

func tpmAvailable() *bool {
	if err := procTbsiGetDeviceInfo.Find(); err != nil {
		return nil
	}
	// TPM_DEVICE_INFO: structVersion, tpmVersion, tpmInterfaceType, tpmImpRevision
	var info [4]uint32
	result, _, _ := procTbsiGetDeviceInfo.Call(unsafe.Sizeof(info), uintptr(unsafe.Pointer(&info)))
	switch uint32(result) {
	case 0:
		return new(true)
	case tbsErrorTPMNotFound:
		return new(false)
	}
	logger.Debug("Posture check: TPM: Tbsi_GetDeviceInfo returned %#x", uint32(result))
	return nil
}

const (
	wscProviderAntivirus = 4
	wscHealthGood        = 0
)

func antivirusEnabled() *bool {
	if procWscGetProviderState.Find() == nil {
		health := int32(-1)
		result, _, _ := procWscGetProviderState.Call(wscProviderAntivirus, uintptr(unsafe.Pointer(&health)))
		if uint32(result) == uint32(windows.S_OK) && health == wscHealthGood {
			return new(true)
		}
	}
	// Anything else can also mean its definitions are out of date, so ask whether
	// a product is on.
	on, err := securityCenterProductOn("AntiVirusProduct")
	if err != nil {
		logger.Debug("Posture check: antivirus: %v", err)
		return nil
	}
	return &on
}

// securityCenterProductOn reports whether a product of this class registered
// with Windows Security Center is on.
func securityCenterProductOn(class string) (bool, error) {
	var states []uint32
	err := queryWMI(`root\SecurityCenter2`, "SELECT productState FROM "+class, func(item *ole.IDispatch) error {
		value, err := oleutil.GetProperty(item, "productState")
		if err != nil {
			return err
		}
		defer value.Clear()
		states = append(states, uint32(value.Val))
		return nil
	})
	if err != nil {
		return false, err
	}
	return productOn(states), nil
}

// Win32_EncryptableVolume.GetConversionStatus values.
const (
	volumeFullyEncrypted       = 1
	volumeEncryptionInProgress = 2
)

func systemDriveEncrypted() *bool {
	dir, err := windows.GetSystemWindowsDirectory()
	if err != nil || len(dir) < 2 {
		return nil
	}
	var encrypted *bool
	err = queryWMI(
		`root\cimv2\Security\MicrosoftVolumeEncryption`,
		fmt.Sprintf("SELECT * FROM Win32_EncryptableVolume WHERE DriveLetter = '%s'", strings.ToUpper(dir[:2])),
		func(item *ole.IDispatch) error {
			result, err := oleutil.CallMethod(item, "ExecMethod_", "GetConversionStatus")
			if err != nil {
				return err
			}
			defer result.Clear()
			out := result.ToIDispatch()
			if out == nil {
				return errors.New("GetConversionStatus returned nothing")
			}
			code, err := oleutil.GetProperty(out, "ReturnValue")
			if err != nil {
				return err
			}
			defer code.Clear()
			if uint32(code.Val) != 0 {
				return fmt.Errorf("GetConversionStatus returned %#x", uint32(code.Val))
			}
			status, err := oleutil.GetProperty(out, "ConversionStatus")
			if err != nil {
				return err
			}
			defer status.Clear()
			encrypted = new(status.Val == volumeFullyEncrypted || status.Val == volumeEncryptionInProgress)
			return nil
		},
	)
	if err != nil {
		logger.Debug("Posture check: disk encryption: %v", err)
		return nil
	}
	return encrypted
}

// wmiSlot is held by the running WMI query. One that hangs keeps it, so later
// queries fail instead of piling up behind it.
var wmiSlot = make(chan struct{}, 1)

// queryWMI calls each for every object a WMI query returns. each must not keep
// the object. After an error each may still be running, so what it collected must
// not be used.
func queryWMI(namespace, query string, each func(*ole.IDispatch) error) error {
	select {
	case wmiSlot <- struct{}{}:
	default:
		return errors.New("an earlier WMI query is still running")
	}
	done := make(chan error, 1)
	go func() {
		defer func() { <-wmiSlot }()
		done <- runWMIQuery(namespace, query, each)
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(wmiTimeout):
		return fmt.Errorf("WMI query took longer than %v", wmiTimeout)
	}
}

func runWMIQuery(namespace, query string, each func(*ole.IDispatch) error) error {
	// COM is set up per thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const alreadyInitialized = 1 // S_FALSE, which go-ole returns as an error
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		if oleErr, ok := errors.AsType[*ole.OleError](err); !ok || oleErr.Code() != alreadyInitialized {
			return fmt.Errorf("initialize COM: %w", err)
		}
	}
	defer ole.CoUninitialize()

	unknown, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		return fmt.Errorf("create WMI locator: %w", err)
	}
	defer unknown.Release()
	locator, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return fmt.Errorf("WMI locator: %w", err)
	}
	defer locator.Release()

	// The BitLocker namespace refuses connections that aren't encrypted.
	if err := setWMISecurity(locator); err != nil {
		return err
	}
	serviceVar, err := oleutil.CallMethod(locator, "ConnectServer", ".", namespace)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", namespace, err)
	}
	defer serviceVar.Clear()
	service := serviceVar.ToIDispatch()
	if err := setWMISecurity(service); err != nil {
		return err
	}

	resultVar, err := oleutil.CallMethod(service, "ExecQuery", query)
	if err != nil {
		return fmt.Errorf("query %s: %w", namespace, err)
	}
	defer resultVar.Clear()
	result := resultVar.ToIDispatch()
	// ExecQuery returns before the query ran; Count waits for it and has its error.
	count, err := oleutil.GetProperty(result, "Count")
	if err != nil {
		return fmt.Errorf("query %s: %w", namespace, err)
	}
	_ = count.Clear()
	return oleutil.ForEach(result, func(v *ole.VARIANT) error {
		defer v.Clear()
		return each(v.ToIDispatch())
	})
}

func setWMISecurity(object *ole.IDispatch) error {
	const (
		impersonate   = 3 // wbemImpersonationLevelImpersonate
		packetPrivacy = 6 // wbemAuthenticationLevelPktPrivacy
	)
	securityVar, err := oleutil.GetProperty(object, "Security_")
	if err != nil {
		return fmt.Errorf("WMI security: %w", err)
	}
	defer securityVar.Clear()
	security := securityVar.ToIDispatch()
	if _, err := oleutil.PutProperty(security, "ImpersonationLevel", impersonate); err != nil {
		return fmt.Errorf("WMI impersonation level: %w", err)
	}
	if _, err := oleutil.PutProperty(security, "AuthenticationLevel", packetPrivacy); err != nil {
		return fmt.Errorf("WMI authentication level: %w", err)
	}
	return nil
}
