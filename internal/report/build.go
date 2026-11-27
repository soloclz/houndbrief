// Package report builds the report of a loaded collection. json.Marshal of a
// Report gives the JSON form of the report.
package report

import (
	"github.com/free8ear/houndbrief/internal/collection"
)

// Collection tells what files and objects a collection holds.
type Collection struct {
	// Users, Groups and Computers are the numbers of user, group and
	// computer objects. The RustHound-CE placeholders are not counted.
	Users     int `json:"users"`
	Groups    int `json:"groups"`
	Computers int `json:"computers"`

	// Files holds the number of files of each object type. A file with no
	// entries is counted. A type that has no files is not in Files.
	Files map[collection.Type]int `json:"files"`

	// Unhandled holds the paths of the .json files that match no object
	// type, in the order of collection.Collection.Unhandled.
	Unhandled []string `json:"unhandled"`

	// Metadata holds the meta object of each file that has one, by the path
	// of the file.
	Metadata map[string]collection.Meta `json:"metadata"`
}

// A Report is the report of a collection.
type Report struct {
	Collection Collection `json:"collection"`
}

// Build returns the report of c.
func Build(c collection.Collection) Report {
	r := Report{}
	r.Collection.Metadata = make(map[string]collection.Meta)
	r.Collection.Files = make(map[collection.Type]int)
	for _, o := range c.Objects {
		switch o.Type {
		case "users":
			r.Collection.Users++
		case "groups":
			r.Collection.Groups++
		case "computers":
			r.Collection.Computers++
		}
	}

	for _, f := range c.Files {
		r.Collection.Files[f.Type]++

		if f.Meta != nil {
			r.Collection.Metadata[f.Path] = *f.Meta
		}
	}

	r.Collection.Unhandled = c.Unhandled
	return r
}
