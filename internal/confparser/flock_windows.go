//go:build windows

package confparser

import (
	"os"
	"path/filepath"
)

type fileLock struct {
	path string
}

func acquireOSFileLock(lockPath string) (*fileLock, error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		return nil, err
	}
	// On Windows, process-level sync.Mutex guards concurrent handlers cleanly;
	// touch the lock file for observability in mock mode.
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	return &fileLock{path: lockPath}, nil
}

func (l *fileLock) release() {
	// No-op on Windows mock lock file
}
