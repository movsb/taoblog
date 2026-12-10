//go:build ignore

// Fetch the pinned official WASM, restore its C API names, and translate it to Go.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const version = "6.4.1"
const archiveHash = "a8acee77326eca2494f917ea67ded0dce53f14892355ae0c1685128bbcd3ac02"
const compilerVersion = "v0.7.0"
const packagePath = "github.com/movsb/taoblog/service/modules/renderers/music/verovio/internal/vrv"

func main() {
	archive := flag.String("archive", "", "read an existing official npm archive")
	compiler := flag.String("compiler", "", "use an existing wasm2go binary")
	flag.Parse()
	if err := generate(*archive, *compiler); err != nil {
		log.Fatal(err)
	}
}

func generate(archive, compiler string) error {
	var data []byte
	var err error
	if archive != "" {
		data, err = os.ReadFile(archive)
	} else {
		client := &http.Client{Timeout: 2 * time.Minute}
		response, e := client.Get("https://registry.npmjs.org/verovio/-/verovio-" + version + ".tgz")
		if e != nil {
			return e
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("Verovio download: %s", response.Status)
		}
		data, err = io.ReadAll(io.LimitReader(response.Body, 16<<20))
	}
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != archiveHash {
		return fmt.Errorf("unexpected Verovio archive checksum")
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	var glue string
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if header.Name == "package/dist/verovio-module.mjs" {
			content, err := io.ReadAll(reader)
			if err != nil {
				return err
			}
			glue = string(content)
			break
		}
	}
	if glue == "" {
		return fmt.Errorf("missing official WASM module")
	}
	wasm, err := extractWASM(glue)
	if err != nil {
		return err
	}
	wasm, err = restoreNames(wasm, glue)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "verovio-*.wasm")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(wasm); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	args := []string{"-pure", "-i", file.Name(), "-out-dir", "internal/vrv", "-pkg", "vrv", "-import", packagePath, "-step-budget", "-entry-exports", "initialize,constructor,destructor,getLog,getMEI,getMIDIValuesForElement,getNotatedIdForElement,getPageCount,getTimeForElement,loadData,renderToSVG,renderToTimemap,resetXmlIdSeed,setOptions,malloc,free,getVersion"}
	var cmd *exec.Cmd
	if compiler == "" {
		cmd = exec.Command("go", append([]string{"run", "github.com/goccy/wasm2go/cmd/wasm2go@" + compilerVersion}, args...)...)
	} else {
		cmd = exec.Command(compiler, args...)
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func extractWASM(glue string) ([]byte, error) {
	_, literal, ok := strings.Cut(glue, "function findWasmBinary(){return binaryDecode('")
	if !ok {
		return nil, fmt.Errorf("unrecognized official WASM wrapper")
	}
	var wasm []byte
	for len(literal) > 0 && literal[0] != '\'' {
		char, _, tail, err := strconv.UnquoteChar(literal, '\'')
		if err != nil {
			return nil, err
		}
		literal = tail
		// Emscripten's binaryDecode maps its escaped Latin-1 string to bytes.
		wasm = append(wasm, byte((^int32(char)>>8)&int32(char)))
	}
	if !bytes.HasPrefix(wasm, []byte("\x00asm\x01\x00\x00\x00")) {
		return nil, fmt.Errorf("invalid WASM header")
	}
	return wasm, nil
}
func readU32(data *[]byte) (uint64, error) {
	value, n := binary.Uvarint(*data)
	if n <= 0 {
		return 0, fmt.Errorf("invalid WASM integer")
	}
	*data = (*data)[n:]
	return value, nil
}
func readName(data *[]byte) (string, error) {
	n, err := readU32(data)
	if err != nil || n > uint64(len(*data)) {
		return "", fmt.Errorf("invalid WASM name")
	}
	name := string((*data)[:n])
	*data = (*data)[n:]
	return name, nil
}
func putName(out []byte, name string) []byte {
	out = binary.AppendUvarint(out, uint64(len(name)))
	return append(out, name...)
}

// Restore minified imports/exports from the pinned glue, avoiding Go case-folding
// collisions between exports such as w and W.
func restoreNames(wasm []byte, glue string) ([]byte, error) {
	exports := map[string]string{"w": "initialize", "v": "memory", "__indirect_function_table": "indirect_function_table"}
	for _, match := range regexp.MustCompile(`([_a-zA-Z0-9]+)=Module\["[^\"]+"\]=wasmExports\["([^\"]+)"\]`).FindAllStringSubmatch(glue, -1) {
		exports[match[2]] = strings.TrimPrefix(strings.TrimLeft(match[1], "_"), "vrvToolkit_")
	}
	// Emscripten runtime exports are not assigned through Module, and their
	// minified names change when toolkit exports are added between releases.
	for _, match := range regexp.MustCompile(`([_a-zA-Z0-9]+)=wasmExports\["([^\"]+)"\]`).FindAllStringSubmatch(glue, -1) {
		if _, exists := exports[match[2]]; !exists {
			exports[match[2]] = strings.TrimLeft(match[1], "_")
		}
	}
	_, importsText, ok := strings.Cut(glue, "var wasmImports={")
	if !ok {
		return nil, fmt.Errorf("missing import names")
	}
	importsText, _, _ = strings.Cut(importsText, "};")
	imports := map[string]string{}
	for _, pair := range strings.Split(importsText, ",") {
		key, value, ok := strings.Cut(pair, ":")
		if !ok {
			return nil, fmt.Errorf("invalid import name")
		}
		imports[key] = strings.TrimLeft(value, "_")
	}
	out, rest := append([]byte(nil), wasm[:8]...), wasm[8:]
	for len(rest) > 0 {
		id := rest[0]
		rest = rest[1:]
		n, err := readU32(&rest)
		if err != nil || n > uint64(len(rest)) {
			return nil, fmt.Errorf("invalid WASM section")
		}
		section := rest[:n]
		rest = rest[n:]
		if id == 2 || id == 7 {
			count, err := readU32(&section)
			if err != nil {
				return nil, err
			}
			body := binary.AppendUvarint(nil, count)
			for range count {
				name, err := readName(&section)
				if err != nil {
					return nil, err
				}
				originalName := name
				if id == 2 {
					name, err = readName(&section)
					if err != nil {
						return nil, err
					}
					body = putName(body, "env")
					name = imports[name]
				} else {
					name = exports[name]
				}
				if name == "" {
					return nil, fmt.Errorf("unmapped WASM name %q in section %d", originalName, id)
				}
				body = putName(body, name)
				if len(section) == 0 {
					return nil, fmt.Errorf("truncated WASM export")
				}
				kind := section[0]
				section = section[1:]
				if id == 2 && kind != 0 {
					return nil, fmt.Errorf("unexpected non-function import")
				}
				index, err := readU32(&section)
				if err != nil {
					return nil, err
				}
				body = append(body, kind)
				body = binary.AppendUvarint(body, index)
			}
			section = body
		}
		out = append(out, id)
		out = binary.AppendUvarint(out, uint64(len(section)))
		out = append(out, section...)
	}
	return out, nil
}
