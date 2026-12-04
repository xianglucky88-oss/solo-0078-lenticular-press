package middle

import "testing"

func TestDefaultPillarVerificationOrder(t *testing.T) {
	order, err := DefaultOrder()
	if err != nil {
		t.Fatal(err)
	}
	report, err := Verify(order)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Pass {
		for _, check := range report.Checks {
			if !check.OK {
				t.Errorf("check %s failed: %s", check.Name, check.Detail)
			}
		}
	}
	if report.MaxCoverageConservationErr > 1e-12 {
		t.Fatalf("coverage not conserved: %g", report.MaxCoverageConservationErr)
	}
}
