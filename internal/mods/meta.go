package mods

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type Info struct {
	Kind  string
	Title string
	Thumb string
	IDs   []string
}

var (
	vehicleInfo  = regexp.MustCompile(`(?i)^vehicles/([^/]+)/info\.json$`)
	levelInfo    = regexp.MustCompile(`(?i)^levels/([^/]+)/(info\.json|.*\.(level\.json|mis))$`)
	vehicleAny   = regexp.MustCompile(`(?i)^vehicles/([^/]+)/`)
	levelPicture = regexp.MustCompile(`(?i)^levels/([^/]+)/[^/]*(preview|loading)[^/]*\.(jpe?g|png|webp)$`)
	infoPicture  = regexp.MustCompile(`(?i)^mod_info/.*\.(jpe?g|png)$`)
	carPicture   = regexp.MustCompile(`(?i)^vehicles/[^/]+/[^/]+\.(jpe?g|png)$`)
	texture      = regexp.MustCompile(`(?i)_(d|n|s|nm|ao|b|r|o)\.(png|jpe?g)$`)
	comment      = regexp.MustCompile(`(?m)^\s*//.*$`)
	commaEnd     = regexp.MustCompile(`,(\s*[}\]])`)
	field        = regexp.MustCompile(`"(Brand|Name|title)"\s*:\s*"([^"]{1,80})"`)
	spaces       = regexp.MustCompile(`\s+`)
)

func readEntry(f *zip.File, limit int64) ([]byte, error) {
	r, err := openZip(f)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, limit))
}

// fields reads the names from an info.json; many mods have slightly broken JSON.
func fields(f *zip.File) map[string]string {
	out := map[string]string{}
	if f == nil {
		return out
	}
	raw, _ := readEntry(f, 4<<20)
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	var v map[string]any
	if json.Unmarshal(commaEnd.ReplaceAll(comment.ReplaceAll(raw, nil), []byte("$1")), &v) == nil {
		for _, k := range []string{"Brand", "Name", "title"} {
			if s, ok := v[k].(string); ok {
				out[k] = strings.TrimSpace(s)
			}
		}
		return out
	}
	for _, m := range field.FindAllSubmatch(raw, -1) {
		out[string(m[1])] = string(m[2])
	}
	return out
}

func heading(s string) string {
	up := true
	return strings.Map(func(r rune) rune {
		defer func() { up = !unicode.IsLetter(r) }()
		if up {
			return unicode.ToUpper(r)
		}
		return unicode.ToLower(r)
	}, strings.ReplaceAll(s, "_", " "))
}

// Describe finds kind, title and preview picture of a mod.
func Describe(file, sig, thumbs string) (Info, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return Info{Kind: "broken", IDs: []string{}}, err
	}
	defer z.Close()
	lower := map[string]*zip.File{}
	var names []string
	vehicles, levels, touched, ui := map[string]bool{}, map[string]bool{}, false, false
	for _, f := range z.File {
		n := zipName(f)
		if isDir(n) || f.UncompressedSize64 == 0 {
			continue
		}
		names = append(names, n)
		lower[strings.ToLower(n)] = f
		// only folders with their own info.json or level are what the mod brings along
		if m := vehicleInfo.FindStringSubmatch(n); m != nil {
			vehicles[m[1]] = true
		}
		if m := levelInfo.FindStringSubmatch(n); m != nil {
			levels[m[1]] = true
		}
		if m := vehicleAny.FindStringSubmatch(n); m != nil && !strings.EqualFold(m[1], "common") {
			touched = true
		}
		ui = ui || strings.HasPrefix(strings.ToLower(n), "ui/")
	}
	cars, maps := sorted(vehicles), sorted(levels)
	info := Info{IDs: []string{}}
	var pictures []string
	switch {
	case len(maps) > 0:
		info.Kind = "map"
		info.Title = fields(lower["levels/"+strings.ToLower(maps[0])+"/info.json"])["title"]
		if info.Title == "" || strings.HasPrefix(info.Title, "levels.") {
			info.Title = heading(maps[0])
		}
		for _, n := range names {
			if m := levelPicture.FindStringSubmatch(n); m != nil && strings.EqualFold(m[1], maps[0]) {
				pictures = append(pictures, n)
			}
		}
	case len(cars) > 0:
		info.Kind = "car"
		f := fields(lower["vehicles/"+strings.ToLower(cars[0])+"/info.json"])
		info.Title = strings.TrimSpace(f["Brand"] + " " + f["Name"])
		for _, c := range cars {
			for _, e := range []string{"jpg", "png", "jpeg", "webp"} {
				if n := "vehicles/" + strings.ToLower(c) + "/default." + e; lower[n] != nil {
					pictures = append(pictures, n)
				}
			}
		}
	case touched:
		info.Kind = "part"
	case ui:
		info.Kind = "ui"
	default:
		info.Kind = "script"
	}
	if len(pictures) == 0 {
		for _, n := range names {
			if infoPicture.MatchString(n) {
				pictures = append(pictures, n)
			}
		}
	}
	if len(pictures) == 0 {
		for _, n := range names {
			if carPicture.MatchString(n) && !texture.MatchString(n) {
				pictures = append(pictures, n)
			}
		}
	}
	for _, n := range pictures[:min(len(pictures), 4)] {
		f := lower[strings.ToLower(n)]
		if f.UncompressedSize64 > 25_000_000 {
			continue
		}
		key := sha256.Sum256([]byte(sig + n))
		name := hex.EncodeToString(key[:])[:24]
		if thumbnail(f, filepath.Join(thumbs, name+".jpg")) == nil {
			info.Thumb = name
			break
		}
	}
	if t := []rune(spaces.ReplaceAllString(info.Title, " ")); len(t) > 80 {
		info.Title = string(t[:80])
	} else {
		info.Title = string(t)
	}
	for _, x := range maps {
		info.IDs = append(info.IDs, "levels/"+x)
	}
	for _, x := range cars {
		info.IDs = append(info.IDs, "vehicles/"+x)
	}
	info.IDs = slices.Clip(info.IDs[:min(len(info.IDs), 60)])
	return info, nil
}

func sorted(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func thumbnail(f *zip.File, target string) error {
	raw, err := readEntry(f, 25<<20)
	if err != nil {
		return err
	}
	head, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if head.Width < 120 || head.Height < 80 || head.Width*head.Height > 60_000_000 {
		return image.ErrFormat
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	scale := min(1, 640/float64(head.Width), 400/float64(head.Height))
	dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(head.Width)*scale)), max(1, int(float64(head.Height)*scale))))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{14, 14, 16, 255}), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 84}); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, buf.Bytes(), 0o644)
}
