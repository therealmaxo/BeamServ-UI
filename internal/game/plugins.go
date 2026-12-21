package game

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/therealmaxo/BeamServ-UI/bridge"
)

var (
	cobalt = download{"Cobalt Essentials",
		"https://github.com/prestonelam2003/CobaltEssentials/releases/download/v1.7.6/CobaltEssentials.zip",
		"2719e6fb8aedb9d802f2fe51a1cdaf78a9f5fbed6fe6f18b5cb6286b654f1c5d"}
	cei = download{"Cobalt Essentials Interface",
		"https://github.com/StanleyDudek/CobaltEssentialsInterface/releases/download/v0.8.9/Cobalt_Essentials_Interface_v0.8.9.zip",
		"29e94c70033b4a5256ed9bde98ba7c8cda4b25c0380fe8865b223510ceee484d"}
)

const (
	cobaltDir = "Resources/Server/CobaltEssentials/"
	modPrefix = "Resources/Client/"
)

// Plugins tells which of the needed plugins a server has.
type Plugins struct {
	Cobalt bool `json:"cobalt"`
	CEI    bool `json:"cei"`
	Bridge bool `json:"bridge"`
}

func CheckPlugins(s Server) Plugins {
	has := func(file string) bool {
		_, err := s.ReadFile(cobaltDir + file)
		return err == nil
	}
	lua, err := s.ReadFile(bridgeFile)
	return Plugins{
		Cobalt: has("CobaltEssentialsLoader.lua"),
		CEI:    has("extensions/CEI.lua"),
		Bridge: err == nil && versionOf(lua) >= versionOf(bridge.Lua),
	}
}

// InstallPlugins adds what is missing. The part of a plugin that runs in the game goes to the mod folder.
func InstallPlugins(ctx context.Context, s Server, modDir string, progress Progress) error {
	have := CheckPlugins(s)
	if !have.Cobalt {
		if err := installPlugin(ctx, cobalt, s, modDir, progress); err != nil {
			return err
		}
	}
	if !have.CEI {
		if err := installPlugin(ctx, cei, s, modDir, progress); err != nil {
			return err
		}
	}
	if !have.Bridge {
		progress("WebBridge", 1)
		if err := s.WriteFile(bridgeFile, bridge.Lua); err != nil {
			return fmt.Errorf("WebBridge: %w", err)
		}
	}
	return nil
}

func installPlugin(ctx context.Context, d download, s Server, modDir string, progress Progress) error {
	raw, err := d.load(ctx, progress)
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return fmt.Errorf("%s: %w", d.Name, err)
	}
	for _, f := range archive.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if err := installFile(f, s, modDir); err != nil {
			return fmt.Errorf("%s: %w", d.Name, err)
		}
	}
	return nil
}

func installFile(f *zip.File, s Server, modDir string) error {
	name := strings.ReplaceAll(f.Name, `\`, "/")
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return nil
	}
	mod, isMod := strings.CutPrefix(name, modPrefix)
	if !isMod && !strings.HasPrefix(name, cobaltDir) {
		return nil
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, 100<<20))
	if err != nil {
		return err
	}
	if !isMod {
		return s.WriteFile(name, data)
	}
	if filepath.Base(mod) != mod {
		return nil
	}
	if os.WriteFile(filepath.Join(modDir, mod), data, 0o664) != nil {
		return errors.New("The mod folder is not writable")
	}
	return nil
}
