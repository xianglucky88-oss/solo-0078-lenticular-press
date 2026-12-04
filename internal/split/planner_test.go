package split

import (
	"context"
	"testing"
)

func TestChooseMinimumTieByLeftToRightCandidateIndex(t *testing.T) {
	req := Request{
		MaxSheetWidth: 100,
		Bleed:         5,
		Lens:          Geometry{DPI: 600, LPI: 100, Slant: 0, Phase: 0, Views: 2, Observer: 0},
		Candidates: []Candidate{
			{ID: "A", X: 40, Tolerance: 0},
			{ID: "B", X: 50, Tolerance: 0},
			{ID: "C", X: 120, Tolerance: 0},
			{ID: "D", X: 130, Tolerance: 0},
		},
	}
	plan, err := BuildPlan(200, 32, req)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := plan.SelectedIndices, []int{0, 2}; !equalInts(got, want) {
		t.Fatalf("tie winner = %v, want %v", got, want)
	}
	if got := []int{plan.Sheets[0].SourceWidth, plan.Sheets[1].SourceWidth, plan.Sheets[2].SourceWidth}; !equalInts(got, []int{45, 90, 85}) {
		t.Fatalf("sheet widths = %v, want [45 90 85]", got)
	}
}

func TestCandidateJustCrossesNonIntegerColumnEdge(t *testing.T) {
	rep := seamCheck(DemoCandidates[1], DemoWidth, DemoBleed, DemoRequest().Lens)
	if rep.SeamValid {
		t.Fatal("C1 must be invalid")
	}
	if rep.CrossedBoundary == nil || rep.CrossingBy <= 0.02 || rep.CrossingBy >= 0.05 {
		t.Fatalf("unexpected crossing report: %+v", rep)
	}
}

func TestDemoScenarioAssertions(t *testing.T) {
	run, err := RunDemo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Gap.Assembly.Gaps) != 1 || len(run.Overlap.Assembly.Overlaps) != 1 {
		t.Fatalf("missing placement diagnostics: gap=%+v overlap=%+v", run.Gap.Assembly.Gaps, run.Overlap.Assembly.Overlaps)
	}
}
