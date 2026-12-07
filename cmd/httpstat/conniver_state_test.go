package main

import (
	"testing"
	"time"

	"github.com/runZeroInc/conniver"
)

// TestConniverPerHopReset checks that a hop never reads stats left from a
// prior hop: reset clears the recorded conn and the wait only observes the
// callback fired after the reset.
func TestConniverPerHopReset(t *testing.T) {
	// hop A records a conn.
	readyA := resetConniver()
	a := &conniver.Conn{}
	setConniver(a, readyA)
	if getConniver() != a {
		t.Fatalf("hop A: want recorded conn, got %v", getConniver())
	}

	// hop B starts: reset must drop hop A's stats.
	readyB := resetConniver()
	if getConniver() != nil {
		t.Fatalf("hop B start: want nil, got stale %v", getConniver())
	}

	// with no callback yet, wait returns via timeout and conn stays nil.
	start := time.Now()
	waitConniver(readyB, 50*time.Millisecond)
	if getConniver() != nil {
		t.Fatalf("hop B before callback: want nil, got %v", getConniver())
	}
	if time.Since(start) < 40*time.Millisecond {
		t.Fatalf("wait returned too early, ready channel not honored")
	}

	// hop B's callback fires: wait now unblocks promptly with hop B's conn.
	b := &conniver.Conn{}
	go func() {
		time.Sleep(10 * time.Millisecond)
		setConniver(b, readyB)
	}()
	start = time.Now()
	waitConniver(readyB, 2*time.Second)
	if time.Since(start) > time.Second {
		t.Fatalf("wait did not unblock on callback")
	}
	if getConniver() != b {
		t.Fatalf("hop B: want %v, got %v", b, getConniver())
	}
}

// TestConniverLateCallback checks that a prior hop's Closed callback neither
// records its conn nor releases the current hop's wait.
func TestConniverLateCallback(t *testing.T) {
	readyA := resetConniver()
	readyB := resetConniver()

	setConniver(&conniver.Conn{}, readyA)
	if getConniver() != nil {
		t.Fatalf("hop B after hop A callback: want nil, got %v", getConniver())
	}
	select {
	case <-readyB:
		t.Fatal("hop A callback closed hop B's ready channel")
	default:
	}

	b := &conniver.Conn{}
	setConniver(b, readyB)
	select {
	case <-readyB:
	default:
		t.Fatal("hop B callback did not close its ready channel")
	}
	if getConniver() != b {
		t.Fatalf("hop B: want %v, got %v", b, getConniver())
	}

	// a repeat callback for the same hop is ignored.
	setConniver(&conniver.Conn{}, readyB)
	if getConniver() != b {
		t.Fatalf("hop B after repeat callback: want %v, got %v", b, getConniver())
	}
}
