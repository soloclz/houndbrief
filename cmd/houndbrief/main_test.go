package main

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    config
		wantErr string // substring the error must contain; "" means no error
	}{
		{"path only", []string{"lab"}, config{path: "lab", format: "text"}, ""},
		{"format json", []string{"--format", "json", "lab"}, config{path: "lab", format: "json"}, ""},
		{"format with equals sign", []string{"--format=json", "lab"}, config{path: "lab", format: "json"}, ""},
		{"short output flag", []string{"-o", "out.json", "--format", "json", "lab.zip"}, config{path: "lab.zip", format: "json", output: "out.json"}, ""},
		{"long output flag", []string{"--output", "out.txt", "lab"}, config{path: "lab", format: "text", output: "out.txt"}, ""},
		{"no path", nil, config{}, "collection path"},
		{"two paths", []string{"a", "b"}, config{}, "collection path"},
		{"path before flags", []string{"lab", "--format", "json"}, config{path: "lab", format: "json"}, ""},
		{"path between flags", []string{"-o", "out.json", "lab", "--format=json"}, config{path: "lab", format: "json", output: "out.json"}, ""},
		{"two paths around a flag", []string{"a", "--format", "json", "b"}, config{}, "collection path"},
		{"unknown flag after path", []string{"lab", "--bogus"}, config{}, "bogus"},
		{"unknown format", []string{"--format", "html", "lab"}, config{}, "html"},
		// houndbrief does not have the md format yet.
		{"format md", []string{"--format", "md", "lab"}, config{}, "md"},
		{"unknown flag", []string{"--bogus", "lab"}, config{}, "bogus"},

		// M0.1 edge cases. "--" ends option parsing for the rest of the arguments.
		{"double dash then path and option", []string{"--", "lab", "--format=json"}, config{}, "collection path"},
		{"double dash after path", []string{"lab", "--", "--format=json"}, config{}, "collection path"},
		{"second double dash is a path", []string{"lab", "--", "--"}, config{}, "collection path"},
		{"double dash allows a dash path", []string{"--format", "json", "--", "-lab"}, config{path: "-lab", format: "json"}, ""},
		// -o/--output needs a value; an option-like word is not a value, a lone "-" is.
		// The error must say a file path is expected, not only echo the token.
		{"short output before an option", []string{"lab", "-o", "--format=json"}, config{}, "file path"},
		{"long output before an option", []string{"lab", "--output", "--format=text"}, config{}, "file path"},
		{"output at the end", []string{"lab", "-o"}, config{}, "-o"},
		{"output is a lone dash", []string{"-o", "-", "lab"}, config{path: "lab", format: "text", output: "-"}, ""},
		// Any value starting with "-" (other than "-") is rejected, even with "="
		// or when it looks like a negative number. Write such a file name as ./-name.
		{"dash value with equals sign", []string{"lab", "--output=-out"}, config{}, "file path"},
		{"dash value like a negative number", []string{"lab", "-o", "-1"}, config{}, "file path"},
		{"dash file name through ./", []string{"-o", "./-out", "lab"}, config{path: "lab", format: "text", output: "./-out"}, ""},
		// Every --format occurrence is checked; the last valid one wins.
		{"invalid format then valid format", []string{"--format", "html", "lab", "--format", "json"}, config{}, "html"},
		{"repeated valid format", []string{"--format", "text", "lab", "--format", "json"}, config{path: "lab", format: "json"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.args)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("parseArgs(%q) = %+v, want error containing %q", tt.args, got, tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseArgs(%q) error = %q, want it to contain %q", tt.args, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs(%q) unexpected error: %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("parseArgs(%q) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestRunUsageErrors(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{"no arguments", nil, "usage: houndbrief"},
		{"unknown format", []string{"--format", "html", "lab"}, "html"},
		{"format md", []string{"--format", "md", "lab"}, `unknown format "md"`},
		{"unknown flag", []string{"--bogus", "lab"}, "bogus"},
		{"usage after an error", []string{"--bogus", "lab"}, "usage: houndbrief [--format text|json]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			if code != 2 {
				t.Errorf("run(%q) exit code = %d, want 2", tt.args, code)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("run(%q) stderr = %q, want it to contain %q", tt.args, stderr.String(), tt.wantStderr)
			}
			if stdout.Len() != 0 {
				t.Errorf("run(%q) wrote to stdout: %q", tt.args, stdout.String())
			}
		})
	}
}

func TestRunHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-h"}, &stdout, &stderr)
	if code != 0 {
		t.Errorf("run(-h) exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "usage: houndbrief") {
		t.Errorf("run(-h) stdout = %q, want it to contain the usage line", stdout.String())
	}
	// The usage has only the formats that houndbrief can write, and it
	// has --version.
	if strings.Contains(stdout.String(), "md") {
		t.Errorf("run(-h) stdout = %q, want no md format", stdout.String())
	}
	if !strings.Contains(stdout.String(), "--version") {
		t.Errorf("run(-h) stdout = %q, want it to contain --version", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("run(-h) wrote to stderr: %q", stderr.String())
	}
}

// TestRunVersion checks that run writes the name and the version of the
// program for --version, with or without other arguments, and does not open
// a collection.
func TestRunVersion(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	tests := []struct {
		name string
		args []string
	}{
		{"version only", []string{"--version"}},
		{"version before a path", []string{"--version", missing}},
		{"version after a path", []string{missing, "--version"}},
		{"version with a format", []string{"--format", "json", "--version"}},
	}
	// The version is the module version of the build. For a test build,
	// Go gives "(devel)".
	line := regexp.MustCompile(`^houndbrief \S+\n$`)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			if code != 0 {
				t.Errorf("run(%q) exit code = %d, want 0", tt.args, code)
			}
			if !line.MatchString(stdout.String()) {
				t.Errorf("run(%q) stdout = %q, want one line: houndbrief and the version", tt.args, stdout.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("run(%q) wrote to stderr: %q", tt.args, stderr.String())
			}
		})
	}
}
