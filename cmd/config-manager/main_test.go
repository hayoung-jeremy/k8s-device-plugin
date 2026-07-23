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
