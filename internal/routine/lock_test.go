package routine

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestAcquireRoutineLock_SerializesConcurrentCallers(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "routine.lock")

	unlock1, err := AcquireRoutineLock(context.Background(), lockPath)
	if err != nil {
		t.Fatalf("first AcquireRoutineLock failed: %v", err)
	}

	var acquired atomic.Bool
	done := make(chan error, 1)
	go func() {
		unlock2, err := AcquireRoutineLock(context.Background(), lockPath)
		if err != nil {
			done <- err
			return
		}
		acquired.Store(true)
		unlock2()
		done <- nil
	}()

	time.Sleep(120 * time.Millisecond)
	if acquired.Load() {
		t.Fatalf("second caller acquired lock while first still held it")
	}

	unlock1()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second AcquireRoutineLock failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for second caller to acquire lock")
	}

	if !acquired.Load() {
		t.Fatalf("expected second caller to acquire lock after release")
	}
}

func TestAcquireRoutineLock_RespectsContextCancel(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "routine.lock")

	unlock1, err := AcquireRoutineLock(context.Background(), lockPath)
	if err != nil {
		t.Fatalf("first AcquireRoutineLock failed: %v", err)
	}
	defer unlock1()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()

	if _, err := AcquireRoutineLock(ctx, lockPath); err == nil {
		t.Fatalf("expected error when context expires while waiting for lock")
	}
}
