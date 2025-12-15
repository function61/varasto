package fssnapshot

import (
	"path/filepath"

	"github.com/function61/gokit/crypto/cryptoutil"
)

func randomSnapID() string {
	return "snap-" + cryptoutil.RandHex(4)
}

// see tests for what this does
func originPathInSnapshot(originPath string, mountPoint string, snapshotPath string) string {
	return filepath.Join(snapshotPath, originPath[len(mountPoint):])
}
