package domain_test

import (
	"strings"
	"testing"

	"github.com/apourman/qbs/core/sandboxes/domain"
)

func TestEachLackSaysWhatToDo(t *testing.T) {
	for lack, names := range map[domain.Lack]string{
		domain.NoHypervisor: "Windows Hypervisor Platform", domain.NoVirtualization: "BIOS or UEFI",
		domain.NoIntelKVM: "kvm_intel", domain.NoAMDKVM: "kvm_amd", domain.NoRight: "usermod -aG kvm",
	} {
		help := lack.Help()
		if all := help.What + help.Command + strings.Join(help.Steps, " "); help.What == "" || len(help.Steps) == 0 || !strings.Contains(all, names) {
			t.Errorf("%s: %+v", lack, help)
		}
	}
}
