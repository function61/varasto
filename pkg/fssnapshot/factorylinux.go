//go:build linux

package fssnapshot

import (
	"log/slog"
)

func PlatformSpecificSnapshotter(logger *slog.Logger) Snapshotter {
	return LvmSnapshotter("1GB", logger)
}
