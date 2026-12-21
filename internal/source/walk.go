package source

// entry is a file, or a folder if folder is set to whatever the source calls it.
type entry struct {
	File
	folder string
}

// walk collects the files of a folder and all folders below it. list returns the entries of one folder.
func walk(root string, list func(folder string) ([]entry, error)) ([]File, error) {
	type pending struct{ folder, path string }
	files := []File{}
	queue, seen := []pending{{root, ""}}, 0
	for len(queue) > 0 {
		here := queue[0]
		queue = queue[1:]
		entries, err := list(here.folder)
		if err != nil {
			return nil, err
		}
		if seen += len(entries); seen > maxFiles {
			return nil, errTooMany
		}
		for _, e := range entries {
			path := here.path + e.Name
			if e.folder != "" {
				queue = append(queue, pending{e.folder, path + "/"})
				continue
			}
			e.Path = path
			files = append(files, e.File)
		}
	}
	return files, nil
}
