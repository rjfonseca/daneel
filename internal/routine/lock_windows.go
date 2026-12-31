//go:build windows

package routine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// AcquireRoutineLock acquires an exclusive advisory LockFileEx lock on lockPath,
// polling every 50ms until acquired or ctx is canceled.
func AcquireRoutineLock(ctx context.Context, lockPath string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := os.MkdirAll(filepath.Dir(lockPath), 0750); err != nil {
		return nil, fmt.Errorf("create routine lock dir: %w", err)
	}

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("open routine lock %s: %w", lockPath, err)
	}

	handle := windows.Handle(f.Fd())
	var overlapped windows.Overlapped
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)

	for {
		err = windows.LockFileEx(handle, flags, 0, 1, 0, &overlapped)
		if err == nil {
			return func() {
				var unlockOverlapped windows.Overlapped
				_ = windows.UnlockFileEx(handle, 0, 1, 0, &unlockOverlapped)
				_ = f.Close()
			}, nil
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			_ = f.Close()
			return nil, fmt.Errorf("LockFileEx %s: %w", lockPath, err)
		}

		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, fmt.Errorf("waiting for routine lock %s: %w", lockPath, ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}
