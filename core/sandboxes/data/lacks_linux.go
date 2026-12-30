package data

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"github.com/apourman/qbs/core/sandboxes/domain"
)

// lacks opens what Linux runs virtual machines with, as msb does.
func lacks() domain.Lack {
	file, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err == nil {
		_ = file.Close()
		return ""
	}
	if errors.Is(err, fs.ErrPermission) {
		return domain.NoRight
	}
	return withoutKVM(processor())
}

func processor() string {
	said, _ := os.ReadFile("/proc/cpuinfo")
	return string(said)
}

// withoutKVM tells from what Linux says about the processor why there is no KVM.
func withoutKVM(processor string) domain.Lack {
	for line := range strings.Lines(processor) {
		name, flags, _ := strings.Cut(line, ":")
		if strings.TrimSpace(name) != "flags" {
			continue
		}
		for flag := range strings.FieldsSeq(flags) {
			switch flag {
			case "vmx":
				return domain.NoIntelKVM
			case "svm":
				return domain.NoAMDKVM
			}
		}
	}
	return domain.NoVirtualization
}

// taken returns the disk space that the file at path takes.
func taken(path string) (int64, error) {
	var stat syscall.Stat_t
	if err := syscall.Lstat(path, &stat); err != nil {
		return 0, err
	}
	return stat.Blocks * 512, nil
}
