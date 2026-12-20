package main

import (
	"os/user"
	"path/filepath"
	"testing"
	"time"
)

func TestNewTargetConfigName(t *testing.T) {
	// Setup
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	// Action
	target, err := newTarget(current.Username)
	if err != nil {
		t.Fatal(err)
	}
	// Assert
	if target.config != "kxkbrc" {
		t.Fatalf("config = %q, want %q", target.config, "kxkbrc")
	}
	wantEnv := "XDG_CONFIG_HOME=" + filepath.Join(target.home, ".config")
	found := false
	for _, entry := range target.env {
		if entry == wantEnv {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("env missing %q: %v", wantEnv, target.env)
	}
}

func TestToggleOptions(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "escape to capslock",
			in:   "caps:escape",
			want: "caps:capslock",
		},
		{
			name: "capslock to escape",
			in:   "caps:capslock",
			want: "caps:escape",
		},
		{
			name: "none to escape",
			in:   "caps:none",
			want: "caps:escape",
		},
		{
			name: "keeps other options",
			in:   "caps:escape,shift:both_capslock",
			want: "caps:capslock,shift:both_capslock",
		},
		{
			name: "adds caps escape when absent",
			in:   "shift:both_capslock",
			want: "shift:both_capslock,caps:escape",
		},
		{
			name: "empty value",
			in:   "",
			want: "caps:escape",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := toggleOptions(tc.in)
			if got != tc.want {
				t.Fatalf("toggleOptions(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestChord(t *testing.T) {
	start := time.Unix(1000, 0)
	cases := []struct {
		name      string
		secondGap time.Duration
		interrupt bool
		want      bool
	}{
		{
			name:      "both shifts within window",
			secondGap: 50 * time.Millisecond,
			want:      true,
		},
		{
			name:      "both shifts too far apart",
			secondGap: 200 * time.Millisecond,
			want:      false,
		},
		{
			name:      "other key between shifts",
			secondGap: 50 * time.Millisecond,
			interrupt: true,
			want:      false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var c chord
			c.press(leftShiftBit, start)
			if tc.interrupt {
				c.interrupt()
			}
			c.press(rightShiftBit, start.Add(tc.secondGap))
			if c.release(rightShiftBit) {
				t.Fatal("chord fired before both shifts were released")
			}
			got := c.release(leftShiftBit)
			if got != tc.want {
				t.Fatalf("chord fired = %v, want %v", got, tc.want)
			}
		})
	}
}
