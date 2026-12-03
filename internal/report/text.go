package report

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// WriteText writes r to w as text: a summary line of the collection, and
// then each section that has rows. It returns the first error of w.
func (r Report) WriteText(w io.Writer) error {
	userText := "user"
	groupText := "group"
	computerText := "computer"
	users := r.Collection.Users
	groups := r.Collection.Groups
	computers := r.Collection.Computers

	if users != 1 {
		userText += "s"
	}

	if groups != 1 {
		groupText += "s"
	}

	if computers != 1 {
		computerText += "s"
	}

	var versions []string
	for _, meta := range r.Collection.Metadata {
		if meta.CollectorVersion == nil || *meta.CollectorVersion == "" {
			continue
		}
		versions = append(versions, *meta.CollectorVersion)
	}
	slices.Sort(versions)
	versions = slices.Compact(versions)
	versionText := escape(strings.Join(versions, ", "))

	bw := bufio.NewWriter(w)
	if len(versions) > 0 {
		fmt.Fprintf(bw, "%d %s, %d %s, %d %s (%s)", users, userText, groups, groupText, computers, computerText, versionText)
	} else {
		fmt.Fprintf(bw, "%d %s, %d %s, %d %s", users, userText, groups, groupText, computers, computerText)
	}

	fmt.Fprintln(bw)

	writeSection(bw, "Warnings", r.Warnings)

	var dcsync []string
	for _, d := range r.DCSync {
		rights := strings.Join(d.Rights, ", ")
		text := fmt.Sprintf("%s on %s: %s", markDeleted(d.Principal, d.Deleted), d.Domain, rights)
		dcsync = append(dcsync, text)
	}
	writeSection(bw, "DCSync", dcsync)

	var paths []string
	var members []string
	for _, reacher := range r.Reachers {
		text := markDeleted(reacher.Name, reacher.Deleted)

		for _, step := range reacher.Path {
			text += fmt.Sprintf(" -[%s]->", strings.Join(step.Relationships, ", "))
			text += " " + markDeleted(step.To, step.Deleted)
		}
		if reacher.Member {
			members = append(members, text)
		} else {
			paths = append(paths, text)
		}
	}
	writeSection(bw, "Paths to privileged objects", paths)
	writeSection(bw, "Members of privileged objects", members)

	var asrep []string
	for _, user := range r.ASREPRoastable {
		text := markDeleted(user.Name, user.Deleted)
		asrep = append(asrep, text)
	}

	writeSection(bw, "AS-REP roastable", asrep)

	return bw.Flush()
}

// writeSection writes an empty line, the title with the number of rows, and
// each row after two spaces. It writes nothing when there are no rows. Each
// row is written with escape.
func writeSection(w io.Writer, title string, rows []string) {
	if len(rows) == 0 {
		return
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%s (%d)\n", title, len(rows))
	for _, row := range rows {
		fmt.Fprintf(w, "  %s\n", escape(row))
	}
}

// escape returns s with each character that is not printable as its Go
// escape, such as \n or \x1b. A string of the collection that goes through
// escape stays on one line and gives the terminal no control character. A
// backslash stays as it is, so the result does not tell an escape from the
// same characters in s.
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			quoted := strconv.QuoteRune(r)
			b.WriteString(strings.Trim(quoted, "'"))
		}
	}
	return b.String()
}

// markDeleted returns name, with " (deleted)" after it if deleted is true.
func markDeleted(name string, deleted bool) string {
	if deleted {
		return name + " (deleted)"
	}
	return name
}
