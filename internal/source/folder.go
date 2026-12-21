package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/therealmaxo/BeamServ-UI/internal/form"
)

var folderKind = kind{form.Kind{
	ID: "folder", Name: "Folder", Icon: "folder",
	Summary: "On this machine, also a mounted drive",
	Help: []string{
		"Enter the full path of a folder that the machine running BeamServ-UI can see.",
		"With Docker, the folder must also be listed under volumes in docker-compose.yml.",
		"BeamServ-UI only reads there. Files stay where they are.",
	},
	Fields: []form.Field{{Key: "path", Label: "Folder", Type: form.Text, Icon: "folder", Placeholder: "/mnt/mods"}},
}, newFolder}

type folder struct{ files fs.FS }

func newFolder(v form.Values) (Source, error) {
	if !filepath.IsAbs(v["path"]) {
		return nil, Error("Enter the full path of the folder")
	}
	return folder{os.DirFS(v["path"])}, nil
}

func (f folder) Files(ctx context.Context) ([]File, error) { return filesIn(ctx, f.files) }

func (f folder) Open(_ context.Context, x File, offset int64) (io.ReadCloser, error) {
	return openAt(f.files, x.Path, offset)
}

// filesIn lists a file system. Links are not followed.
func filesIn(ctx context.Context, root fs.FS) ([]File, error) {
	files := []File{}
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case ctx.Err() != nil:
			return errUnreachable
		case !d.Type().IsRegular():
			return nil
		case len(files) >= maxFiles:
			return errTooMany
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, File{ID: path, Path: path, Name: d.Name(), Size: info.Size(), Stamp: fmt.Sprintf("%d|%d", info.Size(), info.ModTime().UnixNano())})
		return nil
	})
	var known Error
	switch {
	case err == nil:
		return files, nil
	case errors.As(err, &known):
		return nil, known
	case errors.Is(err, fs.ErrNotExist):
		return nil, errNotFound
	case errors.Is(err, fs.ErrPermission):
		return nil, Error("No permission to read the folder")
	}
	return nil, errUnreachable
}

func openAt(root fs.FS, path string, offset int64) (io.ReadCloser, error) {
	file, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	seeker, ok := file.(io.Seeker)
	if !ok {
		file.Close()
		return nil, errors.New("cannot seek")
	}
	if _, err := seeker.Seek(offset, io.SeekStart); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
