package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The names are invented, like the pictures.
var modNames = []string{
	"Falke GT", "Nordwind Kombi", "Rivo Turbo", "Titan Pickup", "Comet 500", "Alpen Rallye", "Stadtflitzer", "Blitz RS",
	"Waldläufer 4x4", "Orka Coupé", "Kranich Van", "Sprint 16V", "Mammut Truck", "Luchs Drift", "Panorama Bus", "Vento Roadster",
}

// carMod makes a mod with a car that the server accepts. number decides about colour and size.
func carMod(name string, number int) []byte {
	id := idFor(name)
	return zipOf(map[string][]byte{
		"vehicles/" + id + "/info.json":   mustJSON(object{"Name": name, "Brand": "Playground"}),
		"vehicles/" + id + "/default.jpg": picture(number),
		"vehicles/" + id + "/body.bin":    noise(60_000 + number%10*70_000),
	})
}

func mapMod(name string) []byte {
	id := idFor(name)
	return zipOf(map[string][]byte{
		"levels/" + id + "/info.json":              mustJSON(object{"title": name}),
		"levels/" + id + "/" + id + "_preview.jpg": picture(7),
		"levels/" + id + "/terrain.bin":            noise(400_000),
	})
}

func idFor(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 && r != ' ' {
			return r
		}
		return '_'
	}, strings.ToLower(name))
}

func mustJSON(v any) []byte {
	raw, err := json.Marshal(v)
	must(err)
	return raw
}

func noise(size int) []byte {
	out := make([]byte, size)
	for i := range out {
		out[i] = byte(rand.Uint32())
	}
	return out
}

func zipOf(files map[string][]byte) []byte {
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for name, content := range files {
		f, err := archive.Create(name)
		must(err)
		f.Write(content)
	}
	must(archive.Close())
	return out.Bytes()
}

// picture draws a simple car.
func picture(number int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	fill := func(r image.Rectangle, c color.Color) {
		draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
	}
	wheel := func(x int) {
		for dy := -44; dy <= 44; dy++ {
			half := int(math.Sqrt(float64(44*44 - dy*dy)))
			fill(image.Rect(x-half, 292+dy, x+half, 293+dy), color.Gray{24})
		}
	}
	fill(img.Bounds(), color.Gray{210})
	fill(image.Rect(0, 290, 640, 400), color.Gray{186})
	fill(image.Rect(90, 200, 550, 290), hue(float64(number)*0.381966))
	for y := range 80 { // the cabin gets narrower towards the top
		fill(image.Rect(190+(80-y)*3/4, 120+y, 480-(80-y)*3/4, 121+y), color.RGBA{40, 44, 52, 255})
	}
	wheel(185)
	wheel(455)
	var out bytes.Buffer
	must(jpeg.Encode(&out, img, &jpeg.Options{Quality: 82}))
	return out.Bytes()
}

func hue(h float64) color.Color {
	part := func(shift float64) uint8 { return uint8(125 + 85*math.Cos(2*math.Pi*(h+shift))) }
	return color.RGBA{part(0), part(0.33), part(0.67), 255}
}

// ---------------------------------------------------------------- Files for trying things out

// examples can be put into the cloud, or downloaded and uploaded by hand.
var examples = []struct {
	ID   string
	Make func() (file string, content []byte)
}{
	{"mod", func() (string, []byte) {
		n := rand.IntN(1000)
		name := fmt.Sprintf("%s %d", modNames[n%len(modNames)], n)
		return idFor(name) + ".zip", carMod(name, n)
	}},
	{"map", func() (string, []byte) { return "bergstrecke.zip", mapMod("Bergstrecke") }},
	{"bundle", func() (string, []byte) {
		all := map[string][]byte{"read me.txt": []byte("Three mods in one archive")}
		for i := range 3 {
			name := fmt.Sprintf("%s %d", modNames[i+3], rand.IntN(100))
			all["mods/"+idFor(name)+".zip"] = carMod(name, i+3)
		}
		return fmt.Sprintf("sammlung_%d.zip", time.Now().Unix()%10000), zipOf(all)
	}},
	{"again", func() (string, []byte) { return "comet_500.zip", carMod("Comet 500", rand.IntN(100)) }},
	{"broken", func() (string, []byte) {
		whole := carMod("Broken", 1)
		return "kaputt.zip", whole[:len(whole)/2]
	}},
	{"nomod", func() (string, []byte) {
		return "urlaubsfotos.zip", zipOf(map[string][]byte{"strand.jpg": picture(2), "meer.jpg": picture(3)})
	}},
}

func example(id string) (file string, content []byte, ok bool) {
	for _, e := range examples {
		if e.ID == id {
			file, content = e.Make()
			return file, content, true
		}
	}
	return "", nil, false
}

// fillCloud gives the cloud something to begin with.
func fillCloud() {
	put := func(path string, content []byte) {
		file := filepath.Join(cloudDir, path)
		must(os.MkdirAll(filepath.Dir(file), 0o777))
		must(os.WriteFile(file, content, 0o666))
	}
	if entries, _ := os.ReadDir(cloudDir); len(entries) > 0 {
		return
	}
	put("comet_500.zip", carMod("Comet 500", 4))
	put("Autos/kranich_van.zip", carMod("Kranich Van", 10))
	put("Karten/bergstrecke.zip", mapMod("Bergstrecke"))
}

func fillMods(folder string) error {
	for i, name := range modNames {
		if err := os.WriteFile(filepath.Join(folder, idFor(name)+".zip"), carMod(name, i), 0o644); err != nil {
			return err
		}
	}
	return nil
}
