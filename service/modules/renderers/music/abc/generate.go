//go:build ignore

// Rebuild pinned upstream assets with go generate, using only the Go standard library.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "v1.23.7"
const sourceURL = "https://chiselapp.com/user/moinejf/repository/abc2svg/tarball/abc2svg.tar.gz?uuid=" + version

var coreFiles = strings.Fields(`core/license core/abc2svg.js core/deco.js core/draw.js font.js
core/format.js core/front.js core/music.js core/parse.js core/subs.js
core/svg.js core/tune.js core/lyrics.js core/gchord.js core/tail.js core/modules.js version.txt`)

var checksums = map[string]string{
	"abc2svg-1.js": "4908b355a083fa5f8761a09f53d930404c61e782b7dc23fa513c95bdfff6dd1f",
	"sndgen.js":    "e854a29bdc89b2841c661f852d6bd126c32b3191afc4eb2cb3d05076864441f5",
}

func main() {
	archive := flag.String("archive", "", "use an existing official source archive instead of downloading")
	flag.Parse()
	if err := generate(*archive); err != nil {
		log.Fatal(err)
	}
}

func generate(archive string) error {
	var input io.ReadCloser
	if archive != "" {
		file, err := os.Open(archive)
		if err != nil {
			return err
		}
		input = file
	} else {
		client := &http.Client{Timeout: time.Minute}
		response, err := client.Get(sourceURL)
		if err != nil {
			return err
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return fmt.Errorf("download %s: %s", version, response.Status)
		}
		input = response.Body
	}
	defer input.Close()
	files, err := readArchive(input)
	if err != nil {
		return err
	}
	var core [][]byte
	for _, name := range coreFiles {
		core = append(core, files[name])
	}
	outputs := map[string][]byte{
		"abc2svg-1.js":   bytes.Join(core, []byte("\n")),
		"sndgen.js":      files["util/sndgen.js"],
		"COPYING":        files["COPYING"],
		"COPYING.LESSER": files["COPYING.LESSER"],
	}
	for name, expected := range checksums {
		value := outputs[name]
		if fmt.Sprintf("%x", sha256.Sum256(value)) != expected {
			return fmt.Errorf("unexpected %s checksum: %s", version, name)
		}
	}
	for name, value := range outputs {
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(name, value, 0644); err != nil {
			return err
		}
	}
	fmt.Printf("Generated abc2svg %s, playback sequencer, and licenses.\n", version)
	return nil
}

func readArchive(input io.Reader) (map[string][]byte, error) {
	wanted := map[string]bool{"util/sndgen.js": true, "COPYING": true, "COPYING.LESSER": true}
	for _, name := range coreFiles {
		wanted[name] = true
	}
	compressed, err := gzip.NewReader(input)
	if err != nil {
		return nil, err
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	files := map[string][]byte{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := strings.TrimPrefix(header.Name, "abc2svg/")
		if !wanted[name] {
			continue
		}
		// Read only the selected files, never extract archive-supplied paths.
		if header.Typeflag != tar.TypeReg || header.Size > 8<<20 {
			return nil, fmt.Errorf("invalid upstream file: %s", name)
		}
		value, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		files[name] = value
	}
	for name := range wanted {
		if _, ok := files[name]; !ok {
			return nil, fmt.Errorf("missing upstream file: %s", name)
		}
	}
	return files, nil
}
