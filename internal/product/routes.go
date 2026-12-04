package product

import (
	"net/http"

	"local/lenticular-press/internal/lens"
	"local/lenticular-press/internal/split"
	"local/lenticular-press/internal/webkit"
)

const endpoint = "/api/lenticular-press"
const splitEndpoint = "/api/lenticular-press/split"

func Routes() webkit.Routes {
	return webkit.Routes{
		Path:           endpoint,
		BodyLimit:      20 << 20,
		Sample:         func() any { return sample() },
		Work:           work,
		Checks:         checks(),
		SplitPath:      splitEndpoint,
		SplitBodyLimit: 64 << 20,
		SplitSample:    func() any { return split.DemoRequest() },
		SplitWork:      splitWork,
	}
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
