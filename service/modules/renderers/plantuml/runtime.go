package plantuml

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
)

//go:generate go run generate.go

//go:embed engine.js.gz
var engine []byte

const renderTimeout = 10 * time.Second

const engineVersion = "plantuml-mcp-js-0.2.4-adapter-1"

var compileEngine = sync.OnceValues(func() (*moejs.Script, error) {
	reader, err := gzip.NewReader(bytes.NewReader(engine))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	source, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	return moejs.CompileScript("plantuml-engine.js", string(source))
})
var compileRender = sync.OnceValues(func() (*moejs.Script, error) {
	return moejs.CompileScript("plantuml-render.js", `plantumlRender(source, dark, complete)`)
})

type localRuntime struct {
	vm   *moejs.Runtime
	loop *eventloop.Loop
}

var engineLock = make(chan struct{}, 1)
var currentRuntime *localRuntime // Owned exclusively by engineLock.

// Render returns an SVG using the embedded headless engine and Smetana layout.
// It performs no network requests and requires neither Java nor Node.
// External includes and browser-loaded support scripts are not available.
func Render(ctx context.Context, source []byte, dark bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	select {
	case engineLock <- struct{}{}:
		defer func() { <-engineLock }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	library, err := compileEngine()
	if err != nil {
		return nil, err
	}
	script, err := compileRender()
	if err != nil {
		return nil, err
	}
	r := currentRuntime
	fresh := r == nil
	if fresh {
		r = &localRuntime{vm: moejs.NewRuntime(moejs.Options{})}
		r.loop, err = eventloop.New(r.vm, eventloop.Options{})
		if err != nil {
			return nil, err
		}
	}
	var result string
	var called bool
	var stop func() bool
	text := strings.TrimSpace(string(source))
	interrupted := make(chan struct{})
	err = r.loop.Run(func(vm *moejs.Runtime) error {
		// Register after the loop enters: enter clears earlier interrupts.
		stop = context.AfterFunc(ctx, func() {
			r.loop.Interrupt(context.Cause(ctx))
			close(interrupted)
		})
		if fresh {
			if _, err := vm.RunScript(library); err != nil {
				return err
			}
		}
		for name, value := range map[string]any{
			"source": text,
			"dark":   dark,
			"complete": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				value, err := vm.ToGo(moejs.Arg(args, 0))
				if err != nil {
					return moejs.Undefined(), err
				}
				var ok bool
				result, ok = value.(string)
				if !ok {
					return moejs.Undefined(), fmt.Errorf("PlantUML returned %T, expected string", value)
				}
				called = true
				return moejs.Undefined(), nil
			}),
		} {
			if err := vm.SetGlobal(name, value); err != nil {
				return err
			}
		}
		_, err := vm.RunScript(script)
		return err
	})
	if stop != nil && !stop() {
		<-interrupted
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err == nil && !called {
		err = errors.New("PlantUML renderer did not return a result")
	}
	r.vm.ClearInterrupt()
	for _, name := range []string{"source", "dark", "complete"} {
		realm := r.vm.Realm()
		realm.Global.Delete(realm, realm.KeyFromGoString(name))
	}
	r.vm.ReleaseCallData()
	if err != nil {
		// A cancelled render can leave pending jobs/resources in the engine.
		// Discard it so later requests never run those jobs or reuse their data.
		r.loop.Terminate()
		currentRuntime = nil
		return nil, err
	}
	currentRuntime = r
	var response struct {
		Valid        bool   `json:"valid"`
		SVG          string `json:"svg"`
		ErrorMessage string `json:"errorMessage"`
	}
	if err := json.Unmarshal([]byte(result), &response); err != nil {
		return nil, fmt.Errorf("PlantUML response: %w", err)
	}
	if !response.Valid {
		return nil, fmt.Errorf("PlantUML: %s", response.ErrorMessage)
	}
	if !strings.HasPrefix(response.SVG, "<svg ") || len(response.SVG) > 1<<20 {
		return nil, errors.New("PlantUML returned an invalid or oversized SVG")
	}
	return strip([]byte(response.SVG)), nil
}
