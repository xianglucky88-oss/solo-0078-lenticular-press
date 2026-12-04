package webkit

import (
	"net/http"

	"local/lenticular-press/web"
)

type Routes struct {
	Path              string
	BodyLimit         int64
	Sample            func() any
	Work              http.HandlerFunc
	Checks            map[string]Check
	Calibrate         http.HandlerFunc
	CalibrationSample func() any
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
	if routes.Calibrate != nil {
		mux.HandleFunc("POST "+routes.Path+"/calibrate", func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, routes.BodyLimit)
			routes.Calibrate(w, r)
		})
	}
	if routes.CalibrationSample != nil {
		mux.HandleFunc("GET "+routes.Path+"/calibration-sample", func(w http.ResponseWriter, r *http.Request) {
			JSON(w, http.StatusOK, routes.CalibrationSample())
		})
	}
	return securityHeaders(mux)
}
