package fingerprint

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/fosrl/newt/logger"
	"github.com/fosrl/windows-linux/config"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const powerShellTimeout = 60 * time.Second
const powerShellRetryTimeout = 20 * time.Second
const systemQueryMaxAttempts = 2
const systemQueryRetryBackoff = 750 * time.Millisecond

// One PowerShell process reads the serial number, plus the disk encryption and
// antivirus for machines where posture_windows.go can't read them.
// $serial is captured synchronously first so a slow/hanging BitLocker or
// antivirus query can never prevent it from being emitted: those run
// concurrently on in-process runspaces (no extra powershell.exe processes)
// bounded by a single shared deadline, so a hang in one of them leaves that
// check unknown (null) instead of taking down the whole script and losing the
// serial number.
const windowsSystemQueryScript = `
$ErrorActionPreference = 'SilentlyContinue'

$serial = (Get-CimInstance Win32_ComputerSystemProduct | Select-Object -ExpandProperty IdentifyingNumber)

function Start-Async {
    param([scriptblock]$ScriptBlock)
    $ps = [powershell]::Create()
    [void]$ps.AddScript($ScriptBlock.ToString())
    [PSCustomObject]@{ PS = $ps; Handle = $ps.BeginInvoke() }
}

$tasks = @{
    diskEncrypted = Start-Async {
        $ErrorActionPreference = 'SilentlyContinue'
        $status = Get-BitLockerVolume -MountPoint $env:SystemDrive | Select-Object -ExpandProperty VolumeStatus
        if ($null -ne $status) { ($status -eq 'FullyEncrypted' -or $status -eq 'EncryptionInProgress') }
    }
    antivirusProductStates = Start-Async {
        try {
            $products = @(Get-CimInstance -Namespace 'root/SecurityCenter2' -ClassName AntiVirusProduct -ErrorAction Stop)
            [PSCustomObject]@{ States = @($products | ForEach-Object { [uint32]$_.productState }) }
        } catch {}
    }
}

$deadline = (Get-Date).AddSeconds(20)
$diskEncrypted = $null
$antivirusProductStates = $null

foreach ($key in $tasks.Keys) {
    $task = $tasks[$key]
    $remainingMs = [Math]::Max(0, [int](($deadline - (Get-Date)).TotalMilliseconds))
    if ($task.Handle.AsyncWaitHandle.WaitOne($remainingMs)) {
        try {
            $result = $task.PS.EndInvoke($task.Handle) | Select-Object -First 1
            if ($null -ne $result) {
                switch ($key) {
                    'diskEncrypted' { $diskEncrypted = [bool]$result }
                    'antivirusProductStates' { $antivirusProductStates = @($result.States) }
                }
            }
        } catch {}
        $task.PS.Dispose()
    }
    # If the task didn't complete in time, its runspace is left running and is
    # abandoned rather than blocked on here; the short-lived host process
    # exits (or is killed by the caller's timeout) shortly after this script
    # returns, which reclaims it.
}

[PSCustomObject]@{
  serialNumber = $serial
  diskEncrypted = $diskEncrypted
  antivirusProductStates = $antivirusProductStates
} | ConvertTo-Json -Compress
`

type windowsSystemQueryResult struct {
	SerialNumber string `json:"serialNumber"`
	// Nil when they couldn't be read.
	DiskEncrypted          *bool    `json:"diskEncrypted"`
	AntivirusProductStates []uint32 `json:"antivirusProductStates"`
}

func gatherDevicePosture() (*Fingerprint, *PostureChecks) {
	logger.Debug("Fingerprint: gatherDevicePosture() starting")

	var username string
	if u, err := user.Current(); err == nil {
		username = u.Username
	}

	var (
		hostname      string
		osVersion     string
		kernelVersion string
		deviceModel   string
		sysQuery      windowsSystemQueryResult
		sysQueryOK    bool
		wg            sync.WaitGroup
	)

	wg.Go(func() {
		hostname, _ = os.Hostname()
	})

	wg.Go(func() {
		osVersion, kernelVersion = getWindowsVersion()
	})

	wg.Go(func() {
		deviceModel = getDeviceModelFromRegistry()
	})

	wg.Go(func() {
		sysQuery, sysQueryOK = gatherWindowsSystemQueries()
	})

	wg.Wait()

	serialNumber := resolveSerialNumber(sysQueryOK, sysQuery.SerialNumber)
	platformFP := computePlatformFingerprint(serialNumber)

	fp := &Fingerprint{
		Username:            username,
		Hostname:            hostname,
		Platform:            "windows",
		OSVersion:           osVersion,
		KernelVersion:       kernelVersion,
		Architecture:        runtime.GOARCH,
		DeviceModel:         deviceModel,
		SerialNumber:        serialNumber,
		PlatformFingerprint: platformFP,
	}

	if sysQueryOK {
		powerShellChecks = PostureChecks{DiskEncrypted: sysQuery.DiskEncrypted}
		if sysQuery.AntivirusProductStates != nil {
			powerShellChecks.WindowsAntivirusEnabled = new(productOn(sysQuery.AntivirusProductStates))
		}
	}
	postures := gatherPostureChecks(true)
	if sysQueryOK {
		// Both were just read, so they should match.
		warnIfDifferent("disk encryption", postures.DiskEncrypted, powerShellChecks.DiskEncrypted)
		warnIfDifferent("antivirus", postures.WindowsAntivirusEnabled, powerShellChecks.WindowsAntivirusEnabled)
	}

	logger.Debug("Fingerprint: gatherDevicePosture() finished (hostname=%q, model=%q, hasSerial=%v, sysQueryOK=%v)",
		fp.Hostname, fp.DeviceModel, fp.SerialNumber != "", sysQueryOK)
	return fp, postures
}

func warnIfDifferent(check string, api, powerShell *bool) {
	if disagree(api, powerShell) {
		logger.Warn("Posture check: %s: the Windows API says %v but PowerShell says %v; using the API", check, *api, *powerShell)
	}
}

// gatherWindowsSystemQueries runs the single-process PowerShell system query,
// retrying the whole invocation once if it fails outright (e.g. a transient
// exec/parse error) rather than giving up on the first hiccup. The retry uses
// a shorter timeout than the initial attempt so a truly wedged PowerShell
// host can't multiply the worst-case blocking time (StartTunnel blocks on
// this synchronously on a cache miss).
func gatherWindowsSystemQueries() (windowsSystemQueryResult, bool) {
	var lastErr error
	for attempt := 1; attempt <= systemQueryMaxAttempts; attempt++ {
		timeout := powerShellTimeout
		if attempt > 1 {
			timeout = powerShellRetryTimeout
		}

		result, err := runSystemQueryOnce(timeout)
		if err == nil {
			return result, true
		}

		lastErr = err
		if attempt < systemQueryMaxAttempts {
			logger.Debug("Fingerprint: system query attempt %d/%d failed, retrying: %v", attempt, systemQueryMaxAttempts, err)
			time.Sleep(systemQueryRetryBackoff)
		}
	}

	logger.Debug("Fingerprint: system query failed after %d attempts: %v", systemQueryMaxAttempts, lastErr)
	return windowsSystemQueryResult{}, false
}

func runSystemQueryOnce(timeout time.Duration) (windowsSystemQueryResult, error) {
	logger.Debug("Fingerprint: reading the serial number via single PowerShell invocation")

	out, err := runPowerShellScript(windowsSystemQueryScript, timeout)
	if err != nil {
		return windowsSystemQueryResult{}, fmt.Errorf("system query script failed: %w", err)
	}

	rawOutput := strings.TrimSpace(string(out))
	logger.Debug("Fingerprint: system query raw output: %q", rawOutput)

	var result windowsSystemQueryResult
	if err := json.Unmarshal([]byte(rawOutput), &result); err != nil {
		return windowsSystemQueryResult{}, fmt.Errorf("failed to parse system query JSON: %w", err)
	}

	logger.Debug("Fingerprint: system query parsed (hasSerial=%v, hasDiskEncrypted=%v, avStates=%d)",
		strings.TrimSpace(result.SerialNumber) != "",
		result.DiskEncrypted != nil,
		len(result.AntivirusProductStates),
	)
	return result, nil
}

func runPowerShellScript(script string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(
		ctx,
		getPowerShellPath(),
		"-NoProfile",
		"-NonInteractive",
		"-Command",
		script,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Output()
}

type rtlOsVersionInfoEx struct {
	dwOSVersionInfoSize uint32
	dwMajorVersion      uint32
	dwMinorVersion      uint32
	dwBuildNumber       uint32
	dwPlatformId        uint32
	szCSDVersion        [128]uint16
}

func getWindowsVersion() (string, string) {
	ntdll := syscall.NewLazyDLL("ntdll.dll")
	proc := ntdll.NewProc("RtlGetVersion")

	var info rtlOsVersionInfoEx
	info.dwOSVersionInfoSize = uint32(unsafe.Sizeof(info))

	_, _, _ = proc.Call(uintptr(unsafe.Pointer(&info)))

	marketingName := "Windows 10"
	if info.dwMajorVersion == 10 && info.dwBuildNumber >= 22000 {
		marketingName = "Windows 11"
	} else if info.dwMajorVersion < 10 {
		marketingName = fmt.Sprintf("Windows %d", info.dwMajorVersion)
	}

	osVersionFull := fmt.Sprintf("%s (%d.%d.%d)",
		marketingName,
		info.dwMajorVersion,
		info.dwMinorVersion,
		info.dwBuildNumber,
	)

	return osVersionFull, osVersionFull
}

func getDeviceModelFromRegistry() string {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\SystemInformation`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer k.Close()

	model, _, _ := k.GetStringValue("SystemProductName")
	return model
}

func getSerialFromRegistry() string {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`HARDWARE\DESCRIPTION\System\BIOS`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer k.Close()

	serial, _, _ := k.GetStringValue("SystemSerialNumber")
	return strings.TrimSpace(serial)
}

// resolveSerialNumber picks the serial number that feeds computePlatformFingerprint.
// A serial that was successfully resolved is cached to disk; if every source
// fails on a given run (e.g. a transient WMI/registry hiccup), the last
// known-good cached serial is reused instead of returning "". That matters
// because computePlatformFingerprint omits the serial component entirely when
// it's empty, which changes the hash's structure - not just its value - and
// would otherwise make a purely transient failure look like a new device.
func resolveSerialNumber(sysQueryOK bool, wmiSerial string) string {
	wmiSerial = strings.TrimSpace(wmiSerial)
	if sysQueryOK && isUsefulSerial(wmiSerial) {
		saveCachedSerial(wmiSerial)
		return wmiSerial
	}

	if regSerial := getSerialFromRegistry(); isUsefulSerial(regSerial) {
		saveCachedSerial(regSerial)
		return regSerial
	}

	if sysQueryOK && wmiSerial != "" {
		saveCachedSerial(wmiSerial)
		return wmiSerial
	}

	if cached := loadCachedSerial(); cached != "" {
		logger.Debug("Fingerprint: all serial sources failed this run, falling back to cached serial")
		return cached
	}

	return ""
}

// getPowerShellPath returns the full path to PowerShell executable.
// It uses the Windows system directory to construct the path, which ensures
// PowerShell can be found even when it's not in PATH (e.g., in service contexts).
func getPowerShellPath() string {
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		logger.Debug("Fingerprint: failed to get system directory, falling back to 'powershell.exe': %v", err)
		return "powershell.exe"
	}
	return filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe")
}

func cpuFingerprint() string {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`HARDWARE\DESCRIPTION\System\CentralProcessor\0`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer k.Close()

	var parts []string

	if v, _, err := k.GetStringValue("VendorIdentifier"); err == nil {
		parts = append(parts, "vendor="+normalize(v))
	}
	if v, _, err := k.GetStringValue("ProcessorNameString"); err == nil {
		parts = append(parts, "model_name="+normalize(v))
	}
	if v, _, err := k.GetStringValue("Identifier"); err == nil {
		parts = append(parts, "identifier="+normalize(v))
	}

	return strings.Join(parts, "|")
}

func dmiFingerprint() string {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\SystemInformation`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer k.Close()

	var parts []string

	read := func(name, key string) {
		if v, _, err := k.GetStringValue(name); err == nil && v != "" {
			parts = append(parts, key+"="+normalize(v))
		}
	}

	read("SystemManufacturer", "sys_vendor")
	read("SystemProductName", "product_name")
	read("SystemSKU", "sku")
	read("BaseBoardManufacturer", "board_vendor")
	read("BaseBoardProduct", "board_name")

	return strings.Join(parts, "|")
}

// serialCachePath is in the user data directory of the account gathering the
// fingerprint, which for the manager service is LocalSystem's.
func serialCachePath() string {
	return filepath.Join(config.UserDataDir(), serialCacheFileName)
}
