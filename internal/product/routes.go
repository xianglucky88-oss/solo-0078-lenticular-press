package product

import (
	"local/lenticular-press/internal/calib"
	"local/lenticular-press/internal/lens"
	"local/lenticular-press/internal/webkit"
	"net/http"
)

const endpoint = "/api/lenticular-press"

func Routes() webkit.Routes {
	checks := checks()
	for name, check := range calibrationChecks() {
		checks[name] = check
	}
	return webkit.Routes{
		Path:              endpoint,
		BodyLimit:         64 << 20,
		Sample:            func() any { return sample() },
		Work:              work,
		Checks:            checks,
		Calibrate:         calibrate,
		CalibrationSample: func() any { return calib.SampleRequest() },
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
