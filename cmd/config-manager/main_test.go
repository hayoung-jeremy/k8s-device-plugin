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

func receiveConfig(t *testing.T, result <-chan string) string {
	t.Helper()
	select {
	case value := <-result:
		return value
	case <-time.After(time.Second):
		t.Fatal("Get did not return")
		return ""
	}
}

func assertConfigBlocked(t *testing.T, result <-chan string) {
	t.Helper()
	select {
	case value := <-result:
		t.Fatalf("Get returned unexpectedly with %q", value)
	case <-time.After(25 * time.Millisecond):
	}
}

func TestSyncableConfigGetWaitsForFirstWatchEvent(t *testing.T) {
	config := NewSyncableConfig(&Flags{})
	result := make(chan string, 1)

	go func() {
		result <- config.Get()
	}()

	assertConfigBlocked(t, result)

	config.Set("mps-3d-2way")

	if value := receiveConfig(t, result); value != "mps-3d-2way" {
		t.Fatalf("Get returned %q, want mps-3d-2way", value)
	}
}

func TestSyncableConfigEmptyFirstWatchEvent(t *testing.T) {
	t.Run("set before get", func(t *testing.T) {
		config := NewSyncableConfig(&Flags{})
		config.Set("")

		result := make(chan string, 1)
		go func() {
			result <- config.Get()
		}()

		if value := receiveConfig(t, result); value != "" {
			t.Fatalf("Get returned %q, want empty config", value)
		}
	})

	t.Run("get before set", func(t *testing.T) {
		config := NewSyncableConfig(&Flags{})
		result := make(chan string, 1)
		go func() {
			result <- config.Get()
		}()

		assertConfigBlocked(t, result)
		config.Set("")

		if value := receiveConfig(t, result); value != "" {
			t.Fatalf("Get returned %q, want empty config", value)
		}
	})
}

func TestSyncableConfigIgnoresSpuriousWakeup(t *testing.T) {
	config := NewSyncableConfig(&Flags{})
	result := make(chan string, 1)
	go func() {
		result <- config.Get()
	}()

	assertConfigBlocked(t, result)

	config.mutex.Lock()
	config.cond.Broadcast()
	config.mutex.Unlock()

	assertConfigBlocked(t, result)
	config.Set("mps-qa")

	if value := receiveConfig(t, result); value != "mps-qa" {
		t.Fatalf("Get returned %q, want mps-qa", value)
	}
}

func TestSyncableConfigCoalescesIdenticalValues(t *testing.T) {
	config := NewSyncableConfig(&Flags{})
	config.Set("mps-qa")
	if value := config.Get(); value != "mps-qa" {
		t.Fatalf("Get returned %q, want mps-qa", value)
	}

	result := make(chan string, 1)
	go func() {
		result <- config.Get()
	}()

	assertConfigBlocked(t, result)
	config.Set("mps-qa")
	assertConfigBlocked(t, result)

	config.Set("mps-3d-2way")
	if value := receiveConfig(t, result); value != "mps-3d-2way" {
		t.Fatalf("Get returned %q, want mps-3d-2way", value)
	}
}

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
