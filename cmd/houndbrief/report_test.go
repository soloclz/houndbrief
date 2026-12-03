package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

// fixture is a collection that Load accepts.
const fixture = "../../testdata/already_at_goal_has_zero_hop_path/input"

// runCLI runs run with args and returns its exit code, stdout and stderr.
func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// loadCollection returns the collection at path as Open and Load give it.
func loadCollection(path string) (collection.Collection, error) {
	src, err := collection.Open(path)
	if err != nil {
		return collection.Collection{}, err
	}
	defer src.Close()
	return collection.Load(src)
}

// wantReport returns the output of houndbrief for the collection at path: the
// JSON of report.Build, indented by two spaces, with a newline at the end. The
// members of each JSON object are in the same order on each run.
func wantReport(t *testing.T, path string) string {
	t.Helper()
	c, err := loadCollection(path)
	if err != nil {
		t.Fatalf("Load(%s): %v", path, err)
	}
	raw, err := json.Marshal(report.Build(c), jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\n"
}

// checkReport checks that out is want. It checks the newline, the indent and
// the JSON values before the bytes, so that a failure tells which one is wrong.
func checkReport(t *testing.T, out, want string) {
	t.Helper()
	ok := true
	if !strings.HasSuffix(out, "}\n") {
		t.Errorf("report does not end with a newline: %q", out[max(0, len(out)-20):])
		ok = false
	}
	lines := strings.SplitN(out, "\n", 3)
	if len(lines) < 2 || !strings.HasPrefix(lines[1], `  "`) || strings.HasPrefix(lines[1], `   `) {
		t.Errorf("report is not indented by two spaces: %.300q", lines)
		ok = false
	}
	var got, wantValues any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("report is not JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &wantValues); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wantValues) {
		t.Errorf("report is not the JSON of report.Build:\n got: %.300s\nwant: %.300s", format(got), format(wantValues))
		ok = false
	}
	if ok && out != want {
		i := 0
		for i < min(len(out), len(want)) && out[i] == want[i] {
			i++
		}
		t.Errorf("report has the JSON values of report.Build, but its bytes are not the same from byte %d; "+
			"the members of a JSON object must be in the same order on each run:\n got: %q\nwant: %q",
			i, out[i:min(len(out), i+60)], want[i:min(len(want), i+60)])
	}
}

// format returns v as JSON text.
func format(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestRunReport(t *testing.T) {
	fixture, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	want := wantReport(t, fixture)
	dir := t.TempDir()
	// A report written to a file named "-" goes to dir.
	t.Chdir(dir)
	replaced := filepath.Join(dir, "replaced.json")
	if err := os.WriteFile(replaced, bytes.Repeat([]byte("old "), 10000), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		args   []string
		output string // the file that gets the report, or "" for stdout
	}{
		{"stdout", []string{"--format", "json", fixture}, ""},
		{"dash output is stdout", []string{"--format=json", "-o", "-", fixture}, ""},
		{"output file", []string{fixture, "--format", "json", "-o", filepath.Join(dir, "new.json")}, filepath.Join(dir, "new.json")},
		{"output file is replaced", []string{"--output", replaced, "--format", "json", fixture}, replaced},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(tt.args...)
			if code != 0 {
				t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want nothing", stderr)
			}
			out := stdout
			if tt.output != "" {
				if stdout != "" {
					t.Errorf("stdout = %.100q, want nothing", stdout)
				}
				b, err := os.ReadFile(tt.output)
				if err != nil {
					t.Fatal(err)
				}
				out = string(b)
			}
			checkReport(t, out, want)
		})
	}
	if _, err := os.Stat(filepath.Join(dir, "-")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run wrote the report to a file named \"-\": Stat error = %v", err)
	}
}

// TestRunText checks that run writes the report as text for --format text,
// which is the default format, to stdout or to the output file.
func TestRunText(t *testing.T) {
	const fixture = "../../testdata/already_at_goal_has_zero_hop_path/input"
	dir := t.TempDir()
	tests := []struct {
		name   string
		args   []string
		output string // the file that holds the report, or "" for stdout
	}{
		{"text is the default", []string{fixture}, ""},
		{"text", []string{"--format", "text", fixture}, ""},
		{"output file", []string{"-o", filepath.Join(dir, "out.txt"), fixture}, filepath.Join(dir, "out.txt")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(tt.args...)
			if code != 0 || stderr != "" {
				t.Fatalf("exit code = %d, stderr = %q, want 0 and nothing", code, stderr)
			}
			got := stdout
			if tt.output != "" {
				if stdout != "" {
					t.Errorf("stdout = %q, want nothing", stdout)
				}
				raw, err := os.ReadFile(tt.output)
				if err != nil {
					t.Fatal(err)
				}
				got = string(raw)
			}
			if want := "5 users, 2 groups, 1 computer\n"; !strings.HasPrefix(got, want) {
				t.Errorf("the report does not start with %q:\n%s", want, got)
			}
			for _, want := range []string{
				"\nDCSync (2)\n  alice on TEST.LOCAL: GetChanges, GetChangesAll\n",
				"\nPaths to privileged objects (2)\n  carol -[GenericAll]-> SRVADMINS@TEST.LOCAL\n  dave -[GenericWrite]-> carol -[GenericAll]-> SRVADMINS@TEST.LOCAL\n",
				"\nMembers of privileged objects (1)\n  bob -[MemberOf]-> DOMAIN ADMINS@TEST.LOCAL\n",
				"\nKerberoastable (1)\n  alice: MSSQLSvc/db\n",
				"\nAS-REP roastable (1)\n  bob\n",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("the report does not have %q:\n%s", want, got)
				}
			}
			// The last line has one newline, and no empty line follows it.
			if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
				t.Errorf("the report does not end with exactly one newline: %q", got)
			}
		})
	}
}

// TestRunTextErrors checks that run reports an error of the collection for
// the text format as it does for the json format.
func TestRunTextErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	code, stdout, stderr := runCLI(missing)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, "houndbrief: ") || !strings.Contains(stderr, missing) || strings.Count(stderr, "\n") != 1 {
		t.Errorf("stderr = %q, want one line that starts with \"houndbrief: \" and has %s", stderr, missing)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing", stdout)
	}
}

// TestRunUnknownFormat checks that run rejects a format that houndbrief
// does not have, before it opens the collection.
func TestRunUnknownFormat(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	code, stdout, stderr := runCLI("--format", "md", "-o", filepath.Join(dir, "out.md"), missing)
	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	if want := `unknown format "md"`; !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
	if strings.Contains(stderr, missing) {
		t.Errorf("stderr = %q, want no error of the collection", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run created the output file: Stat error = %v", err)
	}
}

// TestRunErrors checks that run reports an error of Open, Load or the output
// file on stderr, after "houndbrief: ", with exit code 1.
func TestRunErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	malformed := "../../testdata/missing_empty_and_malformed_collections_are_rejected/input"
	_, loadErr := loadCollection(malformed)
	if loadErr == nil {
		t.Fatalf("Load(%s) accepts the collection", malformed)
	}
	noDir := filepath.Join(dir, "no-dir", "out.json")
	notCreated := filepath.Join(dir, "not-created.json")
	tests := []struct {
		name       string
		args       []string
		wantStderr string // substring of stderr after "houndbrief: "
	}{
		{"collection does not exist", []string{"--format", "json", missing}, missing},
		{"Load rejects the collection", []string{"--format", "json", "-o", notCreated, malformed}, loadErr.Error()},
		{"output directory does not exist", []string{"--format", "json", "-o", noDir, fixture}, noDir},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(tt.args...)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if !strings.HasPrefix(stderr, "houndbrief: ") || !strings.HasSuffix(stderr, "\n") || strings.Count(stderr, "\n") != 1 {
				t.Errorf("stderr = %q, want one line that starts with %q and ends with a newline", stderr, "houndbrief: ")
			}
			if !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.wantStderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %.100q, want nothing", stdout)
			}
		})
	}
	// The report is written only after Load accepts the collection.
	if _, err := os.Stat(notCreated); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run created the output file of a rejected collection: Stat error = %v", err)
	}
}

// legacyCases is the number of golden report.json cases that Load rejects,
// because houndbrief does not support their RustHound-CE version.
const legacyCases = 28

// typeRefusedCases is the number of golden report.json cases that Load
// rejects for a member of the wrong JSON type, which bhq does not check. The
// collection tests name the cases.
const typeRefusedCases = 1

// TestRunMatchesOracle runs houndbrief on each golden case. A report.json
// case gives the report of report.Build, except the legacy cases, which Load
// rejects as duplicates, and the typeRefusedCases. An error.txt case gives the error of Load. The
// collection tests compare the reports and the errors with the golden files.
func TestRunMatchesOracle(t *testing.T) {
	reports, err := filepath.Glob("../../testdata/*/want/report.json")
	if err != nil {
		t.Fatal(err)
	}
	refusals, err := filepath.Glob("../../testdata/*/want/error.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) == 0 || len(refusals) == 0 {
		t.Fatal("no golden case under ../../testdata")
	}
	legacy, typeRefused := 0, 0
	for _, golden := range append(reports, refusals...) {
		input := filepath.Join(filepath.Dir(filepath.Dir(golden)), "input")
		_, loadErr := loadCollection(input)
		var dup *collection.DuplicateError
		var semantic *json.SemanticError
		if filepath.Base(golden) == "report.json" && errors.As(loadErr, &dup) {
			legacy++
		}
		if filepath.Base(golden) == "report.json" && errors.As(loadErr, &semantic) {
			typeRefused++
		}
		t.Run(filepath.Base(filepath.Dir(filepath.Dir(golden))), func(t *testing.T) {
			code, stdout, stderr := runCLI("--format", "json", input)
			if loadErr == nil {
				if filepath.Base(golden) == "error.txt" {
					t.Fatalf("Load accepts an error.txt case")
				}
				if code != 0 || stderr != "" {
					t.Fatalf("exit code = %d, stderr = %q, want 0 and nothing", code, stderr)
				}
				checkReport(t, stdout, wantReport(t, input))
				return
			}
			if filepath.Base(golden) == "report.json" && !errors.As(loadErr, &dup) && !errors.As(loadErr, &semantic) {
				t.Fatalf("Load rejects a report.json case: %v", loadErr)
			}
			want := "houndbrief: " + loadErr.Error() + "\n"
			if code != 1 || stderr != want || stdout != "" {
				t.Errorf("exit code = %d, stderr = %q, stdout = %.100q; want 1, %q and nothing", code, stderr, stdout, want)
			}
		})
	}
	if legacy != legacyCases {
		t.Errorf("Load rejects %d report.json cases as duplicates, want %d", legacy, legacyCases)
	}
	if typeRefused != typeRefusedCases {
		t.Errorf("Load rejects %d report.json cases for a member of the wrong JSON type, want %d", typeRefused, typeRefusedCases)
	}
}
