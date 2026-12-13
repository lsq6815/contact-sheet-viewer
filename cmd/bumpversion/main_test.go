package main

import (
	"testing"

	"contact-sheet-viewer/internal/version"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    options
		wantErr bool
	}{
		{name: "part only", args: []string{"patch"}, want: options{part: "patch"}},
		{name: "auto", args: []string{"auto"}, want: options{part: "auto"}},
		{name: "flag after part", args: []string{"patch", "--dry-run"}, want: options{part: "patch", dryRun: true}},
		{name: "flag before part", args: []string{"--no-git", "minor"}, want: options{part: "minor", noGit: true}},
		{name: "check", args: []string{"--check"}, want: options{check: true}},
		{name: "help", args: []string{"--help"}, want: options{help: true}},
		{name: "help wins over part", args: []string{"patch", "-h"}, want: options{help: true}},
		{name: "check rejects part", args: []string{"--check", "patch"}, wantErr: true},
		{name: "too many parts", args: []string{"patch", "minor"}, wantErr: true},
		{name: "missing part", args: nil, wantErr: true},
		{name: "unknown flag", args: []string{"--bogus"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseArgs(%v) error = nil, want error", tt.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs(%v) error = %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("parseArgs(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestResolveNext(t *testing.T) {
	current := version.Version{Major: 0, Minor: 1, Patch: 0}

	tests := []struct {
		arg     string
		want    version.Version
		wantErr bool
	}{
		{arg: "patch", want: version.Version{Major: 0, Minor: 1, Patch: 1}},
		{arg: "minor", want: version.Version{Major: 0, Minor: 2, Patch: 0}},
		{arg: "major", want: version.Version{Major: 1, Minor: 0, Patch: 0}},
		{arg: "1.2.3", want: version.Version{Major: 1, Minor: 2, Patch: 3}},
		{arg: "v2.0.0", want: version.Version{Major: 2, Minor: 0, Patch: 0}},
		{arg: "0.1.0", wantErr: true},
		{arg: "0.0.9", wantErr: true},
		{arg: "not-a-version", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			got, detail, err := resolveNext("", current, tt.arg)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("resolveNext(%q) error = nil, want error", tt.arg)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveNext(%q) error = %v", tt.arg, err)
			}
			if got != tt.want {
				t.Errorf("resolveNext(%q) = %v, want %v", tt.arg, got, tt.want)
			}
			if detail != "" {
				t.Errorf("resolveNext(%q) detail = %q, want empty", tt.arg, detail)
			}
		})
	}
}
