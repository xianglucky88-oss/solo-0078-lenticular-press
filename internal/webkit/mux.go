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
}

// Multi 组合多组路由，检查名在全局必须唯一。
func Multi(groups ...Routes) ([]Routes, map[string]Check) {
	checks := map[string]Check{}
	for _, group := range groups {
		for name, check := range group.Checks {
			checks[name] = check
		}
	}
	return groups, checks
}

func makeHandler(routes []Routes) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web.Assets))
	for _, routes := range routes {
		routes := routes
		mux.HandleFunc("GET "+routes.Path+"/sample", func(w http.ResponseWriter, r *http.Request) {
			JSON(w, http.StatusOK, routes.Sample())
		})
		mux.HandleFunc("POST "+routes.Path, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, routes.BodyLimit)
			routes.Work(w, r)
		})
	}
	return securityHeaders(mux)
}
