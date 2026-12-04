package product

import (
	"local/lenticular-press/internal/lens"
	"local/lenticular-press/internal/webkit"
	"net/http"
)

const endpoint = "/api/lenticular-press"

func Routes() []webkit.Routes {
	return []webkit.Routes{pressRoute(), bandsRoute()}
}
func pressRoute() webkit.Routes {
	return webkit.Routes{Path: endpoint, BodyLimit: 20 << 20, Sample: func() any { return sample() }, Work: work, Checks: checks()}
}
func work(w http.ResponseWriter, r *http.Request) {
	var in lens.Input
	if e := webkit.Decode(r, &in); e != nil {
		webkit.Problem(w, 400, e)
		return
	}
	out, e := lens.Process(r.Context(), in)
	if e != nil {
		webkit.Problem(w, 422, e)
		return
	}
	webkit.JSON(w, 200, out)
}
