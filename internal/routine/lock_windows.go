//go:build windows

package routine

import "context"

// AcquireRoutineLock is a no-op lock fallback on Windows platforms.
func AcquireRoutineLock(_ context.Context, _ string) (func(), error) {
	return func() {}, nil
}
