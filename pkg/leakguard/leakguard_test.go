package leakguard

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

type mockT struct {
	cleanups []func()
	errors   []string
}

func (m *mockT) Helper() {}

func (m *mockT) Cleanup(fn func()) {
	m.cleanups = append(m.cleanups, fn)
}

func (m *mockT) Errorf(format string, args ...any) {
	m.errors = append(m.errors, fmt.Sprintf(format, args...))
}

func (m *mockT) runCleanups() {
	for i := len(m.cleanups) - 1; i >= 0; i-- {
		m.cleanups[i]()
	}
}

func TestVerifyNoGoroutineLeak_Clean(t *testing.T) {
	VerifyNoGoroutineLeak(t)

	done := make(chan struct{})
	go func() {
		close(done)
	}()
	<-done
}

func TestVerifyNoGoroutineLeak_DetectsLeak(t *testing.T) {
	mt := &mockT{}
	VerifyNoGoroutineLeak(mt, WithWait(30*time.Millisecond))

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		<-stop
	}()

	mt.runCleanups()
	if len(mt.errors) == 0 {
		t.Fatalf("expected VerifyNoGoroutineLeak to report leaked goroutine")
	}
	if !strings.Contains(mt.errors[0], "leaked goroutine(s)") {
		t.Fatalf("unexpected error message: %s", mt.errors[0])
	}
}

func TestVerifyNoGoroutineLeak_IgnoreAnyFunction(t *testing.T) {
	mt := &mockT{}
	VerifyNoGoroutineLeak(mt, WithWait(20*time.Millisecond), WithIgnoreAnyFunction("TestVerifyNoGoroutineLeak_IgnoreAnyFunction"))

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		<-stop
	}()

	mt.runCleanups()
	if len(mt.errors) != 0 {
		t.Fatalf("expected ignored goroutine not to fail, got: %v", mt.errors)
	}
}

func TestVerifyHeapBound_PassAndFail(t *testing.T) {
	VerifyHeapBound(t, 4<<20, func() {
		buf := make([]byte, 64<<10)
		_ = buf[0]
	})

	mt := &mockT{}
	var retained [][]byte
	VerifyHeapBound(mt, 64<<10, func() {
		buf := make([]byte, 2<<20)
		buf[0] = 1
		retained = append(retained, buf)
	})
	runtime.KeepAlive(retained)
	if len(mt.errors) == 0 {
		t.Fatalf("expected VerifyHeapBound to fail when retaining 2 MiB with 64 KiB limit")
	}
}
