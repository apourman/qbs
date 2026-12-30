//go:build !linux && !windows

package data

import "github.com/apourman/qbs/core/sandboxes/domain"

func lacks() domain.Lack { return domain.NoSystem }
