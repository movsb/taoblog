//go:build ignore

// Copy the installed, locked Tldraw assets into the admin's embedded static FS.
// Run from this directory after bun install, or use go generate.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

func main() {
	if err := generate(); err != nil {
		log.Fatal(err)
	}
}

func generate() error {
	const source = "node_modules/@tldraw/assets"
	const target = "../statics/tldraw-assets"
	version, err := packageVersion("node_modules/tldraw/package.json")
	if err != nil {
		return err
	}
	assetsVersion, err := packageVersion(source + "/package.json")
	if err != nil {
		return err
	}
	if assetsVersion != version {
		return fmt.Errorf("tldraw version %s differs from assets version %s", version, assetsVersion)
	}
	temp, err := os.MkdirTemp(filepath.Dir(target), ".tldraw-assets-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	for _, dir := range []string{"fonts", "icons", "translations", "embed-icons"} {
		if err := os.CopyFS(filepath.Join(temp, dir), os.DirFS(filepath.Join(source, dir))); err != nil {
			return err
		}
	}
	license, err := os.ReadFile(source + "/LICENSE.md")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(temp, "LICENSE.md"), license, 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	return os.Rename(temp, target)
}

func packageVersion(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return "", err
	}
	if pkg.Version == "" {
		return "", fmt.Errorf("missing package version in %s", path)
	}
	return pkg.Version, nil
}
