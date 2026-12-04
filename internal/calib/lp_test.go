package calib

import (
	"math"
	"math/rand"
	"testing"
)

func approx(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// 暴力枚举 n 个活动约束交点求多面体顶点，作为单纯形的独立参照。
func bruteMinMax(c []float64, rows []lpRow, n int) (lo, hi float64, ok bool) {
	type cons struct {
		a []float64
		b float64
	}
	all := make([]cons, 0, len(rows)+n)
	for _, r := range rows {
		all = append(all, cons{r.a, r.b})
	}
	for j := 0; j < n; j++ {
		neg := make([]float64, n)
		neg[j] = -1
		all = append(all, cons{neg, 0}) // x_j >= 0
	}
	bestLo, bestHi := math.Inf(1), math.Inf(-1)
	found := false
	var choose func(start, depth int, picked []int)
	solve := func(picked []int) {
		// 解 n×n 线性方程组 A x = b（高斯消元）。
		A := make([][]float64, n)
		bv := make([]float64, n)
		for i, idx := range picked {
			A[i] = append([]float64(nil), all[idx].a...)
			bv[i] = all[idx].b
		}
		for col := 0; col < n; col++ {
			piv := col
			for r := col + 1; r < n; r++ {
				if math.Abs(A[r][col]) > math.Abs(A[piv][col]) {
					piv = r
				}
			}
			if math.Abs(A[piv][col]) < 1e-12 {
				return
			}
			A[col], A[piv] = A[piv], A[col]
			bv[col], bv[piv] = bv[piv], bv[col]
			d := A[col][col]
			for j := col; j < n; j++ {
				A[col][j] /= d
			}
			bv[col] /= d
			for r := 0; r < n; r++ {
				if r == col {
					continue
				}
				f := A[r][col]
				for j := col; j < n; j++ {
					A[r][j] -= f * A[col][j]
				}
				bv[r] -= f * bv[col]
			}
		}
		x := bv
		for _, cn := range all {
			s := 0.0
			for j := 0; j < n; j++ {
				s += cn.a[j] * x[j]
			}
			if s > cn.b+1e-7 {
				return
			}
		}
		v := 0.0
		for j := 0; j < n; j++ {
			v += c[j] * x[j]
		}
		found = true
		bestLo = math.Min(bestLo, v)
		bestHi = math.Max(bestHi, v)
	}
	choose = func(start, depth int, picked []int) {
		if depth == n {
			solve(picked)
			return
		}
		for i := start; i < len(all); i++ {
			choose(i+1, depth+1, append(picked, i))
		}
	}
	choose(0, 0, nil)
	return bestLo, bestHi, found
}

func TestSimplexAgainstBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(20261204))
	for trial := 0; trial < 300; trial++ {
		n := 2 + rng.Intn(2) // 2 或 3 维
		m := 4 + rng.Intn(5)
		xstar := make([]float64, n)
		for j := range xstar {
			xstar[j] = rng.Float64()
		}
		rows := make([]lpRow, 0, m+2*n)
		for i := 0; i < m; i++ {
			a := make([]float64, n)
			ax := 0.0
			for j := range a {
				a[j] = (rng.Float64()*2 - 1)
				ax += a[j] * xstar[j]
			}
			b := ax + rng.Float64()*0.5
			rows = append(rows, lpRow{a: a, b: b})
		}
		for j := 0; j < n; j++ {
			up := make([]float64, n)
			up[j] = 1
			rows = append(rows, lpRow{a: up, b: 1})
		}
		c := make([]float64, n)
		for j := range c {
			c[j] = rng.Float64()*2 - 1
		}
		lo, hi, ok := linearRange(c, rows)
		if !ok {
			t.Fatalf("trial %d: 求解器报告失败", trial)
		}
		blo, bhi, found := bruteMinMax(c, rows, n)
		if !found {
			t.Fatalf("trial %d: 暴力枚举未找到顶点", trial)
		}
		if !approx(lo, blo, 1e-6) || !approx(hi, bhi, 1e-6) {
			t.Fatalf("trial %d: 单纯形范围 [%.9f,%.9f] 与暴力 [%.9f,%.9f] 不一致", trial, lo, hi, blo, bhi)
		}
	}
}

func TestSimplexInfeasible(t *testing.T) {
	rows := []lpRow{
		{a: []float64{1}, b: 0},   // x <= 0
		{a: []float64{-1}, b: -1}, // -x <= -1  => x >= 1
	}
	if _, _, st := solveMin([]float64{1}, rows); st != lpInfeasible {
		t.Fatalf("期望不可行，状态 %d", st)
	}
}

func TestRatioRangeKnown(t *testing.T) {
	// τ∈[0,1]，目标 (τ)/(τ) 恒为 1；以及 (τ)/(1) 的范围 [0,1]。
	rows := boxRows(1)
	lo, hi, ok := ratioRange([]float64{1}, []float64{1}, rows)
	if !ok || !approx(lo, 1, 1e-8) || !approx(hi, 1, 1e-8) {
		t.Fatalf("比值恒 1 异常: [%v,%v] ok=%v", lo, hi, ok)
	}
	lo, hi, ok = ratioRange([]float64{1}, []float64{1}, rows) // 同上
	_ = lo
	// 分母固定系数 1 时 den·x = τ；num=τ → 1。改为 num=2τ, den=τ → 2。
	lo, hi, ok = ratioRange([]float64{2}, []float64{1}, rows)
	if !ok || !approx(lo, 2, 1e-8) || !approx(hi, 2, 1e-8) {
		t.Fatalf("比值恒 2 异常: [%v,%v] ok=%v", lo, hi, ok)
	}
}
