//go:build ignore

// Rebuild pinned upstream assets with go generate, using only the Go standard library.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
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
	"Scc1t2/0.js":  "a2a037cac1e06a4ed018633eec3d0a49a1a5b8b6a3319bdd123fa942f48e5589",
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
		if name == "Scc1t2/0.js" {
			value = files[name]
		}
		if fmt.Sprintf("%x", sha256.Sum256(value)) != expected {
			return fmt.Errorf("unexpected %s checksum: %s", version, name)
		}
	}
	piano, err := buildPiano(files["Scc1t2/0.js"])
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
	wanted := map[string]bool{"util/sndgen.js": true, "Scc1t2/0.js": true, "COPYING": true, "COPYING.LESSER": true}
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

// buildPiano decodes the SF2 data without executing its JavaScript wrapper.
func buildPiano(source []byte) (map[string][]byte, error) {
	parts := bytes.SplitN(source, []byte("'"), 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid piano wrapper")
	}
	encoded := bytes.ReplaceAll(parts[1], []byte("\\\n"), nil)
	data, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil {
		return nil, err
	}
	chunks := map[string][]byte{}
	if err := readChunks(data, chunks); err != nil {
		return nil, err
	}
	headers, bags, generators, pcm := chunks["shdr"], chunks["ibag"], chunks["igen"], chunks["smpl"]
	if len(headers) == 0 || len(headers)%46 != 0 || len(bags) < 8 || len(bags)%4 != 0 || len(generators)%4 != 0 || len(pcm) == 0 {
		return nil, fmt.Errorf("invalid SF2 piano tables")
	}
	var zones []map[string]any
	for index := 0; index+4 < len(bags); index += 4 {
		begin, end := int(binary.LittleEndian.Uint16(bags[index:])), int(binary.LittleEndian.Uint16(bags[index+4:]))
		if begin > end || end*4 > len(generators) {
			return nil, fmt.Errorf("invalid SF2 zone")
		}
		gen := map[uint16]int{}
		for i := begin * 4; i < end*4; i += 4 {
			gen[binary.LittleEndian.Uint16(generators[i:])] = int(int16(binary.LittleEndian.Uint16(generators[i+2:])))
		}
		sample, ok := gen[53]
		if !ok {
			continue
		}
		if sample < 0 || (sample+1)*46 > len(headers) {
			return nil, fmt.Errorf("invalid SF2 sample")
		}
		header := headers[sample*46 : (sample+1)*46]
		start, finish := int(binary.LittleEndian.Uint32(header[20:])), int(binary.LittleEndian.Uint32(header[24:]))
		loopStart, loopEnd := int(binary.LittleEndian.Uint32(header[28:])), int(binary.LittleEndian.Uint32(header[32:]))
		if binary.LittleEndian.Uint16(header[44:]) != 1 || binary.LittleEndian.Uint32(header[36:]) != 22050 || start >= finish || finish*2 > len(pcm) || loopStart < start || loopEnd > finish || loopStart >= loopEnd {
			return nil, fmt.Errorf("invalid mono 22050 Hz piano sample")
		}
		get := func(key uint16, fallback int) int {
			if value, ok := gen[key]; ok {
				return value
			}
			return fallback
		}
		keys := get(43, 0x7f00) & 0xffff
		zones = append(zones, map[string]any{
			"low": keys & 255, "high": keys >> 8,
			"start": start, "end": finish,
			"loopStart": loopStart - start, "loopEnd": loopEnd - start,
			"loop":    get(54, 0)&1 != 0,
			"root":    get(58, int(header[40])),
			"tune":    float64(get(51, 0)) + float64(get(52, 0)+int(int8(header[41])))/100,
			"scale":   float64(get(56, 100)) / 100,
			"gain":    math.Pow(10, -float64(get(48, 0))/200),
			"decay":   math.Exp2(float64(get(36, -12000)) / 1200),
			"sustain": float64(get(37, 0)) / 10,
			"release": math.Exp2(float64(get(38, -12000)) / 1200),
		})
	}
	if len(zones) != 10 || zones[0]["low"] != 0 || zones[9]["high"] != 127 {
		return nil, fmt.Errorf("unexpected piano key coverage")
	}
	metadata, err := json.MarshalIndent(map[string]any{
		"name": "Scc1t2 piano1", "sampleRate": 22050,
		"sourceSHA256": fmt.Sprintf("%x", sha256.Sum256(source)), "zones": zones,
	}, "", "\t")
	if err != nil {
		return nil, err
	}
	// A single mono PCM WAV holds all samples; JSON stores their frame offsets.
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+len(pcm)))
	wav.WriteString("WAVEfmt ")
	for _, value := range []any{uint32(16), uint16(1), uint16(1), uint32(22050), uint32(44100), uint16(2), uint16(16)} {
		binary.Write(&wav, binary.LittleEndian, value)
	}
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(len(pcm)))
	wav.Write(pcm)
	return map[string][]byte{"piano/piano.wav": wav.Bytes(), "piano/piano.json": append(metadata, '\n')}, nil
}

func readChunks(data []byte, chunks map[string][]byte) error {
	for offset := 0; offset < len(data); {
		if len(data)-offset < 8 {
			return fmt.Errorf("truncated RIFF chunk")
		}
		name := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4:]))
		end := offset + 8 + size
		if end > len(data) {
			return fmt.Errorf("invalid RIFF chunk size")
		}
		block := data[offset+8 : end]
		if name == "RIFF" || name == "LIST" {
			if len(block) < 4 {
				return fmt.Errorf("invalid RIFF container")
			}
			if err := readChunks(block[4:], chunks); err != nil {
				return err
			}
		} else {
			chunks[name] = block
		}
		offset = end + size%2
	}
	return nil
}
