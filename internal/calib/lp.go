package calib

import "math"

// lpRow 表示线性不等式 a·x <= b，变量 x 非负。
type lpRow struct {
	a []float64
	b float64
}

const (
	lpOptimal = iota
	lpInfeasible
	lpUnbounded
)

// solveMin 求 min c·x，约束为 rows（a·x<=b）与 x>=0。
// 返回最优解 x、最优值 min c·x 与状态。小规模（分段数 ≤ 12、约束数十条）
// 使用带 Bland 规则的两阶段单纯形，确定性且无外部依赖。
func solveMin(c []float64, rows []lpRow) ([]float64, float64, int) {
	n := len(c)
	m := len(rows)
	if n == 0 {
		return []float64{}, 0, lpOptimal
	}

	// 统计列：n 个原始变量；每个约束一行，b>=0 加松弛列，
	// b<0 翻转为 >= 后加剩余列与人工列。
	extra := 0
	artificial := make([]bool, m) // 该行是否含人工列
	surplusCol := make([]int, m)
	slackCol := make([]int, m)
	artCol := make([]int, m)
	for i := range rows {
		surplusCol[i] = -1
		slackCol[i] = -1
		artCol[i] = -1
		if rows[i].b >= 0 {
			slackCol[i] = n + extra
			extra++
		} else {
			surplusCol[i] = n + extra
			extra++
			artCol[i] = n + extra
			extra++
			artificial[i] = true
		}
	}
	rhs := n + extra
	cols := rhs + 1
	objRow := m
	t := make([][]float64, m+1)
	for i := range t {
		t[i] = make([]float64, cols)
	}
	basis := make([]int, m)

	for i, r := range rows {
		for j := 0; j < n; j++ {
			if r.b >= 0 {
				t[i][j] = r.a[j]
			} else {
				t[i][j] = -r.a[j] // 整行翻转
			}
		}
		if r.b >= 0 {
			t[i][slackCol[i]] = 1
			t[i][rhs] = r.b
			basis[i] = slackCol[i]
		} else {
			t[i][surplusCol[i]] = -1
			t[i][artCol[i]] = 1
			t[i][rhs] = -r.b
			basis[i] = artCol[i]
		}
	}

	// ---- 第一阶段：最大化 -Σ人工变量（等价最小化 Σ人工）----
	for i := range rows {
		if artificial[i] {
			t[objRow][artCol[i]] = 1 // 最大目标 -Σz 的目标行初值为 -cObj = +1
		}
	}
	canonicalizeObjective(t, basis, objRow, m)
	if status := simplex(t, basis, objRow, rhs, m); status != lpOptimal {
		return nil, 0, status
	}
	phase1RHS := t[objRow][rhs] // 约定下为 max(-Σz)
	if phase1RHS < -1e-7 {
		return nil, 0, lpInfeasible
	}

	// 若有人工变量仍在基中（退化解），尝试用非人工列换出。
	for i := 0; i < m; i++ {
		if artCol[i] >= 0 && basis[i] == artCol[i] {
			pivoted := false
			for j := 0; j < rhs; j++ {
				if isArtColumn(j, artCol, m) {
					continue
				}
				if math.Abs(t[i][j]) > 1e-9 {
					pivot(t, i, j, objRow)
					basis[i] = j
					pivoted = true
					break
				}
			}
			if !pivoted && math.Abs(t[i][rhs]) > 1e-7 {
				return nil, 0, lpInfeasible
			}
		}
	}

	// 删除人工列（保留列位置但不再进入；将其系数清零并从候选进入列排除）。
	artSet := map[int]bool{}
	for i := range rows {
		if artCol[i] >= 0 {
			artSet[artCol[i]] = true
			for r := 0; r <= m; r++ {
				t[r][artCol[i]] = 0
			}
		}
	}

	// ---- 第二阶段：最小化 c·x = 最大化 (-c)·x；目标行初值为 +c ----
	for j := 0; j < cols; j++ {
		t[objRow][j] = 0
	}
	t[objRow][rhs] = 0
	for j := 0; j < n; j++ {
		t[objRow][j] = c[j]
	}
	canonicalizeObjective(t, basis, objRow, m)
	if status := simplexBland(t, basis, objRow, rhs, m, artSet); status != lpOptimal {
		return nil, 0, status
	}

	x := extractX(t, basis, n, m, rhs)
	minVal := -t[objRow][rhs] // 目标行 RHS 为 max(-c·x)
	return x, minVal, lpOptimal
}

func isArtColumn(col int, artCol []int, m int) bool {
	for i := 0; i < m; i++ {
		if artCol[i] == col {
			return true
		}
	}
	return false
}

// canonicalizeObjective 消去目标行在当前基列上的系数，使基变量在目标行中为 0。
func canonicalizeObjective(t [][]float64, basis []int, objRow, m int) {
	for i := 0; i < m; i++ {
		bc := basis[i]
		f := t[objRow][bc]
		if math.Abs(f) > 1e-15 {
			for j := 0; j < len(t[objRow]); j++ {
				t[objRow][j] -= f * t[i][j]
			}
		}
	}
}

func pivot(t [][]float64, leave, enter, objRow int) {
	cols := len(t[0])
	piv := t[leave][enter]
	for j := 0; j < cols; j++ {
		t[leave][j] /= piv
	}
	for r := 0; r < len(t); r++ {
		if r == leave {
			continue
		}
		f := t[r][enter]
		if math.Abs(f) < 1e-15 {
			t[r][enter] = 0
			continue
		}
		for j := 0; j < cols; j++ {
			t[r][j] -= f * t[leave][j]
		}
	}
}

// simplex 第一阶段使用（人工列存在时规则相同，Bland 保证不循环）。
func simplex(t [][]float64, basis []int, objRow, rhs, m int) int {
	return simplexBland(t, basis, objRow, rhs, m, nil)
}

func simplexBland(t [][]float64, basis []int, objRow, rhs, m int, excluded map[int]bool) int {
	for iter := 0; iter < 20000; iter++ {
		enter := -1
		for j := 0; j < rhs; j++ {
			if excluded != nil && excluded[j] {
				continue
			}
			if t[objRow][j] < -1e-9 { // Bland：取最小下标
				enter = j
				break
			}
		}
		if enter < 0 {
			return lpOptimal
		}
		leave := -1
		bestRatio := math.Inf(1)
		for i := 0; i < m; i++ {
			if t[i][enter] > 1e-9 {
				ratio := t[i][rhs] / t[i][enter]
				if ratio < -1e-9 {
					continue
				}
				if ratio < bestRatio-1e-12 {
					bestRatio = ratio
					leave = i
				} else if math.Abs(ratio-bestRatio) <= 1e-12 && (leave < 0 || i < leave) {
					leave = i
				}
			}
		}
		if leave < 0 {
			return lpUnbounded
		}
		pivot(t, leave, enter, objRow)
		basis[leave] = enter
	}
	return lpUnbounded
}

func extractX(t [][]float64, basis []int, n, m, rhs int) []float64 {
	x := make([]float64, n)
	for j := 0; j < n; j++ {
		// 若原始列是某行的单位基列，则取该行 RHS；否则为非基变量 0。
		unitRow := -1
		ones := 0
		for i := 0; i < m; i++ {
			v := t[i][j]
			if math.Abs(v-1) < 1e-7 {
				ones++
				unitRow = i
			} else if math.Abs(v) > 1e-7 {
				unitRow = -1
				break
			}
		}
		if ones == 1 && unitRow >= 0 {
			x[j] = t[unitRow][rhs]
		}
	}
	for j := range x {
		if math.Abs(x[j]) < 1e-12 {
			x[j] = 0
		}
		if x[j] < 0 && x[j] > -1e-9 {
			x[j] = 0
		}
	}
	return x
}

// linearRange 返回线性目标 c·x 在 rows 可行域上的 [min,max]。
func linearRange(c []float64, rows []lpRow) (lo, hi float64, ok bool) {
	_, minVal, status := solveMin(c, rows)
	if status != lpOptimal {
		return 0, 0, false
	}
	neg := make([]float64, len(c))
	for i := range c {
		neg[i] = -c[i]
	}
	_, negMax, status := solveMin(neg, rows)
	if status != lpOptimal {
		return 0, 0, false
	}
	return minVal, -negMax, true
}

// ratioRange 返回分式线性目标 (num·x)/(den·x) 在 rows 可行域上的
// [min,max]，要求可行域内分母恒正。使用 Charnes–Cooper 变换：
// y = x/(den·x)，s = 1/(den·x)，则 den·y = 1，A·y - b·s <= 0，
// 目标变为 num·y 的线性极值。
func ratioRange(num, den []float64, rows []lpRow) (lo, hi float64, ok bool) {
	n := len(num)
	cc := make([]lpRow, 0, len(rows)+2+n)
	for _, r := range rows {
		row := make([]float64, n+1)
		copy(row, r.a)
		row[n] = -r.b
		cc = append(cc, lpRow{a: row, b: 0})
	}
	eq := make([]float64, n+1)
	copy(eq, den)
	cc = append(cc, lpRow{a: eq, b: 1})
	negEq := make([]float64, n+1)
	for j := 0; j < n; j++ {
		negEq[j] = -den[j]
	}
	cc = append(cc, lpRow{a: negEq, b: -1})

	obj := make([]float64, n+1)
	copy(obj, num)
	_, minVal, status := solveMin(obj, cc)
	if status != lpOptimal {
		return 0, 0, false
	}
	negObj := make([]float64, n+1)
	for j := range obj {
		negObj[j] = -obj[j]
	}
	_, negMax, status := solveMin(negObj, cc)
	if status != lpOptimal {
		return 0, 0, false
	}
	return minVal, -negMax, true
}

// feasiblePoint 返回可行域内的一个响应（零目标单纯形的基解），用于渲染
// 代表性校样；调用方应已知可行。
func feasiblePoint(n int, rows []lpRow) ([]float64, bool) {
	c := make([]float64, n)
	x, _, status := solveMin(c, rows)
	return x, status == lpOptimal
}
