//go:build ignore

// Regenerate the pinned upstream scripts without rewriting generated JavaScript.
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

func main() {
	if err := generate(); err != nil {
		log.Fatal(err)
	}
}

func generate() error {
	client := &http.Client{Timeout: time.Minute}
	var output bytes.Buffer
	writer, err := gzip.NewWriterLevel(&output, gzip.BestCompression)
	if err != nil {
		return err
	}
	for _, asset := range []struct{ name, hash string }{
		{"immutable@5.2.1/dist/immutable.js", "fd8fcb5eb4c462e850ceaf5864a79aa948f567c559d793a3d4fc026936db0b1f"},
		{"sass@2.3.0/sass.dart.js", "07aed5126376df143f9bfee9800596cb722ff1cf2b502ca7d4ed41dbf1f51dfe"},
	} {
		data, err := download(client, asset.name)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != asset.hash {
			return fmt.Errorf("checksum mismatch: %s", asset.name)
		}
		if _, err := writer.Write(append(data, '\n')); err != nil {
			return err
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	for _, license := range []struct{ source, target string }{
		{"sass@2.3.0/LICENSE", "LICENSE.sass"},
		{"immutable@5.2.1/LICENSE", "LICENSE.immutable"},
	} {
		data, err := download(client, license.source)
		if err != nil {
			return err
		}
		if err := os.WriteFile(license.target, data, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile("engine.js.gz", output.Bytes(), 0o644)
}

func download(client *http.Client, name string) ([]byte, error) {
	response, err := client.Get("https://unpkg.com/" + name)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", name, response.Status)
	}
	return io.ReadAll(response.Body)
}
