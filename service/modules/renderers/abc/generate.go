//go:build ignore

// Rebuild pinned upstream assets with go generate, using only the Go standard library.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	piano, err := buildTonePiano()
	if err != nil {
		return err
	}
	for name, value := range piano {
		outputs[name] = value
	}
	for name, value := range outputs {
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(name, value, 0644); err != nil {
			return err
		}
	}
	fmt.Printf("Generated abc2svg %s, playback sequencer, licenses, and piano samples.\n", version)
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

// Tone.js distributes these CC BY 3.0 Salamander recordings as compact MP3s.
const toneCommit = "869b6f8d9cddb47d966238c012041480b1ce517a"
const toneBaseURL = "https://raw.githubusercontent.com/Tonejs/audio/" + toneCommit + "/salamander/"

type toneSample struct {
	File    string
	Pitch   int
	BlobSHA string
	Size    int
}

var toneSamples = []toneSample{
	{"A0.mp3", 21, "0f8ccd9719dcad3fc5999b8cb3fd21486dfafd6a", 113969},
	{"C1.mp3", 24, "2b840fc55266201f40769bbfb3c721c7f6ed55fc", 110199},
	{"Ds1.mp3", 27, "a5d68f53d927dfdd405828984bd65dd6792c36d7", 120625},
	{"Fs1.mp3", 30, "254ecc45bc5d91d6667095e9aa8f29e05b4a3fac", 115010},
	{"A1.mp3", 33, "0b2ff3a2688c890f3aaa6b98805cb8959d997890", 115061},
	{"C2.mp3", 36, "3fca8d06f2544e9203439b83fc609ffdf7ff7174", 110357},
	{"Ds2.mp3", 39, "9e7cf544f0656a3cb9fcebd2c6e9d4da4efb8eda", 110796},
	{"Fs2.mp3", 42, "3d1de69b4a8c8644512c775360561c0db6b6db35", 102320},
	{"A2.mp3", 45, "c46996922c542f7a2ccf881a268e7a1ce008458b", 81678},
	{"C3.mp3", 48, "14daa30a2a796149883396b60ef84a3e16e48206", 78036},
	{"Ds3.mp3", 51, "ba3cc489b1fbde1fc14b5f5d6001bf76a3845721", 78717},
	{"Fs3.mp3", 54, "c0971905449a89cab35ec7c5d654ea344a9cb90b", 77933},
	{"A3.mp3", 57, "57924c5572fd136eca8e4dad444a8d8e22b7bbc5", 74526},
	{"C4.mp3", 60, "d5f5819d32641247e33a452df3c81bd3f71422e8", 78718},
	{"Ds4.mp3", 63, "f13123332b689eaa5af6e15e8522c09b6823aeb0", 73519},
	{"Fs4.mp3", 66, "780ba594653d6774b55ef1bcdc3d7513156b269d", 68219},
	{"A4.mp3", 69, "3b19af879f0e0bc07a02cff767b3ff4e95400884", 61148},
	{"C5.mp3", 72, "7064bc84bf13b14f2d8e7ec2dcfa69b2c80a8c06", 68920},
	{"Ds5.mp3", 75, "9a6a24b7076dbdf922a6540896dd058ab56841ec", 58179},
	{"Fs5.mp3", 78, "5d4fcac5facadbe2a449af7a066fe24fb6dea782", 51597},
	{"A5.mp3", 81, "d17d5532527d4af7fccfbc7638af3dbc1ec5e9f3", 45747},
	{"C6.mp3", 84, "c8e20f649bc1ab5d91803c2d97e4c279553496cc", 28065},
	{"Ds6.mp3", 87, "14b38cd4717f5f7cfa1c4748341dcf7de3fd294b", 31395},
	{"Fs6.mp3", 90, "ba3e062847ff431b0f9cafdcff6ce7f6ee5a46f2", 26478},
	{"A6.mp3", 93, "8464e29082f6ecff0491759b7c98ec424df60fda", 30013},
	{"C7.mp3", 96, "4cf780bba322f85942dadfeb08f55693028569c0", 18963},
	{"Ds7.mp3", 99, "ea3e885f21f330c7313350f74fd58911b5948777", 22136},
	{"Fs7.mp3", 102, "431195300fbb91e9dbc3332b48063e17d35d9066", 22709},
	{"A7.mp3", 105, "5e5aa4dc53b2825684740467a194ee9ac6fd76b8", 18730},
	{"C8.mp3", 108, "9297538c383fddc416b618a37697180e302d5b14", 18914},
}

// gitBlobSHA checks downloaded files against the blobs of the pinned commit.
func gitBlobSHA(data []byte) string {
	hash := sha1.New()
	fmt.Fprintf(hash, "blob %d\x00", len(data))
	hash.Write(data)
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func buildTonePiano() (map[string][]byte, error) {
	client := &http.Client{Timeout: time.Minute}
	download := func(name string) ([]byte, error) {
		response, err := client.Get(toneBaseURL + name)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("download piano %s: %s", name, response.Status)
		}
		return io.ReadAll(io.LimitReader(response.Body, 2<<20))
	}
	basePath := "piano/salamander-" + toneCommit[:12] + "/"
	values := make([][]byte, len(toneSamples))
	errors := make([]error, len(toneSamples))
	var workers sync.WaitGroup
	jobs := make(chan int)
	for range 4 {
		workers.Go(func() {
			for i := range jobs {
				sample := toneSamples[i]
				value, err := os.ReadFile(basePath + sample.File)
				if err != nil || len(value) != sample.Size || gitBlobSHA(value) != sample.BlobSHA {
					value, err = download(sample.File)
				}
				if err == nil && (len(value) != sample.Size || gitBlobSHA(value) != sample.BlobSHA) {
					err = fmt.Errorf("unexpected Tone.js sample checksum: %s", sample.File)
				}
				values[i], errors[i] = value, err
			}
		})
	}
	for i := range toneSamples {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	outputs := map[string][]byte{}
	var zones []map[string]any
	for i, sample := range toneSamples {
		if errors[i] != nil {
			return nil, errors[i]
		}
		outputs[basePath+sample.File] = values[i]
		low, high := 0, 127
		if i > 0 {
			low = (toneSamples[i-1].Pitch+sample.Pitch)/2 + 1
		}
		if i+1 < len(toneSamples) {
			high = (sample.Pitch + toneSamples[i+1].Pitch) / 2
		}
		zones = append(zones, map[string]any{
			"low": low, "high": high, "root": sample.Pitch,
			"file":  "salamander-" + toneCommit[:12] + "/" + sample.File,
			"bytes": len(values[i]), "sha256": fmt.Sprintf("%x", sha256.Sum256(values[i])),
		})
	}
	readme, err := download("README")
	if err != nil {
		return nil, err
	}
	outputs["piano/README"] = readme
	metadata, err := json.MarshalIndent(map[string]any{
		"name":   "Salamander Grand Piano (Tone.js MP3)",
		"author": "Alexander Holm", "license": "CC BY 3.0",
		"source": "https://github.com/Tonejs/audio/tree/" + toneCommit + "/salamander",
		"zones":  zones,
	}, "", "\t")
	if err != nil {
		return nil, err
	}
	outputs["piano/piano.json"] = append(metadata, '\n')
	return outputs, nil
}
