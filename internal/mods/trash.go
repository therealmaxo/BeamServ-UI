package mods

import (
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/therealmaxo/BeamServ-UI/internal/store"
)

func (l *Library) trashPath(id string) string {
	return filepath.Join(l.server.TrashDir(), id+".zip")
}

func (l *Library) moveToTrash(name, user, reason string) error {
	if err := os.MkdirAll(l.server.TrashDir(), 0o755); err != nil {
		return err
	}
	info, err := os.Stat(l.modPath(name))
	if err != nil {
		return err
	}
	item := store.TrashItem{ID: randomName(), File: name, Size: info.Size(), Deleted: time.Now().Unix(), User: user, Reason: reason}
	if err := os.Rename(l.modPath(name), l.trashPath(item.ID)); err != nil {
		return err
	}
	if err := l.db.AddTrash(item); err != nil {
		return err
	}
	return l.db.ForgetMod(name)
}

func (l *Library) emptyTrash() {
	items, err := l.db.Trash()
	if err != nil {
		slog.Error("reading the trash", "error", err)
		return
	}
	oldest := time.Now().Unix() - l.limits.TrashDays*86400
	for _, item := range items {
		if item.Deleted >= oldest {
			continue
		}
		if err := os.Remove(l.trashPath(item.ID)); err != nil && !missing(err) {
			slog.Warn("emptying the trash", "error", err)
			continue
		}
		if err := l.db.ForgetTrash(item.ID); err != nil {
			slog.Error("emptying the trash", "error", err)
		}
	}
}
