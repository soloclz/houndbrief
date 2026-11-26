package collection

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

// Errors that Load returns when fsys holds no data to analyse.
var (
	// ErrNoFiles means that fsys has no file that Find recognises.
	ErrNoFiles = errors.New("no collection files")

	// ErrNoObjects means that every recognised file has an empty data array.
	ErrNoObjects = errors.New("collection files contain no objects")
)

// A ParsedFile is a recognised collection file and its decoded content.
type ParsedFile struct {
	File
	Envelope
}

// A Collection is the result of Load.
type Collection struct {
	// Files holds the recognised files in the order that Find returns them.
	Files []ParsedFile

	// Unhandled holds the paths of .json files that match no object type,
	// as Find returns them.
	Unhandled []string

	// Objects holds the entries of all recognised files, in the order of
	// Files and then of each file's data array, without the entries in
	// Placeholders.
	Objects []Object

	// Placeholders holds the RustHound-CE placeholders that Load dropped from
	// Objects, in the same order. Each entry of Files is in exactly one of
	// Objects and Placeholders. Files keeps every entry, so meta.count still
	// matches the file.
	Placeholders []Object
}

// A DuplicateError means that two entries in Objects have the same
// ObjectIdentifier. Load returns it after it drops the RustHound-CE
// placeholders, so a placeholder and its group are not a duplicate.
type DuplicateError struct {
	// First and Second are the two entries, in the order of Objects.
	First, Second Object
}

// Error names the ObjectIdentifier and the file or files that hold the two
// entries, and says how to make a collection that Load accepts.
func (e *DuplicateError) Error() string {
	first := e.First
	second := e.Second
	if first.Path != second.Path {
		return fmt.Sprintf("duplicate ObjectIdentifier %s in %s and %s: if the files come from different collection runs, keep the files of one run and remove the others; otherwise collect again", second.ObjectIdentifier, first.Path, second.Path)
	}

	return fmt.Sprintf("duplicate ObjectIdentifier %s in %s: the file has two entries for one object; collect again", second.ObjectIdentifier, second.Path)
}

// Load finds the collection files in fsys with Find and decodes each of
// them with Parse, in the order that Find returns them. After decoding a
// file, Load checks that each entry is a JSON object with a non-empty string
// ObjectIdentifier, and that the members that the analyses read have the
// expected JSON types (see entrySchema). It then moves the RustHound-CE
// placeholders of the file to Placeholders, as dropPlaceholders describes, and
// adds the other entries to Objects. It stops at the first file that fails to
// decode or has a bad entry. When every file is loaded, Load checks that no
// two entries in Objects have the same ObjectIdentifier.
//
// Load returns ErrNoFiles if fsys has no recognised file, and ErrNoObjects
// if no recognised file has an entry in its data array; objects in unhandled
// files do not count. An error from Find or Parse is returned as is. An error
// for a bad entry begins with the file's path and names the entry as data[i],
// counting from 0. If a member has the wrong JSON type, the error wraps a
// *json.SemanticError whose JSONPointer names the member. A duplicate
// ObjectIdentifier gives a *DuplicateError for the first entry in Objects
// whose ObjectIdentifier is already used.
func Load(fsys fs.FS) (Collection, error) {
	listing, err := Find(fsys)
	if err != nil {
		return Collection{}, err
	}

	if len(listing.Files) == 0 {
		return Collection{}, ErrNoFiles
	}

	collection := Collection{Unhandled: listing.Unhandled}

	for _, file := range listing.Files {
		env, err := Parse(fsys, file)
		if err != nil {
			return Collection{}, err
		}
		objects, err := buildObjects(file, env)
		if err != nil {
			return Collection{}, fmt.Errorf("%s: %w", file.Path, err)
		}
		kept, placeholders := dropPlaceholders(file, env, objects)

		collection.Placeholders = append(collection.Placeholders, placeholders...)
		collection.Objects = append(collection.Objects, kept...)
		collection.Files = append(collection.Files, ParsedFile{File: file, Envelope: env})
	}

	if err := checkDuplicates(collection.Objects); err != nil {
		return Collection{}, err
	}

	if !slices.ContainsFunc(collection.Files, func(f ParsedFile) bool {
		return len(f.Data) > 0
	}) {
		return Collection{}, ErrNoObjects
	}

	return collection, nil
}

// checkDuplicates returns a *DuplicateError for the first object whose
// ObjectIdentifier an earlier object has, or nil if there is none.
func checkDuplicates(objects []Object) error {
	seen := map[string]Object{}
	for _, o := range objects {
		if first, ok := seen[o.ObjectIdentifier]; ok {
			return &DuplicateError{First: first, Second: o}
		}
		seen[o.ObjectIdentifier] = o
	}

	return nil
}
