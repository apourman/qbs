package data

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/apourman/qbs/core/sandboxes/domain"
)

// HypervisorPart is Windows Hypervisor Platform.
type HypervisorPart struct{}

// Lacks implements domain.WindowsPart.
func (HypervisorPart) Lacks() domain.Lack { return lacks() }

// switchOn runs Windows's own tool as an administrator, which Windows asks the user for. 3010
// says that it worked and that a restart is left.
const switchOn = `$ErrorActionPreference = "Stop"
$done = Start-Process -FilePath "$env:SystemRoot\System32\dism.exe" -ArgumentList "/online /enable-feature /featurename:HypervisorPlatform /all /norestart" -Verb RunAs -WindowStyle Hidden -Wait -PassThru
if ($done.ExitCode -ne 0 -and $done.ExitCode -ne 3010) { exit $done.ExitCode }`

// SwitchOn implements domain.WindowsPart.
func (HypervisorPart) SwitchOn() error {
	program := filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
	if said, err := exec.Command(program, "-NoProfile", "-NonInteractive", "-Command", switchOn).CombinedOutput(); err != nil {
		return fmt.Errorf("Windows Hypervisor Platform was not switched on: %w %s", err, said)
	}
	return nil
}
