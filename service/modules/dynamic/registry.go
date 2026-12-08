package dynamic

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofsnotify/fsnotify"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/version"
	"github.com/movsb/taoblog/theme/modules/sass"
)

type _Content struct {
	styleFiles  []string
	scriptFiles []string

	private fs.FS
	public  fs.FS

	handler http.Handler
}

var (
	_Dynamic    = map[string]*_Content{}
	once        sync.Once
	reloadAll   atomic.Bool
	reloadLock  sync.RWMutex
	_invalidate func()

	contents atomic.Pointer[contentSnapshot]
)

type contentSnapshot struct {
	mod     time.Time
	styles  []byte
	scripts []byte
	roots   *http.ServeMux
}

// Snapshot 返回同一次构建的修改时间、样式和脚本。
func Snapshot() (time.Time, []byte, []byte) {
	c := contents.Load()
	if c == nil {
		return time.Time{}, nil, nil
	}
	return c.mod, c.styles, c.scripts
}

func ModTime() time.Time {
	mod, _, _ := Snapshot()
	return mod
}

func GetStyles() []byte {
	_, styles, _ := Snapshot()
	return styles
}

func GetScripts() []byte {
	_, _, scripts := Snapshot()
	return scripts
}

type ContentChanged interface {
	Reload() <-chan struct{}
}

func initModule(module string) *_Content {
	c := _Dynamic[module]
	if c != nil {
		return c
	}
	c = &_Content{}
	_Dynamic[module] = c
	return c
}

func (m *Module) WithRoots(publicEmbed, publicRoot, privateEmbed, privateRoot fs.FS) {
	reloadLock.Lock()
	defer reloadLock.Unlock()
	c := initModule(m.name)
	c.private = utils.IIF(version.DevMode(), privateRoot, privateEmbed)
	c.public = utils.IIF(version.DevMode(), publicRoot, publicEmbed)
}

func filesExists(f fs.FS, paths ...string) {
	for _, p := range paths {
		f := utils.Must1(f.Open(p))
		f.Close()
	}
}

func (m *Module) WithStyles(paths ...string) {
	reloadLock.Lock()
	defer reloadLock.Unlock()
	module := m.name
	c := initModule(module)
	c.styleFiles = paths

	filesExists(c.private, paths...)

	if dirFS, ok := c.private.(*utils.OSDirFS); ok {
		if _, err := fs.Stat(c.private, `style.scss`); err == nil {
			root := path.Clean(dirFS.Root())
			if version.DevMode() {
				sass.WatchDefaultAsync(root)
			}
			go func() {
				events, close := utils.Must2(dirFS.Watch())
				defer close()
				for e := range events {
					name := strings.TrimPrefix(strings.TrimPrefix(e.Name, root), `/`)
					if slices.Contains(paths, name) && e.Op.Has(fsnotify.Create|fsnotify.Write|fsnotify.Rename|fsnotify.Remove) {
						// log.Println(`需要重新加载样式`, e)
						reloadAll.Store(true)
					}
				}
			}()
		}
	}

	if cc, ok := c.private.(ContentChanged); ok {
		go func() {
			for range cc.Reload() {
				log.Println(`需要重新加载样式`, module)
				reloadAll.Store(true)
			}
		}()
	}
}

func (m *Module) WithScripts(paths ...string) {
	reloadLock.Lock()
	defer reloadLock.Unlock()
	module := m.name
	c := initModule(module)
	c.scriptFiles = paths

	filesExists(c.private, paths...)

	if dirFS, ok := c.private.(*utils.OSDirFS); ok {
		root := path.Clean(dirFS.Root())
		go func() {
			events, close := utils.Must2(dirFS.Watch())
			defer close()
			for e := range events {
				name := strings.TrimPrefix(strings.TrimPrefix(e.Name, root), `/`)
				if slices.Contains(paths, name) && e.Op.Has(fsnotify.Create|fsnotify.Write|fsnotify.Rename|fsnotify.Remove) {
					log.Println(`需要重新加载脚本`, e)
					reloadAll.Store(true)
				}
			}
		}()
	}

	if cc, ok := c.private.(ContentChanged); ok {
		go func() {
			for range cc.Reload() {
				log.Println(`需要重新加载脚本`, module)
				reloadAll.Store(true)
			}
		}()
	}
}

// 线程安全。
func (m *Module) WithHandler(handler http.Handler) {
	reloadLock.Lock()
	defer reloadLock.Unlock()

	c := initModule(m.name)
	c.handler = handler

	reloadAll.Store(true)
}

func initContents() {
	var (
		styleBuilder  bytes.Buffer
		scriptBuilder bytes.Buffer
	)

	mod := time.Now()
	roots := http.NewServeMux()
	defer _invalidate()

	for module, d := range _Dynamic {
		// 已发布的路由保留本次构建的配置，避免后续注册修改影响正在处理的请求。
		d := *d
		if d.public != nil || d.handler != nil {
			handler := func(w http.ResponseWriter, r *http.Request) {
				if d.public != nil {
					// 不直接 ServeFS 是因为 embed.FS 不支持 ModTime.
					// 进而导致浏览器缓存不生效。
					f, err := http.FS(d.public).Open(r.URL.Path)
					if err == nil {
						defer f.Close()
						if strings.HasSuffix(r.URL.Path, `/`) || utils.Must1(f.Stat()).IsDir() {
							http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
							return
						}
						http.ServeContent(w, r, r.URL.Path, mod, f)
						return
					}
					// TODO 其它错误被忽略了。
				}
				if d.handler != nil {
					d.handler.ServeHTTP(w, r)
				} else {
					http.NotFound(w, r)
				}
			}
			roots.Handle(
				fmt.Sprintf(`GET /%s/`, module),
				http.StripPrefix(`/`+module, http.HandlerFunc(handler)),
			)
		}

		read := func(path string) []byte {
			return utils.Must1(fs.ReadFile(d.private, path))
		}

		fmt.Fprintf(&styleBuilder, "/* %s */\n", module)
		for _, s := range d.styleFiles {
			styleBuilder.Write(read(s))
			styleBuilder.WriteByte('\n')
		}
		styleBuilder.WriteByte('\n')

		fmt.Fprintf(&scriptBuilder, "// %s\n", module)
		for _, s := range d.scriptFiles {
			scriptBuilder.Write(read(s))
			scriptBuilder.WriteByte('\n')
		}
		scriptBuilder.WriteByte('\n')
	}

	contents.Store(&contentSnapshot{mod: mod, styles: styleBuilder.Bytes(), scripts: scriptBuilder.Bytes(), roots: roots})
}

////////////////////////////////////////////////////////////////////////////////

// Module 将动态资源配置绑定到注册时指定的模块名。
type Module struct {
	name string
}

var (
	inits       []func()
	initsLock   sync.Mutex
	onceInits   sync.Once
	initsCalled bool
)

// RegisterInit 延迟配置模块；首次初始化之后的注册会立即执行。
func RegisterInit(module string, init func(*Module)) {
	run := func() { init(&Module{name: module}) }
	initsLock.Lock()
	if !initsCalled {
		inits = append(inits, run)
		initsLock.Unlock()
		return
	}
	initsLock.Unlock()
	run()
	reloadAll.Store(true)
}

func callInits() {
	initsLock.Lock()
	pending := inits
	inits = nil
	initsCalled = true
	initsLock.Unlock()
	for _, init := range pending {
		init()
	}
}

// 主题、扩展有变动的时候可以调用此方法更新动态内容。
func Reload() {
	reloadAll.Store(true)
	InitAll()
}
