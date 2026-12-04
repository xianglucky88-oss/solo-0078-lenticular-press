package webkit

import (
	"net/http"

	"local/lenticular-press/web"
)

type Routes struct {
	Path      string
	BodyLimit int64
	Sample    func() any
	Work      http.HandlerFunc
	Checks    map[string]Check

	SplitPath      string
	SplitBodyLimit int64
	SplitSample    func() any
	SplitWork      http.HandlerFunc
}

func makeHandler(routes Routes) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web.Assets))
	mux.HandleFunc("GET "+routes.Path+"/sample", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, routes.Sample())
	})
	mux.HandleFunc("POST "+routes.Path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, routes.BodyLimit)
		routes.Work(w, r)
	})
	if routes.SplitPath != "" {
		mux.HandleFunc("GET "+routes.SplitPath+"/sample", func(w http.ResponseWriter, r *http.Request) {
			JSON(w, http.StatusOK, routes.SplitSample())
		})
		mux.HandleFunc("POST "+routes.SplitPath, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, routes.SplitBodyLimit)
			routes.SplitWork(w, r)
		})
	}
	return securityHeaders(mux)
}
