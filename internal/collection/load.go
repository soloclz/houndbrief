package collection

import (
	"errors"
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
}

// Load finds the collection files in fsys with Find and decodes each of
// them with Parse, in the order that Find returns them.
//
// Load returns ErrNoFiles if fsys has no recognised file, and ErrNoObjects
// if no recognised file has an entry in its data array; objects in unhandled
// files do not count. An error from Find, or from Parse for the first file
// that fails, is returned as is.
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
		collection.Files = append(collection.Files, ParsedFile{File: file, Envelope: env})
	}

	if !slices.ContainsFunc(collection.Files, func(f ParsedFile) bool {
		return len(f.Data) > 0
	}) {
		return Collection{}, ErrNoObjects
	}

	return collection, nil
}
