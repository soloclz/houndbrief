package report

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"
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
	versionText := strings.Join(versions, ", ")

	bw := bufio.NewWriter(w)
	if len(versions) > 0 {
		fmt.Fprintf(bw, "%d %s, %d %s, %d %s (%s)", users, userText, groups, groupText, computers, computerText, versionText)
	} else {
		fmt.Fprintf(bw, "%d %s, %d %s, %d %s", users, userText, groups, groupText, computers, computerText)
	}

	fmt.Fprintln(bw)

	writeSection(bw, "Warnings", r.Warnings)

	var asrep []string
	for _, user := range r.ASREPRoastable {
		text := user.Name
		if user.Deleted {
			text += " (deleted)"
		}
		asrep = append(asrep, text)
	}

	writeSection(bw, "AS-REP roastable", asrep)

	return bw.Flush()
}

// writeSection writes an empty line, the title with the number of rows, and
// each row after two spaces. It writes nothing when there are no rows.
func writeSection(w io.Writer, title string, rows []string) {
	if len(rows) == 0 {
		return
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%s (%d)\n", title, len(rows))
	for _, row := range rows {
		fmt.Fprintf(w, "  %s\n", row)
	}
}
