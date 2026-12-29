//go:build !unix

package data

import "io/fs"

type fileID struct{}

func usage(info fs.FileInfo, _ map[fileID]bool) int64 { return info.Size() }
