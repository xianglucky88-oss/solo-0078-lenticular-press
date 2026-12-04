package product

import (
	"local/lenticular-press/internal/diagnosis"
	"local/lenticular-press/internal/webkit"
	"net/http"
)

const diagnosisEndpoint = "/api/lenticular-press/trial-diagnosis"

// DiagnosisRoutes 挂出只针对平直竖柱的试印诊断工单。
func DiagnosisRoutes() webkit.Routes {
	return webkit.Routes{
		Path:      diagnosisEndpoint,
		BodyLimit: 1 << 20,
		Sample:    func() any { return diagnosisSample() },
		Work: func(w http.ResponseWriter, r *http.Request) {
			var in diagnosis.Input
			if e := webkit.Decode(r, &in); e != nil {
				webkit.Problem(w, 400, e)
				return
			}
			out, e := diagnosis.Diagnose(in)
			if e != nil {
				webkit.Problem(w, 422, e)
				return
			}
			webkit.JSON(w, 200, out)
		},
		Checks: diagnosisChecks(),
	}
}
