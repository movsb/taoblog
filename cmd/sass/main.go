// Command sass compiles stylesheets using official Dart Sass 2.3.0 on moejs.
package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	"github.com/MoeForge/moejs/webapi"
)

//go:generate go run generate.go
//go:embed engine.js.gz
var engine []byte

//go:embed adapter.js
var adapter string

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	style, charset, quiet := "expanded", true, false
	var paths, files []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--version":
			_, err := fmt.Fprintln(stdout, "2.3.0 (Dart Sass on moejs)")
			return err
		case arg == "--help" || arg == "-h":
			_, err := fmt.Fprintln(stdout, "Usage: go tool sass [--style expanded|compressed] [--no-charset] [--no-source-map] [-q] [-I path] input.scss [output.css]\nUse - as input to read stdin. Source maps and watch mode are not supported.")
			return err
		case arg == "--style" || arg == "-s" || arg == "--load-path" || arg == "-I":
			i++
			if i == len(args) {
				return fmt.Errorf("missing value for %s", arg)
			}
			if arg == "--style" || arg == "-s" {
				style = args[i]
			} else {
				paths = append(paths, args[i])
			}
		case strings.HasPrefix(arg, "--style="):
			style = strings.TrimPrefix(arg, "--style=")
		case strings.HasPrefix(arg, "--load-path="):
			paths = append(paths, strings.TrimPrefix(arg, "--load-path="))
		case strings.HasPrefix(arg, "-I"):
			paths = append(paths, arg[2:])
		case arg == "--no-charset":
			charset = false
		case arg == "--quiet" || arg == "-q":
			quiet = true
		case arg == "--no-source-map":
		case arg != "-" && strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unsupported option: %s", arg)
		default:
			files = append(files, arg)
		}
	}
	if len(files) < 1 || len(files) > 2 {
		return errors.New("expected input.scss and optional output.css; see --help")
	}
	if style != "expanded" && style != "compressed" {
		return fmt.Errorf("unsupported output style: %s", style)
	}
	filename, err := filepath.Abs(files[0])
	if err != nil {
		return err
	}
	var source []byte
	if files[0] == "-" {
		source, err = io.ReadAll(stdin)
	} else {
		source, err = os.ReadFile(filename)
	}
	if err != nil {
		return err
	}
	// Dart Sass adds dispatch metadata and call helpers to built-in prototypes.
	vm := moejs.NewRuntime(moejs.Options{MutableIntrinsics: true})
	loop, err := eventloop.New(vm, eventloop.Options{})
	if err != nil {
		return err
	}
	api, err := webapi.Install(loop, webapi.Options{})
	if err != nil {
		return err
	}
	defer api.Close()
	reader, err := gzip.NewReader(bytes.NewReader(engine))
	if err != nil {
		return err
	}
	defer reader.Close()
	library, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	script, err := moejs.CompileScript("sass.js", string(library)+"\n"+adapter)
	if err != nil {
		return err
	}
	if _, err = vm.RunScript(script); err != nil {
		return err
	}
	globals := map[string]any{
		"source": string(source), "filename": fileURL(filename),
		"style": style, "charset": charset, "quiet": quiet,
		"location": map[string]any{"href": "file:///"},
		"sassResolve": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			resolved, err := resolve(args[0].String(), args[1].String(), args[2].AsBool(), paths)
			if err != nil {
				return moejs.Undefined(), err
			}
			return vm.FromGo(resolved)
		}),
		"sassRead": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			name, err := filePath(args[0].String())
			if err != nil {
				return moejs.Undefined(), err
			}
			data, err := os.ReadFile(name)
			if err != nil {
				return moejs.Undefined(), err
			}
			return vm.FromGo(string(data))
		}),
		"sassWarn": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			_, err := fmt.Fprintln(stderr, args[0].String())
			return moejs.Undefined(), err
		}),
	}
	for name, value := range globals {
		if err := vm.SetGlobal(name, value); err != nil {
			return err
		}
	}
	call, err := moejs.CompileScript("compile.js", `try { compileSass(source, filename, style, charset, quiet); } catch (error) { throw new Error(String(error)); }`)
	if err != nil {
		return err
	}
	result, err := vm.RunScript(call)
	if err != nil {
		return err
	}
	css := result.String()
	if css != "" {
		css += "\n"
	}
	if len(files) == 2 && files[1] != "-" {
		return os.WriteFile(files[1], []byte(css), 0o644)
	}
	_, err = io.WriteString(stdout, css)
	return err
}

// A custom scheme routes relative imports through our importer instead of
// the browser build's unavailable Node.js filesystem importer.
func fileURL(name string) string {
	return (&url.URL{Scheme: "sass-go", Path: filepath.ToSlash(name)}).String()
}

func filePath(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "sass-go" || u.Host != "" {
		return "", fmt.Errorf("unsupported stylesheet URL: %s", raw)
	}
	return filepath.FromSlash(u.Path), nil
}

func resolve(raw, containing string, fromImport bool, paths []string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	var candidates []string
	if u.IsAbs() {
		if u.Scheme != "sass-go" {
			return "", nil
		}
		name, err := filePath(raw)
		if err != nil {
			return "", err
		}
		candidates = append(candidates, name)
	} else {
		base, err := filePath(containing)
		if err != nil {
			return "", err
		}
		candidates = append(candidates, filepath.Join(filepath.Dir(base), filepath.FromSlash(u.Path)))
		for _, dir := range paths {
			name, err := filepath.Abs(filepath.Join(dir, filepath.FromSlash(u.Path)))
			if err != nil {
				return "", err
			}
			candidates = append(candidates, name)
		}
	}
	for _, candidate := range candidates {
		name, err := findStylesheet(candidate, fromImport)
		if err != nil {
			return "", err
		}
		if name != "" {
			return fileURL(name), nil
		}
	}
	return "", nil
}

func findStylesheet(name string, fromImport bool) (string, error) {
	resolved, err := findFile(name, fromImport)
	if err != nil || resolved != "" || filepath.Ext(name) != "" {
		return resolved, err
	}
	return findFile(filepath.Join(name, "index"), fromImport)
}

func findFile(name string, fromImport bool) (string, error) {
	ext := filepath.Ext(name)
	exts := []string{".sass", ".scss"}
	if ext == ".sass" || ext == ".scss" || ext == ".css" {
		name = strings.TrimSuffix(name, ext)
		exts = []string{ext}
	}
	groups := [][]string{exts}
	if ext == "" {
		groups = append(groups, []string{".css"})
	}
	if fromImport {
		var imports []string
		for _, ext := range exts {
			imports = append(imports, ".import"+ext)
		}
		groups = append([][]string{imports}, groups...)
	}
	for _, suffixes := range groups {
		var matches []string
		for _, suffix := range suffixes {
			for _, candidate := range []string{name + suffix, filepath.Join(filepath.Dir(name), "_"+filepath.Base(name)+suffix)} {
				info, err := os.Stat(candidate)
				if err == nil && !info.IsDir() {
					matches = append(matches, candidate)
				} else if err != nil && !errors.Is(err, os.ErrNotExist) {
					return "", err
				}
			}
		}
		if len(matches) > 1 {
			return "", fmt.Errorf("ambiguous stylesheet: %s", strings.Join(matches, ", "))
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
	}
	return "", nil
}
