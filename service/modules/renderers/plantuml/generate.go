//go:build ignore

// Generate the pinned MIT headless engine without Node/MCP/Viz dependencies.
// Run from this directory with go run generate.go, or use go generate.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

const baseURL = "https://unpkg.com/@plantuml/mcp-js@0.2.4/"
const engineSHA256 = "b465cf167db9822e9a6032ec16d4a0f2e8a1cb10f62b4e54b7073aaa94cfb485"

func main() {
	if err := generate(); err != nil {
		log.Fatal(err)
	}
}

func generate() error {
	client := &http.Client{Timeout: time.Minute}
	engine, err := download(client, "engine.js")
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(engine)) != engineSHA256 {
		return fmt.Errorf("unexpected PlantUML engine checksum")
	}
	// TeaVM's named ESM exports aren't needed by the embedded classic script.
	start := bytes.LastIndex(engine, []byte("export {"))
	if start < 0 || !bytes.HasSuffix(bytes.TrimSpace(engine[start:]), []byte("};")) {
		return fmt.Errorf("unexpected PlantUML engine exports")
	}
	adapter, err := os.ReadFile("adapter.js")
	if err != nil {
		return err
	}
	license, err := download(client, "LICENSE")
	if err != nil {
		return err
	}
	// Preserve TeaVM's original control flow and names for moejs compatibility.
	// Compress the embedded asset instead of rewriting the generated JavaScript.
	var bundle bytes.Buffer
	w, err := gzip.NewWriterLevel(&bundle, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := w.Write(engine[:start]); err != nil {
		return err
	}
	if _, err := w.Write(adapter); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := os.WriteFile("engine.js.gz", bundle.Bytes(), 0o644); err != nil {
		return err
	}
	return os.WriteFile("LICENSE.plantuml", license, 0o644)
}

func download(client *http.Client, name string) ([]byte, error) {
	response, err := client.Get(baseURL + name)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", name, response.Status)
	}
	return io.ReadAll(response.Body)
}
