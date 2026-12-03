package report_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

// lines returns the lines joined, each with a newline at its end.
func lines(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

func TestWriteText(t *testing.T) {
	collector := func(version string) collection.Meta {
		return collection.Meta{CollectorVersion: new(version)}
	}
	tests := []struct {
		name string
		r    report.Report
		want string
	}{
		// The first line is the summary of the collection. A report
		// without rows has only that line.
		{"summary", report.Report{
			Collection: report.Collection{Users: 5, Groups: 2, Computers: 3},
		}, lines(
			"5 users, 2 groups, 3 computers",
		)},
		{"zero objects", report.Report{}, lines(
			"0 users, 0 groups, 0 computers",
		)},
		// A count of one has the singular noun.
		{"one object of each type", report.Report{
			Collection: report.Collection{Users: 1, Groups: 1, Computers: 1},
		}, lines(
			"1 user, 1 group, 1 computer",
		)},
		// The summary has each collector version of the metadata one time.
		{"collector version", report.Report{
			Collection: report.Collection{Users: 5, Groups: 2, Computers: 1, Metadata: map[string]collection.Meta{
				"x_users.json":  collector("RustHound-CE v2.5.20"),
				"x_groups.json": collector("RustHound-CE v2.5.20"),
			}},
		}, lines(
			"5 users, 2 groups, 1 computer (RustHound-CE v2.5.20)",
		)},
		// Different collector versions are in the order of the strings. A
		// file without a collector version in its metadata gives nothing.
		{"collector versions", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{
				"a_users.json":     collector("SharpHound 2.6.0"),
				"b_groups.json":    collector("RustHound-CE v2.5.20"),
				"c_computers.json": {},
				"d_domains.json":   collector("SharpHound 2.6.0"),
			}},
		}, lines(
			"0 users, 0 groups, 0 computers (RustHound-CE v2.5.20, SharpHound 2.6.0)",
		)},
		{"metadata without a collector version", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{"x_users.json": {}}},
		}, lines(
			"0 users, 0 groups, 0 computers",
		)},
		// An empty collector version is not a collector version.
		{"empty collector version", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{
				"x_users.json":  collector(""),
				"x_groups.json": collector("RustHound-CE v2.5.20"),
			}},
		}, lines(
			"0 users, 0 groups, 0 computers (RustHound-CE v2.5.20)",
		)},
		{"only empty collector versions", report.Report{
			Collection: report.Collection{Metadata: map[string]collection.Meta{"x_users.json": collector("")}},
		}, lines(
			"0 users, 0 groups, 0 computers",
		)},
		// A section has a title with the number of its rows, and then
		// each row after two spaces. An empty line comes before a section.
		{"warnings", report.Report{
			Warnings: []string{"no users were collected", "no domains were collected"},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"Warnings (2)",
			"  no users were collected",
			"  no domains were collected",
		)},
		// A deleted account has "(deleted)" after its name.
		{"asreproastable", report.Report{
			ASREPRoastable: []report.ASREPRoastableUser{
				{Name: "BOB@TEST.LOCAL"},
				{Name: "CAROL@TEST.LOCAL", Deleted: true},
			},
		}, lines(
			"0 users, 0 groups, 0 computers",
			"",
			"AS-REP roastable (2)",
			"  BOB@TEST.LOCAL",
			"  CAROL@TEST.LOCAL (deleted)",
		)},
		// Warnings come before the other sections. The empty slices are
		// what Build gives for a section without rows.
		{"sections", report.Report{
			Collection:     report.Collection{Users: 2, Unhandled: []string{}},
			Warnings:       []string{"no groups were collected"},
			ASREPRoastable: []report.ASREPRoastableUser{{Name: "BOB@TEST.LOCAL"}},
			Kerberoastable: []report.KerberoastableUser{},
		}, lines(
			"2 users, 0 groups, 0 computers",
			"",
			"Warnings (1)",
			"  no groups were collected",
			"",
			"AS-REP roastable (1)",
			"  BOB@TEST.LOCAL",
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b strings.Builder
			if err := tt.r.WriteText(&b); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			if got := b.String(); got != tt.want {
				t.Errorf("WriteText wrote:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// failWriter is a Writer whose Write always fails with err.
type failWriter struct{ err error }

func (w failWriter) Write([]byte) (int, error) { return 0, w.err }

// TestWriteTextError checks that WriteText returns the error of the Writer.
func TestWriteTextError(t *testing.T) {
	errFull := errors.New("disk full")
	err := report.Report{}.WriteText(failWriter{errFull})
	if !errors.Is(err, errFull) {
		t.Errorf("WriteText error = %v, want %v", err, errFull)
	}
}
