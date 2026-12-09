package music

import (
	"io/fs"
	"net/http"

	"github.com/movsb/taoblog/modules/version"
	"github.com/movsb/taoblog/theme/modules/sass"
)

func browserHandler(root fs.FS, directory string) http.Handler {
	var files fs.FS = assets
	if version.DevMode() {
		files = root
		sass.WatchDefaultAsync(directory)
	}
	// Only these browser files are public; rendering libraries stay private.
	mux := http.NewServeMux()
	fileServer := http.FileServer(http.FS(files))
	mux.Handle("GET /script.js", fileServer)
	mux.Handle("GET /style.css", fileServer)
	mux.HandleFunc("/", http.NotFound)
	return mux
}
