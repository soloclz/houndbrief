package collection

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Type is a BloodHound object type, such as "users".
type Type string

// A File is a collection file that Find recognised.
// Path is relative to the root of the fs.FS passed to Find
// and always uses "/" as the separator.
type File struct {
	Type Type
	Path string
}

// A Listing is the result of Find.
type Listing struct {
	// Files holds the recognised files, sorted by object type
	// (users, groups, computers, ...) and then by Path.
	Files []File

	// Unhandled holds the paths of .json files that match no
	// object type, sorted by path.
	Unhandled []string
}

var types = []Type{
	"users", "groups", "computers",
	"domains", "gpos", "ous",
	"containers", "enterprisecas", "rootcas",
	"aiacas", "ntauthstores", "certtemplates", "issuancepolicies",
}

var patterns = []string{"*_%s.json", "%s.json", "*_%s_[0-9][0-9].json"}

// Find walks fsys and classifies each .json file by its name.
// A file named "<type>.json", "<prefix>_<type>.json" or
// "<prefix>_<type>_NN.json", where NN is two digits, goes into
// Files; any other .json file goes into Unhandled.
//
// Find skips files and directories whose names begin with ".",
// entries that are not regular files, and files whose names do not
// end in ".json". It returns an error only if walking fsys fails.
func Find(fsys fs.FS) (Listing, error) {
	var listing Listing
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if p == "." {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		if !d.Type().IsRegular() || !strings.HasSuffix(name, ".json") {
			return nil
		}

		if t, ok := typeOf(name); ok {
			listing.Files = append(listing.Files, File{Type: t, Path: p})
		} else {
			listing.Unhandled = append(listing.Unhandled, p)
		}
		return nil
	})

	if err != nil {
		return Listing{}, err
	}

	slices.SortFunc(listing.Files, func(f1, f2 File) int {
		return cmp.Or(
			cmp.Compare(slices.Index(types, f1.Type), slices.Index(types, f2.Type)),
			cmp.Compare(f1.Path, f2.Path),
		)
	})

	slices.Sort(listing.Unhandled)

	return listing, nil
}

func typeOf(name string) (Type, bool) {
	for _, t := range types {
		for _, pattern := range patterns {
			matched, err := path.Match(fmt.Sprintf(pattern, t), name)
			if err != nil {
				panic(err)
			}
			if matched {
				return t, true
			}
		}
	}
	return "", false
}
