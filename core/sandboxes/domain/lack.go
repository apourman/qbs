package domain

// Lack is what a computer needs before it can run a sandbox, or "" when it has all.
type Lack string

const (
	// NoSystem is another system than Windows or Linux, or another processor.
	NoSystem Lack = "system"
	// NoHypervisor is Windows without its part that runs virtual machines.
	NoHypervisor Lack = "windows hypervisor platform"
	// NoVirtualization is a processor that does not offer it to Linux.
	NoVirtualization Lack = "virtualization"
	// NoIntelKVM and NoAMDKVM are a Linux that has not loaded its part for it.
	NoIntelKVM Lack = "kvm on intel"
	NoAMDKVM   Lack = "kvm on amd"
	// NoRight is a user who may not use that part.
	NoRight Lack = "right to kvm"
)

// WindowsPart is the part of Windows that runs virtual machines.
type WindowsPart interface {
	// Lacks returns NoHypervisor when it is off.
	Lacks() Lack
	// SwitchOn switches it on. Windows asks for an administrator, and it runs after a restart.
	SwitchOn() error
}

// Help says in plain words what is missing and what to do about it.
type Help struct {
	What string
	// Steps are what the user does, in order.
	Steps []string
	// Command does the first of them in a terminal, or is "".
	Command string
}

// Help returns the zero Help for "".
func (l Lack) Help() Help {
	switch l {
	case "":
		return Help{}
	case NoHypervisor:
		return Help{
			What: "Windows Hypervisor Platform is switched off. Sandboxes need this part of Windows.",
			Steps: []string{
				"Open the Start menu, type “Turn Windows features on or off” and open it. It asks for an administrator.",
				"Tick “Windows Hypervisor Platform” and press OK.",
				"Restart the computer, then come back here.",
				"Is it ticked already? Then virtualization is off in the computer's own settings (BIOS or UEFI). It is called Intel VT-x, AMD-V or SVM there.",
			},
		}
	case NoVirtualization:
		return Help{
			What: "Virtualization is switched off on this computer. Sandboxes need it.",
			Steps: []string{
				"Restart the computer and open its own settings (BIOS or UEFI), often with F2 or Del.",
				"Switch on virtualization. It is called Intel VT-x, AMD-V or SVM there.",
				"Is this Linux itself in a virtual machine, such as WSL? Then that one has to pass virtualization on. WSL does so on Windows 11.",
			},
		}
	case NoIntelKVM, NoAMDKVM:
		module := map[Lack]string{NoIntelKVM: "kvm_intel", NoAMDKVM: "kvm_amd"}[l]
		return Help{
			What:    "KVM is not running. Sandboxes need this part of Linux.",
			Command: "sudo modprobe " + module,
			Steps: []string{
				"Run this command in a terminal. It asks for your password.",
				"Does it fail? Then virtualization is off in the computer's own settings (BIOS or UEFI). It is called Intel VT-x, AMD-V or SVM there.",
			},
		}
	case NoRight:
		return Help{
			What:    "You may not use KVM yet. Sandboxes need this part of Linux.",
			Command: `sudo usermod -aG kvm "$USER"`,
			Steps: []string{
				"Run this command in a terminal. It asks for your password, and lets you use KVM.",
				"Sign out of the computer and in again, then come back here.",
			},
		}
	default:
		return Help{What: "Sandboxes run on Windows and Linux, on 64-bit Intel, AMD and ARM processors. This computer is another kind."}
	}
}
