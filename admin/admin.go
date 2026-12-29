package admin

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"image/png"
	"io"
	"io/fs"
	"log"
	"net/http"
	urlpkg "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/movsb/taoblog/cmd/config"
	"github.com/movsb/taoblog/gateway"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/modules/version"
	co "github.com/movsb/taoblog/protocols/go/handy/content_options"
	"github.com/movsb/taoblog/protocols/go/proto"
	"github.com/movsb/taoblog/service"
	"github.com/movsb/taoblog/service/micros/auth"
	"github.com/movsb/taoblog/service/micros/auth/client_login"
	"github.com/movsb/taoblog/service/micros/auth/cookies"
	"github.com/movsb/taoblog/service/micros/auth/user"
	"github.com/movsb/taoblog/service/models"
	"github.com/movsb/taoblog/service/modules/dynamic"
	"github.com/movsb/taoblog/theme/modules/handle304"
	"github.com/movsb/taoblog/theme/modules/sass"
	_ "github.com/movsb/taoblog/theme/share/auth"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

//go:generate ../setup/scripts/build-editor.sh
//go:generate go tool sass --style compressed --no-charset --no-source-map dynamic/style.scss dynamic/style.css
//go:embed statics templates dynamic/*.js dynamic/style.css
var _embed embed.FS
var _dynamicRoot = utils.NewOSDirFS(dir.SourceAbsoluteDir().Join("dynamic"))

type LoginData struct {
	Name string
}

type Admin struct {
	cfg    *config.Config
	rootFS fs.FS
	tmplFS fs.FS

	prefix string

	// NOTE：这是进程内直接调用的。
	// 如果改成连接，需要考虑 metadata 转发问题。
	management proto.ManagementServer
	svc        proto.TaoBlogServer
	gateway    *gateway.Gateway

	templates *utils.TemplateLoader

	getName func() string

	webAuthnHandler func() http.Handler
	userManager     *auth.UserManager
	authFrontend    *auth.Auth
	clientLogin     *client_login.ClientLoginService
	caldavEnabled   bool
}

func NewAdmin(cfg *config.Config, gateway *gateway.Gateway, management proto.ManagementServer, svc proto.TaoBlogServer, userManager *auth.UserManager, authFrontend *auth.Auth, clientLogin *client_login.ClientLoginService, prefix string, getHome func() string, getName func() string, options ...Option) *Admin {
	if !strings.HasSuffix(prefix, "/") {
		panic("前缀应该以 / 结束。")
	}

	var rootFS fs.FS
	var tmplFS fs.FS

	if version.DevMode() {
		dir := dir.SourceRelativeDir()
		rootFS = os.DirFS(dir.Join(`statics`))
		tmplFS = utils.NewOSDirFS(dir.Join(`templates`))
		sass.WatchDefaultAsync(dir.Join("dynamic"))
	} else {
		rootFS = utils.Must1(fs.Sub(_embed, `statics`))
		tmplFS = utils.Must1(fs.Sub(_embed, `templates`))
	}

	a := &Admin{
		cfg:     cfg,
		rootFS:  rootFS,
		tmplFS:  tmplFS,
		svc:     svc,
		gateway: gateway,
		prefix:  prefix,
		getName: getName,

		userManager:  userManager,
		management:   management,
		authFrontend: authFrontend,
		clientLogin:  clientLogin,
	}

	for _, opt := range options {
		opt(a)
	}

	a.loadTemplates()
	return a
}

func (a *Admin) handleWebAuthn(w http.ResponseWriter, r *http.Request) {
	if a.webAuthnHandler != nil {
		a.webAuthnHandler().ServeHTTP(w, r)
		return
	}
	http.NotFound(w, r)
}

// fs 可以传 nil，表示使用 embed 文件系统。
func (a *Admin) Handler() http.Handler {
	m := http.NewServeMux()

	m.HandleFunc("GET /script.js", func(w http.ResponseWriter, r *http.Request) {
		root := utils.Must1(fs.Sub(_embed, "dynamic"))
		if version.DevMode() {
			root = _dynamicRoot
		}
		var script bytes.Buffer
		mod := version.Time
		for _, name := range []string{"utils.js", "script.js", "session.js"} {
			script.Write(utils.Must1(fs.ReadFile(root, name)))
			script.WriteByte('\n')
			if info, err := fs.Stat(root, name); err == nil && info.ModTime().After(mod) {
				mod = info.ModTime()
			}
		}
		handle304.MustRevalidate(w)
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		http.ServeContent(w, r, "script.js", mod, bytes.NewReader(script.Bytes()))
	})

	m.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		root := utils.Must1(fs.Sub(_embed, "dynamic"))
		if version.DevMode() {
			root = _dynamicRoot
		}
		dynamic.InitAll()
		css := utils.Must1(fs.ReadFile(root, "style.css"))
		mod := version.Time
		if info, err := fs.Stat(root, "style.css"); err == nil && !info.ModTime().IsZero() {
			mod = info.ModTime()
		}
		sharedMod, shared, _ := dynamic.Snapshot()
		if sharedMod.After(mod) {
			mod = sharedMod
		}
		css = append(append(css, '\n'), shared...)
		handle304.MustRevalidate(w)
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		http.ServeContent(w, r, "style.css", mod, bytes.NewReader(css))
	})

	// 奇怪，这里不能写 GET /，会冲突。
	m.HandleFunc(`/`, func(w http.ResponseWriter, r *http.Request) {
		handle304.MustRevalidate(w)
		utils.ServeFSWithAutoModTime(w, r, a.rootFS, r.URL.Path)
	})
	m.Handle(`GET /{$}`, a.requireLogin(a.getRoot))

	m.HandleFunc(`GET /session`, a.getSession)
	m.HandleFunc(`GET /login`, a.getLogin)
	m.HandleFunc(`GET /logout`, a.getLogout)
	m.HandleFunc(`POST /logout`, a.postLogout)

	m.Handle(`GET /files`, a.requireLogin(func(w http.ResponseWriter, r *http.Request) {
		if !user.Context(r.Context()).User.IsAdmin() {
			http.Error(w, `此操作无权限。`, http.StatusForbidden)
			return
		}
		a.executeTemplate(w, `files.html`, nil)
	}))
	m.Handle(`/files/data`, a.requireLogin(func(w http.ResponseWriter, r *http.Request) {
		if handler, ok := a.svc.(interface {
			HandleRootFiles(http.ResponseWriter, *http.Request)
		}); ok {
			handler.HandleRootFiles(w, r)
		} else {
			http.Error(w, `文件管理不可用`, http.StatusServiceUnavailable)
		}
	}))

	m.Handle(`GET /config`, a.requireLogin(a.getConfig))
	m.Handle(`POST /config/test-mail`, a.requireLogin(a.postTestMail))
	m.Handle(`POST /config/test-storage/{provider}`, a.requireLogin(a.postTestStorage))
	m.Handle(`GET /profile`, a.requireLogin(a.getProfile))
	m.Handle(`GET /editor`, a.requireLogin(a.getEditor))
	m.Handle(`GET /notes`, a.requireLogin(a.getNotes))
	m.Handle(`GET /reorder`, a.requireLogin(a.getReorder))
	m.Handle(`GET /otp`, a.requireLogin(a.getOTP))
	m.Handle(`POST /otp`, a.requireLogin(a.postOTP))
	m.Handle(`GET /notify`, a.requireLogin(a.getNotify))
	m.Handle(`POST /notify`, a.requireLogin(a.postNotify))
	m.Handle(`GET /category`, a.requireLogin(a.getCategory))

	m.HandleFunc(`POST /login/basic`, a.loginByPassword)
	m.HandleFunc(`/login/client`, a.loginByClient)

	const webAuthnPrefix = `/login/webauthn/`
	m.Handle(webAuthnPrefix, http.StripPrefix(strings.TrimSuffix(webAuthnPrefix, `/`), http.HandlerFunc(a.handleWebAuthn)))

	return http.StripPrefix(strings.TrimSuffix(a.prefix, "/"), m)
}

func (a *Admin) prefixed(s string) string {
	return filepath.Join(a.prefix, s)
}

func (a *Admin) redirectToLogin(w http.ResponseWriter, r *http.Request, to string) {
	args := urlpkg.Values{}
	args.Set(`u`, to)

	u, err := urlpkg.Parse(a.prefixed(`/login`))
	if err != nil {
		panic(err)
	}

	u.RawQuery = args.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (a *Admin) requireLogin(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !user.Context(r.Context()).User.IsGuest() {
			w.Header().Add(`Cache-Control`, `no-store`)
			h.ServeHTTP(w, r)
			return
		}
		a.redirectToLogin(w, r, r.RequestURI)
	})
}

func (a *Admin) getRoot(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, a.prefixed(`/profile`), http.StatusFound)
}

func (a *Admin) loadTemplates() {
	funcs := template.FuncMap{
		"adminStyleURL":  func() string { return a.prefixed("style.css") },
		"adminScriptURL": func() string { return a.prefixed("script.js") },
	}
	a.templates = utils.NewTemplateLoader(a.tmplFS, funcs, nil)
}

func (a *Admin) executeTemplate(w io.Writer, name string, data any) {
	t2 := a.templates.GetNamed(name)
	if t2 == nil {
		panic(`未找到模板：` + name)
	}
	if err := t2.Execute(w, data); err != nil {
		log.Println(err)
	}
}

// 返回登录状态。
func (a *Admin) getSession(w http.ResponseWriter, r *http.Request) {
	ac := user.Context(r.Context())
	if !ac.User.IsGuest() {
		json.NewEncoder(w).Encode(struct {
			UserID int64 `json:"user_id"`
		}{
			UserID: ac.User.ID,
		})
		return
	}
	w.WriteHeader(http.StatusUnauthorized)
}

func (a *Admin) getLogin(w http.ResponseWriter, r *http.Request) {
	if !user.Context(r.Context()).User.IsGuest() {
		to := a.prefixed(`/profile`)
		if u := r.URL.Query().Get(`u`); u != "" {
			// 只允许重定向到本站的路径，防止被利用进行钓鱼攻击。
			if pu, err := urlpkg.Parse(u); err == nil && pu.Scheme == `` && pu.Host == `` {
				to = u
			}
		}
		http.Redirect(w, r, to, http.StatusFound)
		return
	}

	d := LoginData{
		Name: a.getName(),
	}

	a.executeTemplate(w, `login.html`, &d)
}

func (a *Admin) getLogout(w http.ResponseWriter, r *http.Request) {
	cookies.RemoveCookie(w, r)
	http.Redirect(w, r, a.prefixed(`/login`), http.StatusFound)
}
func (a *Admin) postLogout(w http.ResponseWriter, r *http.Request) {
	cookies.RemoveCookie(w, r)
}

type ConfigData struct {
	Name string
	User *user.User

	IconSize int

	SiteConfig   *proto.SiteConfig
	ThemeConfig  *config.ThemeVariablesConfig
	OthersConfig *config.OthersConfig
	NotifyConfig *config.NotificationConfig

	FileSyncConfigs   []FileSyncConfigData
	MenusConfig       config.Menus
	MaintenanceConfig *config.MaintenanceConfig
}

type FileSyncConfigData struct {
	Provider string
	Name     string
	Config   *config.OSSConfigWithEnabled
}

func (c ConfigData) IconDataURL() template.URL {
	return template.URL(c.SiteConfig.Icon)
}
func (c ConfigData) MenusJSON() template.JS {
	return template.JS(string(utils.Must1(json.Marshal(c.MenusConfig))))
}

func (a *Admin) getConfig(w http.ResponseWriter, r *http.Request) {
	ac := user.MustBeAdmin(r.Context())
	d := ConfigData{
		Name:         a.getName(),
		User:         ac.User,
		IconSize:     service.IconSize,
		SiteConfig:   utils.Must1(a.management.GetSiteConfig(r.Context(), &proto.GetSiteConfigRequest{})).GetConfig(),
		ThemeConfig:  &a.cfg.Theme.Variables,
		OthersConfig: &a.cfg.Others,
		NotifyConfig: &a.cfg.Notify,

		FileSyncConfigs: []FileSyncConfigData{
			{Provider: "r2", Name: "Cloudflare R2", Config: &a.cfg.Site.Sync.R2},
			{Provider: "cos", Name: "腾讯云 COS", Config: &a.cfg.Site.Sync.COS},
			{Provider: "aliyun", Name: "阿里云 OSS", Config: &a.cfg.Site.Sync.Aliyun},
		},
		MenusConfig:       a.cfg.Menus,
		MaintenanceConfig: &a.cfg.Maintenance,
	}
	a.executeTemplate(w, `config.html`, &d)
}

type ProfileData struct {
	a    *Admin
	Name string
	User *user.User

	ThemeName   config.ThemeName
	CalendarURL string
	CalDAVURL   string
}

// 输出的是 ID，不是 PublicKey。目前只作展示使用。
func (d *ProfileData) PublicKeys() []string {
	ss := make([]string, 0, len(d.User.Credentials))
	for _, c := range d.User.Credentials {
		ss = append(ss, base64.RawURLEncoding.EncodeToString(c.ID))
	}
	return ss
}

func (d *ProfileData) AvatarURL() string {
	return d.a.gateway.AvatarURL(int(d.User.ID))
}

func (a *Admin) getProfile(w http.ResponseWriter, r *http.Request) {
	settings := utils.Must1(a.svc.GetUserSettings(r.Context(), &proto.GetUserSettingsRequest{}))
	d := &ProfileData{
		a:           a,
		Name:        a.getName(),
		User:        user.Context(r.Context()).User,
		CalendarURL: settings.CalendarUrl,
		ThemeName:   a.cfg.Theme.Name,
	}
	if a.caldavEnabled {
		home := utils.Must1(urlpkg.Parse(a.cfg.Site.GetHome()))
		d.CalDAVURL = home.ResolveReference(&urlpkg.URL{Path: `/v3/dav/`}).String()
	}
	a.executeTemplate(w, `profile.html`, &d)
}

type ReorderData struct {
	Posts []*proto.Post
}

func (a *Admin) getReorder(w http.ResponseWriter, r *http.Request) {
	d := &ReorderData{
		Posts: utils.Must1(a.svc.GetTopPosts(r.Context(), &proto.GetTopPostsRequest{})).Posts,
	}
	a.executeTemplate(w, `reorder.html`, &d)
}

type OTPData struct {
	User *user.User

	Prompt bool

	Set   bool
	Image template.URL // base64 data url
	URL   template.URL // otp url

	Validate bool
	Error    string
}

func (a *Admin) getOTP(w http.ResponseWriter, r *http.Request) {
	ac := user.MustNotBeGuest(r.Context())

	isPrompt := r.URL.Query().Get(`prompt`) == `1`
	if isPrompt {
		d := OTPData{
			Prompt: true,
		}
		a.executeTemplate(w, `otp.html`, &d)
		return
	}

	isSet := r.URL.Query().Get(`set`) == `1`
	if isSet {
		// 防止重复生成覆盖。
		if ac.User.OtpSecret != `` {
			utils.HTTPError(w, http.StatusBadRequest)
			return
		}

		key := utils.Must1(totp.Generate(totp.GenerateOpts{
			Issuer:      a.getName(),
			AccountName: fmt.Sprint(ac.User.ID),
		}))

		image := func() string {
			buf := bytes.NewBuffer(nil)
			png.Encode(buf, utils.Must1(key.Image(500, 500)))
			return utils.CreateDataURL(buf.Bytes()).String()
		}()

		d := OTPData{
			User:  ac.User,
			Set:   true,
			URL:   template.URL(key.URL()),
			Image: template.URL(image),
		}

		a.executeTemplate(w, `otp.html`, &d)
		return
	}

	utils.HTTPError(w, http.StatusNotFound)
}

func (a *Admin) postOTP(w http.ResponseWriter, r *http.Request) {
	ac := user.MustNotBeGuest(r.Context())

	isValidate := r.URL.Query().Get(`validate`) == `1`
	if isValidate {
		// 防止重复生成覆盖。
		if ac.User.OtpSecret != `` {
			utils.HTTPError(w, http.StatusForbidden)
			return
		}

		var (
			// TODO: 不要使用前端上传的，内部缓存作 session。
			url      = r.PostFormValue(`url`)
			password = r.PostFormValue(`password`)
		)
		key := utils.Must1(otp.NewKeyFromURL(url))
		if !totp.Validate(password, key.Secret()) {
			w.WriteHeader(http.StatusForbidden)
			d := OTPData{
				Validate: true,
				Error:    `错误：输入的动态密码无法完成验证。`,
			}
			a.executeTemplate(w, `otp.html`, &d)
			return
		}

		a.userManager.SetUserOTPSecret(ac.User, key.Secret())

		d := OTPData{
			Validate: true,
			Error:    ``,
		}
		a.executeTemplate(w, `otp.html`, &d)
		return
	}

	utils.HTTPError(w, http.StatusNotFound)
}

type NotifyData struct {
	Email     string
	BarkToken string
}

func (a *Admin) getNotify(w http.ResponseWriter, r *http.Request) {
	ac := user.MustNotBeGuest(r.Context())

	d := NotifyData{
		Email:     ac.User.Email,
		BarkToken: ac.User.BarkToken,
	}

	a.executeTemplate(w, `notify.html`, &d)
}

func (a *Admin) postNotify(w http.ResponseWriter, r *http.Request) {
	ac := user.MustNotBeGuest(r.Context())

	var (
		email     = r.PostFormValue(`email`)
		barkToken = r.PostFormValue(`bark_token`)
	)

	utils.Must1(a.userManager.UpdateUser(
		r.Context(),
		&proto.UpdateUserRequest{
			User: &proto.User{
				Id:        ac.User.ID,
				Email:     email,
				BarkToken: barkToken,
			},
			UpdateEmail:     true,
			UpdateBarkToken: true,
		}),
	)

	http.Redirect(w, r, a.prefixed(`/profile`), http.StatusFound)
}

type CategoryData struct {
	Settings *proto.Settings
	Cats     []*proto.Category
}

func (a *Admin) getCategory(w http.ResponseWriter, r *http.Request) {
	ac := user.MustNotBeGuest(r.Context())
	_ = ac

	d := CategoryData{
		Cats:     utils.Must1(a.svc.ListCategories(r.Context(), &proto.ListCategoriesRequest{})).Categories,
		Settings: utils.Must1(a.svc.GetUserSettings(r.Context(), &proto.GetUserSettingsRequest{})),
	}

	a.executeTemplate(w, `category.html`, &d)
}

type EditorData struct {
	Notebook     bool
	NotebookPane bool
	Notes        []*proto.Post

	User  *user.User
	Post  *proto.Post
	Cats  []*proto.Category
	Draft *proto.PostDraft
}

func (d *EditorData) DraftSavedAtRelative() string {
	return utils.RelativeDate(time.UnixMilli(d.Draft.GetSavedAt()))
}

// 任何时候修改了此版本号都要记得同步 service/modules/renderers/image/table.go 文件的后端渲染代码。
//go:generate bash -c "curl -L 'https://unpkg.com/javascript-table-editor@1.0.12/dist/table.iife.min.js' > statics/table.iife.min.js"

func (a *Admin) getEditor(w http.ResponseWriter, r *http.Request) {
	a.getEditorPage(w, r, false)
}

func (a *Admin) getNotes(w http.ResponseWriter, r *http.Request) {
	a.getEditorPage(w, r, true)
}

func (a *Admin) getEditorPage(w http.ResponseWriter, r *http.Request, notebook bool) {
	ac := user.Context(r.Context())
	pane := notebook && r.URL.Query().Get(`pane`) == `1`
	page := `editor`
	var notes []*proto.Post
	if notebook {
		page = `notes`
	}
	if notebook && !pane {
		rsp, err := a.svc.ListPosts(r.Context(), &proto.ListPostsRequest{
			Ownership: proto.Ownership_OwnershipMineAll,
			Kinds:     []string{`post`},
			OrderBy:   `modified DESC, id DESC`,
		})
		if err != nil {
			utils.HTTPError(w, http.StatusInternalServerError)
			return
		}
		notes = rsp.Posts
	}

	if isNew := r.URL.Query().Get(`new`) == `1`; isNew {
		ty := `markdown`
		if st := r.URL.Query().Get(`type`); st != `` {
			ty = st
		}

		var post *proto.Post
		if notebook {
			category, err := strconv.ParseInt(r.URL.Query().Get(`category`), 10, 32)
			if r.URL.Query().Get(`category`) == `` {
				category, err = 0, nil
			}
			if err != nil || category < 0 {
				utils.HTTPError(w, http.StatusBadRequest)
				return
			}
			post, err = a.svc.CreatePost(r.Context(), &proto.Post{
				Type: `post`, SourceType: `markdown`, Source: models.UntitledSourceMarkdown, Category: int32(category),
			})
			if err != nil {
				utils.HTTPError(w, http.StatusBadRequest)
				return
			}
		} else {
			post = utils.Must1(a.svc.CreateUntitledPost(r.Context(), &proto.CreateUntitledPostRequest{Type: ty})).Post
		}
		args := urlpkg.Values{}
		if pane {
			args.Set(`pane`, `1`)
		}
		args.Set(`id`, fmt.Sprint(post.Id))
		url := a.prefixed(page) + `?` + args.Encode()
		http.Redirect(w, r, url, http.StatusFound)
		return
	}
	if pid, _ := strconv.Atoi(r.URL.Query().Get(`id`)); pid > 0 {
		draft := &proto.PostDraft{}
		var draftErr error
		if !notebook {
			draft, draftErr = a.svc.GetPostDraft(r.Context(), &proto.GetPostDraftRequest{PostId: int32(pid)})
		}
		rsp, err := a.svc.GetPost(r.Context(), &proto.GetPostRequest{
			Id: int32(pid),
			GetPostOptions: &proto.GetPostOptions{
				ContentOptions: co.For(co.Editor),
				WithUserPerms:  true,
			},
		})
		if err != nil {
			utils.HTTPError(w, 404)
			return
		}
		if rsp.UserId != int32(ac.User.ID) || (notebook && rsp.Type != `post` && !(pane && rsp.Type == `tweet`)) {
			utils.HTTPError(w, 403)
			return
		}
		catsRsp, err := a.svc.ListCategories(r.Context(), &proto.ListCategoriesRequest{})
		if err != nil {
			utils.HTTPError(w, 400)
			return
		}
		if draftErr != nil {
			utils.HTTPError(w, http.StatusInternalServerError)
			return
		}
		d := EditorData{
			Notebook:     notebook,
			NotebookPane: pane,
			Notes:        notes,
			Draft:        draft,
			User:         ac.User,
			Post:         rsp,
			Cats:         catsRsp.Categories,
		}
		a.executeTemplate(w, `editor.html`, &d)
		return
	}

	if notebook && r.URL.Query().Get(`id`) == `` {
		if len(notes) > 0 {
			http.Redirect(w, r, a.prefixed(`notes`)+`?id=`+strconv.FormatInt(notes[0].Id, 10), http.StatusFound)
			return
		}
		cats, err := a.svc.ListCategories(r.Context(), &proto.ListCategoriesRequest{})
		if err != nil {
			utils.HTTPError(w, http.StatusInternalServerError)
			return
		}
		a.executeTemplate(w, `editor.html`, &EditorData{
			Notebook: true, User: ac.User, Post: &proto.Post{}, Draft: &proto.PostDraft{}, Cats: cats.Categories,
		})
		return
	}
	utils.HTTPError(w, http.StatusBadRequest)
}
