package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileModules(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"main.scss":          `@use "sass:math"; @use "theme"; @use "extra"; @import "legacy"; .card { width: math.div(12px, 3); color: theme.$color; &:hover { color: extra.$color; } }`,
		"_theme.scss":        `@forward "palette";`,
		"_palette.scss":      `$color: red;`,
		"extra/_index.sass":  "$color: blue\n",
		"legacy.import.scss": `.legacy { margin: 0; }`,
		"legacy.scss":        `.wrong { margin: 1px; }`,
	}
	for name, source := range files {
		filename := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	err := run([]string{"-q", "--no-source-map", "--style", "compressed", filepath.Join(dir, "main.scss")}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), ".legacy{margin:0}.card{width:4px;color:red}.card:hover{color:blue}\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected diagnostics: %s", &stderr)
	}
}

func TestLoadPathAndFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "_shared.scss"), []byte(`$text: "中文";`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	err := run([]string{"--no-charset", "--style=compressed", "-I", dir, "-"}, strings.NewReader(`@use "shared"; a { content: shared.$text; }`), &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "a{content:\"中文\"}\n" {
		t.Fatalf("unexpected CSS: %q", got)
	}
	output := filepath.Join(dir, "output.css")
	if err := os.WriteFile(output, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = run([]string{"-", output}, strings.NewReader(`a { color: $undefined; }`), &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "Undefined variable") {
		t.Fatalf("unexpected compilation error: %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "previous" {
		t.Fatalf("failed compile changed existing output: %q, %v", data, err)
	}
}

func TestAmbiguousImport(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"_theme.scss", "theme.scss"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := resolve("theme", fileURL(filepath.Join(dir, "main.scss")), false, nil)
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous import error, got %v", err)
	}
}
