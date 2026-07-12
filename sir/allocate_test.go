package sir

import "testing"

func TestAllocateSumsToTotal(t *testing.T) {
	g := GenerateGraph(2000, 8, 77)
	for s := 0; s < 5; s++ {
		g.Step(0.4, 0.1) // let risk spread out
	}
	for _, total := range []uint32{0, 1, 7, 1000, 999983, 1 << 20} {
		alloc := g.AllocateResources(total)
		if len(alloc) != g.NumNodes() {
			t.Fatalf("total=%d: alloc len %d != n %d", total, len(alloc), g.NumNodes())
		}
		var sum uint32
		for _, a := range alloc {
			sum += a
		}
		if sum != total {
			t.Fatalf("total=%d: allocations sum to %d", total, sum)
		}
	}
}

// TestAllocateMonotoneInRisk uses a synthetic, strictly increasing risk profile
// and asserts the allocation never decreases as risk increases, and that the
// single highest-risk node receives the maximum.
func TestAllocateMonotoneInRisk(t *testing.T) {
	const n = 50
	g := &Graph{
		Populations: make([]uint32, n),
		RiskScore:   make([]float64, n),
	}
	for i := range g.RiskScore {
		g.Populations[i] = 1000
		g.RiskScore[i] = float64(i) / 100.0 // 0.00, 0.01, ... strictly increasing
	}

	const total = 10000
	alloc := g.AllocateResources(total)

	var sum, max uint32
	for i := 0; i < n; i++ {
		if i > 0 && alloc[i] < alloc[i-1] {
			t.Fatalf("allocation not monotone: alloc[%d]=%d < alloc[%d]=%d (risk %f vs %f)",
				i, alloc[i], i-1, alloc[i-1], g.RiskScore[i], g.RiskScore[i-1])
		}
		if alloc[i] > max {
			max = alloc[i]
		}
		sum += alloc[i]
	}
	if sum != total {
		t.Fatalf("sum %d != total %d", sum, total)
	}
	if alloc[n-1] != max {
		t.Fatalf("highest-risk node did not receive the maximum allocation (%d vs max %d)", alloc[n-1], max)
	}
}

func TestAllocateZeroRiskEvenSpread(t *testing.T) {
	const n = 10
	g := &Graph{
		Populations: make([]uint32, n),
		RiskScore:   make([]float64, n), // all zero risk
	}
	alloc := g.AllocateResources(25)

	var sum uint32
	for i, a := range alloc {
		if a < 2 || a > 3 { // 25 across 10 nodes -> five 3s and five 2s
			t.Fatalf("zero-risk alloc[%d]=%d not in {2,3}", i, a)
		}
		sum += a
	}
	if sum != 25 {
		t.Fatalf("zero-risk sum %d != 25", sum)
	}
}

func TestAllocateEmptyGraph(t *testing.T) {
	g := &Graph{}
	alloc := g.AllocateResources(100)
	if len(alloc) != 0 {
		t.Fatalf("empty graph alloc len %d, want 0", len(alloc))
	}
}
