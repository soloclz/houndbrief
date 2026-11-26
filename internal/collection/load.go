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

// Load finds the collection files in fsys with Find and decodes each of
// them with Parse, in the order that Find returns them. After decoding a
// file, Load checks that each entry is a JSON object with a non-empty string
// ObjectIdentifier. It then moves the RustHound-CE placeholders of the file to
// Placeholders, as dropPlaceholders describes, and adds the other entries to
// Objects. It stops at the first file that fails to decode or has a bad entry.
//
// Load returns ErrNoFiles if fsys has no recognised file, and ErrNoObjects
// if no recognised file has an entry in its data array; objects in unhandled
// files do not count. An error from Find or Parse is returned as is. An error
// for a bad entry begins with the file's path and names the entry as data[i],
// counting from 0.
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

	if !slices.ContainsFunc(collection.Files, func(f ParsedFile) bool {
		return len(f.Data) > 0
	}) {
		return Collection{}, ErrNoObjects
	}

	return collection, nil
}
