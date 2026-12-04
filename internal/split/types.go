// Package split plans narrow-printer sheets for one wide vertical-lenticular
// artwork. It preserves source coordinates and the whole-paper lens phase,
// crops seam bleed from the same original raster, and re-checks mounted strips
// directly from the generated split PNG pixels.
package split

// Candidate is one optional integer-pixel cut candidate. X is the cut-line
// coordinate in whole-paper pixels, measured from the original image's left
// edge. Tolerance is the allowed horizontal mounting/cutting deviation in
// integer pixels; the nominal line plus and minus Tolerance must remain in the
// same complete lenticular column.
type Candidate struct {
	ID        string `json:"id,omitempty"`
	X         int    `json:"x"`
	Tolerance int    `json:"tolerance"`
}

// Geometry is the fixed vertical lenticular sheet geometry in whole-paper
// coordinates. Slant must be zero for the vertical-seam split work order.
type Geometry struct {
	DPI      float64 `json:"dpi"`
	LPI      float64 `json:"lpi"`
	Slant    float64 `json:"slant"`
	Phase    float64 `json:"phase"`
	Offset   float64 `json:"offset"`
	Views    int     `json:"views"`
	Observer int     `json:"observer"`
}

// Placement is the measured post-trim horizontal integer offset of one strip
// relative to its nominal whole-paper body origin.
type Placement struct {
	SheetID string `json:"sheet_id"`
	OffsetX int    `json:"offset_x"`
}

// Request is the complete split-and-mount work order input.
type Request struct {
	// Image is the complete original print raster (normally the woven
	// lenticular print) as a PNG byte slice. In JSON this is standard base64.
	Image         []byte      `json:"image"`
	Lens          Geometry    `json:"lens"`
	MaxSheetWidth int         `json:"max_sheet_width"`
	Bleed         int         `json:"bleed"`
	Candidates    []Candidate `json:"candidates"`
	BaseColor     string      `json:"base_color"`
	StackOrder    []string    `json:"stack_order"`
	Placements    []Placement `json:"placements"`
}

// Column describes one complete lenticular column in whole-paper coordinates.
type Column struct {
	Index int     `json:"index"`
	Left  float64 `json:"left"`
	Right float64 `json:"right"`
	Pitch float64 `json:"pitch"`
	Phase float64 `json:"phase"`
}

// CandidateReport explains whether a candidate can own a robust seam column
// and how its bleed changes the outer-sheet width.
type CandidateReport struct {
	Index           int      `json:"index"`
	ID              string   `json:"id,omitempty"`
	X               int      `json:"x"`
	Tolerance       int      `json:"tolerance"`
	SeamValid       bool     `json:"seam_valid"`
	Column          *Column  `json:"column,omitempty"`
	ToleranceLow    int      `json:"tolerance_low"`
	ToleranceHigh   int      `json:"tolerance_high"`
	LowColumn       int      `json:"low_column"`
	HighColumn      int      `json:"high_column"`
	CrossedBoundary *float64 `json:"crossed_boundary,omitempty"`
	CrossingBy      float64  `json:"crossing_by,omitempty"`
	FirstSheetWidth int      `json:"first_sheet_width"`
	FirstSheetFits  bool     `json:"first_sheet_fits"`
	LastSheetWidth  int      `json:"last_sheet_width"`
	LastSheetFits   bool     `json:"last_sheet_fits"`
	Reason          string   `json:"reason,omitempty"`
}

// Cut is a selected candidate and its allowed seam column.
type Cut struct {
	CandidateIndex int    `json:"candidate_index"`
	ID             string `json:"id,omitempty"`
	X              int    `json:"x"`
	Tolerance      int    `json:"tolerance"`
	RangeLow       int    `json:"tolerance_low"`
	RangeHigh      int    `json:"tolerance_high"`
	Column         Column `json:"column"`
}

// Sheet is one print file. Source coordinates are rectangles in the complete
// original. The local cut coordinates identify where the printed file is
// trimmed to obtain the pasted body strip.
type Sheet struct {
	ID                string  `json:"id"`
	Index             int     `json:"index"`
	SourceX           int     `json:"source_x"`
	SourceRight       int     `json:"source_right"`
	SourceWidth       int     `json:"source_width"`
	BodyX             int     `json:"body_x"`
	BodyWidth         int     `json:"body_width"`
	LeftCutLocal      int     `json:"left_cut_local"`
	RightCutLocal     int     `json:"right_cut_local"`
	HasLeftSeam       bool    `json:"has_left_seam"`
	HasRightSeam      bool    `json:"has_right_seam"`
	NominalPlacementX int     `json:"nominal_placement_x"`
	Z                 int     `json:"z"`
	GlobalPhase       float64 `json:"global_phase"`
	SourceLeftPhase   float64 `json:"source_left_phase"`
	BodyLeftPhase     float64 `json:"body_left_phase"`
	File              string  `json:"file,omitempty"`
	PNG               []byte  `json:"png,omitempty"`
}

// GapRect is an unpainted whole-paper interval after actual placements.
type GapRect struct {
	X     int    `json:"x"`
	Width int    `json:"width"`
	Color string `json:"color"`
}

// OverlapRect is an interval where trimmed strips physically overlap.
type OverlapRect struct {
	X            int    `json:"x"`
	Width        int    `json:"width"`
	LowerSheetID string `json:"lower_sheet_id"`
	TopSheetID   string `json:"top_sheet_id"`
	TopZ         int    `json:"top_z"`
}

// SheetPlacementPhase records the effective integer mount offset and the
// resulting phase relation to the fixed whole-paper lenticular sheet.
type SheetPlacementPhase struct {
	SheetID               string  `json:"sheet_id"`
	OffsetX               int     `json:"offset_x"`
	NominalPlacementX     int     `json:"nominal_placement_x"`
	PlacedX               int     `json:"placed_x"`
	PhaseShiftPeriods     float64 `json:"phase_shift_periods"`
	LensPhaseAtPlacedLeft float64 `json:"lens_phase_at_placed_left"`
	SourceBodyPhase       float64 `json:"source_body_phase"`
}

// PlacementResult contains the assembled physical-layer raster and the proof
// seen through the complete lenticular sheet.
type PlacementResult struct {
	Placements   []Placement           `json:"placements"`
	SheetPhases  []SheetPlacementPhase `json:"sheet_phases"`
	AssemblyPNG  []byte                `json:"assembly_png"`
	ProofPNG     []byte                `json:"proof_png"`
	Gaps         []GapRect             `json:"gaps"`
	Overlaps     []OverlapRect         `json:"overlaps"`
	AssemblyFile string                `json:"assembly_file,omitempty"`
	ProofFile    string                `json:"proof_file,omitempty"`
}

// Plan is the selected minimum-sheet cut set and all review metadata.
type Plan struct {
	FullWidth            int               `json:"full_width"`
	FullHeight           int               `json:"full_height"`
	MaxSheetWidth        int               `json:"max_sheet_width"`
	Bleed                int               `json:"bleed"`
	BaseColor            string            `json:"base_color"`
	PaperRGB             [3]uint8          `json:"paper_rgb"`
	Pitch                float64           `json:"pitch"`
	LensPhase            float64           `json:"lens_phase"`
	TieBreak             string            `json:"tie_break"`
	SelectedIndices      []int             `json:"selected_candidate_indices"`
	Selected             []Cut             `json:"selected_cuts"`
	SheetCount           int               `json:"sheet_count"`
	Sheets               []Sheet           `json:"sheets"`
	Candidates           []CandidateReport `json:"candidates"`
	StackOrder           []string          `json:"stack_order"`
	OptimalSequenceCount int               `json:"optimal_sequence_count,omitempty"`
}

// Report is the API result.
type Report struct {
	Plan     Plan            `json:"plan"`
	Assembly PlacementResult `json:"assembly"`
}

// WorkOrderSheet is the file-oriented review record; PNG bytes are written as
// separate split files rather than embedded in the work order.
type WorkOrderSheet struct {
	Sheet
	File string `json:"file"`
}

// WorkOrder is the handoff document for the print team.
type WorkOrder struct {
	Plan
	Sheets []WorkOrderSheet `json:"sheets"`
}
