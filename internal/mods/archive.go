// Package mods checks, unpacks, activates and manages mods.
package mods

import (
	"path"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	archives = map[string]bool{".zip": true, ".rar": true, ".7z": true}
	modDirs  = set("vehicles levels lua ui scripts gameplay art shaders sounds vehiclegroups campaigns locales common flowgraph")
	// Files that say nothing about the content: a folder "Vehicles" full of ZIPs and previews is not a mod
	neutral = set(".zip .rar .7z .txt .url .md .html .nfo .pdf .png .jpg .jpeg .webp .gif")
	junk    = set("__macosx .ds_store thumbs.db desktop.ini")
)

const (
	maxFiles = 300_000
	maxDepth = 3
)

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

func ext(name string) string { return strings.ToLower(path.Ext(name)) }

// IsArchive tells whether the file name belongs to an accepted archive.
func IsArchive(name string) bool { return archives[ext(name)] }

// Rejected carries the reason that is shown on the website.
type Rejected string

func (r Rejected) Error() string { return string(r) }

var (
	archiveEnd = regexp.MustCompile(`(?i)\.(zip|rar|7z)$`)
	notPlain   = regexp.MustCompile(`[^A-Za-z0-9 ._()\[\]+&,'-]+`)
	umlauts    = strings.NewReplacer("ß", "ss", "ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue")
)

// CleanName makes a file name that BeamMP can handle safely: no ';', no path, ASCII only.
func CleanName(name string) string {
	stem := path.Base(strings.ReplaceAll(name, `\`, "/"))
	stem = umlauts.Replace(norm.NFC.String(archiveEnd.ReplaceAllString(stem, "")))
	var b strings.Builder
	for _, r := range norm.NFKD.String(stem) {
		if r < 128 {
			b.WriteRune(r)
		}
	}
	stem = strings.Trim(notPlain.ReplaceAllString(b.String(), "_"), " ._")
	stem = strings.Trim(stem[:min(len(stem), 110)], " ._")
	if stem == "" {
		stem = "mod"
	}
	return stem + ".zip"
}

func parts(name string) []string {
	var out []string
	for _, p := range strings.Split(strings.ReplaceAll(name, `\`, "/"), "/") {
		if p != "" && p != "." {
			out = append(out, p)
		}
	}
	return out
}

func isDir(name string) bool { return strings.HasSuffix(name, "/") || strings.HasSuffix(name, `\`) }

// isMod tells whether the folders of a BeamNG mod are at the top level.
func isMod(names []string) bool {
	for _, name := range names {
		p := parts(name)
		if len(p) < 2 || isDir(name) {
			continue
		}
		top, e := strings.ToLower(p[0]), ext(p[len(p)-1])
		if !modDirs[top] || e == "" || neutral[e] {
			continue
		}
		// a Cobalt plugin has a lua folder too; in the game there is always ge/vehicle/common below it
		if top == "lua" {
			if len(p) < 3 {
				continue
			}
			if s := strings.ToLower(p[1]); s != "ge" && s != "vehicle" && s != "common" {
				continue
			}
		}
		return true
	}
	return false
}

var drive = regexp.MustCompile(`^[A-Za-z]:`)

// guard counts while reading and stops at dangerous paths and decompression bombs.
type guard struct {
	limit, packed, total int64
	count                int
}

func (g *guard) entry(name string, size int64) error {
	g.count++
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) || drive.MatchString(name) {
		return Rejected("Unsafe file path in the archive")
	}
	for _, p := range parts(name) {
		if p == ".." {
			return Rejected("Unsafe file path in the archive")
		}
	}
	if g.count > maxFiles {
		return Rejected("Too many files in the archive")
	}
	return g.add(size)
}

func (g *guard) add(n int64) error {
	g.total += n
	if g.total > g.limit || g.total > 2<<30 && g.packed > 0 && g.total/g.packed > 100 {
		return Rejected("Far too large when unpacked")
	}
	return nil
}
