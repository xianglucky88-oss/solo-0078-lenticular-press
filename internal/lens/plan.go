package lens

import (
	"fmt"
	"math"
	"strings"
)

// BandView 是固定视序下一个视图的排版要求：本身相位范围、
// 每条测量行至少占有的全像素数、观察窗内成品贡献下限。
type BandView struct {
	Name    string  `json:"name"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
	Full    int     `json:"full"`
	Contrib float64 `json:"contrib"`
}

// Bound 是相邻视图之间的一道边界：首选位置与工单允许选择的候选。
type Bound struct {
	Prefer     float64   `json:"prefer"`
	Candidates []float64 `json:"candidates"`
}

// BandOrder 是一柱之内视带排版的工单。视序固定，边界只可从候选中选。
type BandOrder struct {
	DPI    float64    `json:"dpi"`
	LPI    float64    `json:"lpi"`
	Slant  float64    `json:"slant"`
	Phase  float64    `json:"phase"`
	Views  []BandView `json:"views"`
	Bounds []Bound    `json:"bounds"`
	Rows   []int      `json:"rows"`
}

// RowView 是一个视图在一条测量行上的实测结果。
type RowView struct {
	Name    string  `json:"name"`
	Full    int     `json:"full"`
	Contrib float64 `json:"contrib"`
	Pass    bool    `json:"pass"`
}

// RowCheck 是一条测量行上各视图的实测结果。
type RowCheck struct {
	Row   int       `json:"row"`
	Views []RowView `json:"views"`
}

// Conflict 指出导致无法排版的视带与测量行。
type Conflict struct {
	View string `json:"view"`
	Rows []int  `json:"rows"`
}

// BandResult 是排版结果。不可排时保留旧样（首选边界）并给出冲突。
type BandResult struct {
	OK        bool       `json:"ok"`
	Moved     float64    `json:"moved"`
	Bounds    []float64  `json:"bounds"`
	Rows      []RowCheck `json:"rows"`
	Conflicts []Conflict `json:"conflicts,omitempty"`
}

const (
	maxBandViews    = 8
	maxCandidates   = 16
	maxCombinations = 4096
	maxBandRows     = 32
)

// edgePair 是一个视图左右两沿在其候选列表中的下标。
type edgePair struct{ li, ri int }

func validateOrder(in BandOrder) error {
	if len(in.Views) < 2 || len(in.Views) > maxBandViews {
		return fmt.Errorf("需提供 2 至 %d 张视图", maxBandViews)
	}
	if in.DPI < 72 || in.DPI > 2400 || in.LPI < 5 || in.LPI > 240 || in.DPI/in.LPI < 2 || in.DPI/in.LPI > 80 {
		return fmt.Errorf("打印分辨率需为 72–2400 DPI，柱镜 5–240 LPI，每柱需占 2–80 像素")
	}
	if in.Slant < -45 || in.Slant > 45 || in.Phase < -1 || in.Phase > 1 {
		return fmt.Errorf("斜角或对位相位超出范围")
	}
	if len(in.Bounds) != len(in.Views)-1 {
		return fmt.Errorf("边界数应为视图数减一")
	}
	if len(in.Rows) < 1 || len(in.Rows) > maxBandRows {
		return fmt.Errorf("测量行需为 1–%d 条", maxBandRows)
	}
	names := map[string]bool{}
	for _, view := range in.Views {
		name := strings.TrimSpace(view.Name)
		if name == "" || len(name) > 96 || names[name] {
			return fmt.Errorf("各视图名称须非空且唯一")
		}
		names[name] = true
		if view.Low < 0 || view.High > 1 || view.Low >= view.High {
			return fmt.Errorf("视图 %s 的相位范围无效", view.Name)
		}
		if view.Full < 0 || view.Full > 80 {
			return fmt.Errorf("视图 %s 的全像素要求超出范围", view.Name)
		}
		if view.Contrib < 0 || view.Contrib > 1 {
			return fmt.Errorf("视图 %s 的贡献要求超出范围", view.Name)
		}
	}
	if in.Views[0].Low > 1e-9 || in.Views[len(in.Views)-1].High < 1-1e-9 {
		return fmt.Errorf("首末视图的相位范围应覆盖柱界")
	}
	prev := 0.0
	combos := 1
	for j, bound := range in.Bounds {
		if bound.Prefer <= prev || bound.Prefer >= 1 {
			return fmt.Errorf("首选边界须在柱内按视序递增")
		}
		prev = bound.Prefer
		if bound.Prefer > in.Views[j].High+1e-9 || bound.Prefer < in.Views[j+1].Low-1e-9 {
			return fmt.Errorf("首选边界越过视图 %s 或 %s 的相位范围", in.Views[j].Name, in.Views[j+1].Name)
		}
		if len(bound.Candidates) < 1 || len(bound.Candidates) > maxCandidates {
			return fmt.Errorf("每条边界需给 1–%d 个候选", maxCandidates)
		}
		for _, c := range bound.Candidates {
			if c < 0 || c > 1 {
				return fmt.Errorf("边界候选须在柱内")
			}
		}
		combos *= len(bound.Candidates)
		if combos > maxCombinations {
			return fmt.Errorf("边界候选组合超过 %d", maxCombinations)
		}
	}
	for i, view := range in.Views {
		lo, hi := 0.0, 1.0
		if i > 0 {
			lo = in.Bounds[i-1].Prefer
		}
		if i < len(in.Views)-1 {
			hi = in.Bounds[i].Prefer
		}
		if lo < view.Low-1e-9 || hi > view.High+1e-9 {
			return fmt.Errorf("视图 %s 的首选条带越出其相位范围", view.Name)
		}
	}
	for _, y := range in.Rows {
		if y < 0 || y > 65535 {
			return fmt.Errorf("测量行超出范围")
		}
	}
	return nil
}

// Plan 在一柱之内为各视图选择边界：所有测量行共同满足时取移动总量
// 最小者，持平依输入边界次序；无可排组合时保留旧样并指出冲突。
func Plan(in BandOrder) (BandResult, error) {
	if e := validateOrder(in); e != nil {
		return BandResult{}, e
	}
	n := len(in.Views)
	m := n - 1
	grid := physical(Input{DPI: in.DPI, LPI: in.LPI, Slant: in.Slant, Phase: in.Phase, Views: make([]View, n)})
	span := int(math.Round(1 / grid.ax)) // 测量行沿行方向取一个完整相位周期（一柱）的像素数

	// 观察窗由首选边界决定，展陈观察几何固定，不随排版移动。
	pref := make([]float64, n+1)
	pref[n] = 1
	for j, bound := range in.Bounds {
		pref[j+1] = bound.Prefer
	}
	window := make([][][]float64, len(in.Rows))
	for r, y := range in.Rows {
		window[r] = make([][]float64, n)
		for i := range in.Views {
			window[r][i] = make([]float64, span)
			for x := 0; x < span; x++ {
				window[r][i][x] = bandWeight(grid, x, y, pref[i], pref[i+1])
			}
		}
	}

	// 视图 i 的左沿是边界 i-1，右沿是边界 i，柱界固定于 0 与 1。
	lefts := make([][]float64, n)
	rights := make([][]float64, n)
	for i := range in.Views {
		lefts[i] = []float64{0}
		if i > 0 {
			lefts[i] = in.Bounds[i-1].Candidates
		}
		rights[i] = []float64{1}
		if i < m {
			rights[i] = in.Bounds[i].Candidates
		}
	}
	// 每个 (左沿, 右沿) 候选对：先剔除越过本身相位范围或挤占邻带的，
	// 再按实际 DPI 在每条测量行上核验全像素数与观察窗内成品贡献。
	valid := make([]map[edgePair]bool, n)
	pass := make([]map[edgePair]uint64, n)
	fullMask := uint64(1)<<uint(len(in.Rows)) - 1
	for i, view := range in.Views {
		valid[i] = map[edgePair]bool{}
		pass[i] = map[edgePair]uint64{}
		for li, lo := range lefts[i] {
			for ri, hi := range rights[i] {
				if lo > hi+1e-12 || lo < view.Low-1e-9 || hi > view.High+1e-9 {
					continue
				}
				p := edgePair{li, ri}
				valid[i][p] = true
				var mask uint64
				for r, y := range in.Rows {
					full, contrib := measureView(grid, span, y, lo, hi, window[r][i])
					if full >= view.Full && contrib+1e-9 >= view.Contrib {
						mask |= 1 << uint(r)
					}
				}
				pass[i][p] = mask
			}
		}
	}

	// 枚举候选组合，按输入边界次序字典序前进；以严格更小移动总量
	// 替换最优解，故持平时保留字典序最先（即输入边界次序最先）者。
	idx := make([]int, m)
	total := 1
	for _, bound := range in.Bounds {
		total *= len(bound.Candidates)
	}
	pairOf := func(combo []int, i int) edgePair {
		p := edgePair{}
		if i > 0 {
			p.li = combo[i-1]
		}
		if i < m {
			p.ri = combo[i]
		}
		return p
	}
	best := -1
	bestCost := 0.0
	var validCombos [][]int
	for combo := 0; combo < total; combo++ {
		ok := true
		for i := 0; i < n && ok; i++ {
			if !valid[i][pairOf(idx, i)] {
				ok = false
			}
		}
		if ok {
			validCombos = append(validCombos, append([]int(nil), idx...))
			feasible := true
			for i := 0; i < n; i++ {
				if pass[i][pairOf(idx, i)] != fullMask {
					feasible = false
					break
				}
			}
			if feasible {
				cost := 0.0
				for j := 0; j < m; j++ {
					cost += math.Abs(in.Bounds[j].Candidates[idx[j]] - in.Bounds[j].Prefer)
				}
				if best < 0 || cost < bestCost-1e-12 {
					best, bestCost = combo, cost
				}
			}
		}
		for j := m - 1; j >= 0; j-- {
			idx[j]++
			if idx[j] < len(in.Bounds[j].Candidates) {
				break
			}
			idx[j] = 0
		}
	}

	edges := pref
	var out BandResult
	if best >= 0 {
		chosen := decodeCombo(in, best)
		out.OK = true
		out.Moved = bestCost
		out.Bounds = chosen
		edges = make([]float64, n+1)
		edges[n] = 1
		copy(edges[1:], chosen)
	} else {
		// 保留旧样：边界维持首选，并指出导致无法排版的视带与测量行。
		out.Bounds = append([]float64(nil), pref[1:n]...)
		out.Conflicts = orderConflicts(in, valid, pass, validCombos, fullMask)
	}
	out.Rows = diagnose(grid, span, in, edges, window)
	return out, nil
}

func decodeCombo(in BandOrder, combo int) []float64 {
	chosen := make([]float64, len(in.Bounds))
	for j := len(in.Bounds) - 1; j >= 0; j-- {
		chosen[j] = in.Bounds[j].Candidates[combo%len(in.Bounds[j].Candidates)]
		combo /= len(in.Bounds[j].Candidates)
	}
	return chosen
}

// orderConflicts 在无可排组合时给出最小冲突核：按输入次序逐条删除
// 要求，删后仍不可排则删去，剩下的视带与测量行即导致无法排版者。
func orderConflicts(in BandOrder, valid []map[edgePair]bool, pass []map[edgePair]uint64, validCombos [][]int, fullMask uint64) []Conflict {
	n := len(in.Views)
	m := n - 1
	pairOf := func(combo []int, i int) edgePair {
		p := edgePair{}
		if i > 0 {
			p.li = combo[i-1]
		}
		if i < m {
			p.ri = combo[i]
		}
		return p
	}
	if len(validCombos) == 0 {
		// 相位范围与邻带次序本身无法同时满足，给出最小视带冲突核。
		keep := make([]bool, n)
		for i := range keep {
			keep[i] = true
		}
		for i := 0; i < n; i++ {
			keep[i] = false
			if structFeasible(in, valid, keep) {
				keep[i] = true
			}
		}
		var out []Conflict
		for i := 0; i < n; i++ {
			if keep[i] {
				out = append(out, Conflict{View: in.Views[i].Name, Rows: append([]int(nil), in.Rows...)})
			}
		}
		return out
	}
	need := make([]uint64, n)
	for i := range need {
		need[i] = fullMask
	}
	feasible := func() bool {
		for _, combo := range validCombos {
			ok := true
			for i := 0; i < n; i++ {
				if pass[i][pairOf(combo, i)]&need[i] != need[i] {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
		return false
	}
	for i := 0; i < n; i++ {
		for r := 0; r < len(in.Rows); r++ {
			bit := uint64(1) << uint(r)
			need[i] &^= bit
			if feasible() {
				need[i] |= bit
			}
		}
	}
	var out []Conflict
	for i := 0; i < n; i++ {
		if need[i] == 0 {
			continue
		}
		c := Conflict{View: in.Views[i].Name}
		for r := 0; r < len(in.Rows); r++ {
			if need[i]&(uint64(1)<<uint(r)) != 0 {
				c.Rows = append(c.Rows, in.Rows[r])
			}
		}
		out = append(out, c)
	}
	return out
}

// structFeasible 报告是否存在候选组合使 keep 中各视图的沿对都合法。
func structFeasible(in BandOrder, valid []map[edgePair]bool, keep []bool) bool {
	n := len(in.Views)
	m := n - 1
	idx := make([]int, m)
	total := 1
	for _, bound := range in.Bounds {
		total *= len(bound.Candidates)
	}
	for combo := 0; combo < total; combo++ {
		ok := true
		for i := 0; i < n && ok; i++ {
			if !keep[i] {
				continue
			}
			p := edgePair{}
			if i > 0 {
				p.li = idx[i-1]
			}
			if i < m {
				p.ri = idx[i]
			}
			if !valid[i][p] {
				ok = false
			}
		}
		if ok {
			return true
		}
		for j := m - 1; j >= 0; j-- {
			idx[j]++
			if idx[j] < len(in.Bounds[j].Candidates) {
				break
			}
			idx[j] = 0
		}
	}
	return false
}

// measureView 实测视图条带 [lo, hi) 在一柱像素上的全像素数与观察窗内成品贡献。
func measureView(grid lattice, span, y int, lo, hi float64, window []float64) (int, float64) {
	full := 0
	num, den := 0.0, 0.0
	for x := 0; x < span; x++ {
		w := bandWeight(grid, x, y, lo, hi)
		if w >= 1-1e-9 {
			full++
		}
		num += w * window[x]
		den += window[x]
	}
	if den <= 1e-12 {
		return full, 0
	}
	return full, num / den
}

func diagnose(grid lattice, span int, in BandOrder, edges []float64, window [][][]float64) []RowCheck {
	out := make([]RowCheck, len(in.Rows))
	for r, y := range in.Rows {
		row := RowCheck{Row: y}
		for i, view := range in.Views {
			full, contrib := measureView(grid, span, y, edges[i], edges[i+1], window[r][i])
			row.Views = append(row.Views, RowView{
				Name:    view.Name,
				Full:    full,
				Contrib: contrib,
				Pass:    full >= view.Full && contrib+1e-9 >= view.Contrib,
			})
		}
		out[r] = row
	}
	return out
}
