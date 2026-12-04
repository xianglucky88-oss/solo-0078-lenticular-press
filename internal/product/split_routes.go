package product

import (
	"net/http"

	"local/lenticular-press/internal/split"
	"local/lenticular-press/internal/webkit"
)

func splitWork(w http.ResponseWriter, r *http.Request) {
	var in split.Request
	if e := webkit.Decode(r, &in); e != nil {
		webkit.Problem(w, 400, e)
		return
	}
	out, e := split.Process(r.Context(), in)
	if e != nil {
		webkit.Problem(w, 422, e)
		return
	}
	webkit.JSON(w, 200, out)
}
