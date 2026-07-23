/*
 * Copyright (c) 2026, RebuilderAI. All rights reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 */

package main

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestProcessCommandMatches(t *testing.T) {
	tests := []struct {
		name    string
		cmdline []string
		target  string
		want    bool
	}{
		{
			name:    "exact path",
			cmdline: []string{"/usr/bin/mps-control-daemon"},
			target:  "/usr/bin/mps-control-daemon",
			want:    true,
		},
		{
			name:    "basename matches chart command",
			cmdline: []string{"mps-control-daemon"},
			target:  "/usr/bin/mps-control-daemon",
			want:    true,
		},
		{
			name:    "empty command line",
			cmdline: nil,
			target:  "/usr/bin/mps-control-daemon",
			want:    false,
		},
		{
			name:    "different process",
			cmdline: []string{"/usr/bin/nvidia-device-plugin"},
			target:  "/usr/bin/mps-control-daemon",
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := processCommandMatches(tt.cmdline, tt.target); got != tt.want {
				t.Fatalf("processCommandMatches(%q, %q) = %v, want %v", tt.cmdline, tt.target, got, tt.want)
			}
		})
	}
}

func TestShouldSkipProcCmdlineError(t *testing.T) {
	staleProc := &os.PathError{
		Op:   "open",
		Path: "/proc/1234/cmdline",
		Err:  syscall.ENOENT,
	}
	if !shouldSkipProcCmdlineError(staleProc) {
		t.Fatal("expected disappearing /proc entry to be skipped")
	}

	permissionDenied := &os.PathError{
		Op:   "open",
		Path: "/proc/1234/cmdline",
		Err:  syscall.EACCES,
	}
	if shouldSkipProcCmdlineError(permissionDenied) {
		t.Fatal("permission errors must remain fatal")
	}

	if shouldSkipProcCmdlineError(errors.New("unexpected procfs error")) {
		t.Fatal("unexpected procfs errors must remain fatal")
	}
}

func TestFindPidToSignalWithRetry(t *testing.T) {
	f := &Flags{ProcessToSignal: "/usr/bin/mps-control-daemon"}
	findCalls := 0
	sleepCalls := 0

	pid, err := findPidToSignalWithRetry(
		f,
		5,
		100*time.Millisecond,
		func(*Flags) (int, error) {
			findCalls++
			if findCalls < 3 {
				return -1, errNoProcessFound
			}
			return 4321, nil
		},
		func(duration time.Duration) {
			if duration != 100*time.Millisecond {
				t.Fatalf("unexpected retry interval: %s", duration)
			}
			sleepCalls++
		},
	)
	if err != nil {
		t.Fatalf("unexpected retry error: %v", err)
	}
	if pid != 4321 || findCalls != 3 || sleepCalls != 2 {
		t.Fatalf("pid=%d findCalls=%d sleepCalls=%d", pid, findCalls, sleepCalls)
	}
}

func TestFindPidToSignalWithRetryKeepsFatalErrorsFatal(t *testing.T) {
	fatal := errors.New("permission denied")
	sleepCalls := 0

	_, err := findPidToSignalWithRetry(
		&Flags{},
		5,
		time.Second,
		func(*Flags) (int, error) {
			return -1, fatal
		},
		func(time.Duration) {
			sleepCalls++
		},
	)
	if !errors.Is(err, fatal) {
		t.Fatalf("got %v, want fatal error", err)
	}
	if sleepCalls != 0 {
		t.Fatalf("fatal errors must not retry; sleeps=%d", sleepCalls)
	}
}

func TestFindPidToSignalWithRetryExhaustsTransientMisses(t *testing.T) {
	findCalls := 0
	sleepCalls := 0

	_, err := findPidToSignalWithRetry(
		&Flags{},
		3,
		time.Millisecond,
		func(*Flags) (int, error) {
			findCalls++
			return -1, errNoProcessFound
		},
		func(time.Duration) {
			sleepCalls++
		},
	)
	if !errors.Is(err, errNoProcessFound) {
		t.Fatalf("got %v, want no-process error", err)
	}
	if findCalls != 3 || sleepCalls != 2 {
		t.Fatalf("findCalls=%d sleepCalls=%d", findCalls, sleepCalls)
	}
}
