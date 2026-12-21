// Package source fetches mods from elsewhere, such as a cloud or a network drive.
//
// A new kind of source needs a type that implements Source, and a line in kinds.
package source

import (
	"context"
	"errors"
	"io"
	"slices"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

// File is a file in a source.
type File struct {
	ID    string `json:"id"`   // stays the same when the file is renamed, if the source knows such a thing
	Path  string `json:"path"` // within the source, with the name at the end
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Stamp string `json:"stamp"` // changes whenever the content changes
}

// Source is a folder somewhere else.
type Source interface {
	// Files lists the folder with everything below it.
	Files(ctx context.Context) ([]File, error)
	// Open reads a file, starting at offset.
	Open(ctx context.Context, f File, offset int64) (io.ReadCloser, error)
}

// Error is a message for the user. It never contains a link or a password.
type Error string

func (e Error) Error() string { return string(e) }

const (
	errUnreachable = Error("Not reachable")
	errUnreadable  = Error("Sends an unreadable answer")
	errLogin       = Error("Wrong name or password, or no access")
	errNotFound    = Error("The folder does not exist")
	errTooMany     = Error("Too many files in the folder")
)

const maxFiles = 5000

type kind struct {
	form.Kind
	connect func(form.Values) (Source, error)
}

var kinds = []kind{oneDriveKind, googleDriveKind, dropboxKind, nextcloudKind, webDAVKind, networkDriveKind, folderKind}

// Kinds describes all kinds of sources.
func Kinds() []form.Kind {
	var all []form.Kind
	for _, k := range kinds {
		all = append(all, k.Kind)
	}
	return all
}

func find(id string) (kind, bool) {
	i := slices.IndexFunc(kinds, func(k kind) bool { return k.ID == id })
	if i < 0 {
		return kind{}, false
	}
	return kinds[i], true
}

// Kind returns the description of one kind.
func Kind(id string) (form.Kind, bool) {
	k, ok := find(id)
	return k.Kind, ok
}

// Connect prepares access to a source. It does not use the network yet.
func Connect(id string, settings form.Values) (Source, error) {
	k, ok := find(id)
	if !ok {
		return nil, errors.New("Unknown kind of source")
	}
	return k.connect(settings)
}
