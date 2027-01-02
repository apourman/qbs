//go:build !windows

package data

import (
	"errors"

	"github.com/apourman/qbs/core/sandboxes/domain"
)

// HypervisorPart is Windows Hypervisor Platform, which only Windows has.
type HypervisorPart struct{}

// Lacks implements domain.WindowsPart.
func (HypervisorPart) Lacks() domain.Lack { return "" }

// SwitchOn implements domain.WindowsPart.
func (HypervisorPart) SwitchOn() error { return errors.New("only Windows has this part") }
