package sir

import "testing"

func TestGenerateStructure(t *testing.T) {
	const n, k = 2000, 8
	g := GenerateGraph(n, k, 42)

	if g.NumNodes() != n {
		t.Fatalf("NumNodes = %d, want %d", g.NumNodes(), n)
	}
	if len(g.edgeStart) != n+1 {
		t.Fatalf("edgeStart len = %d, want %d", len(g.edgeStart), n+1)
	}
	if g.edgeStart[0] != 0 {
		t.Fatalf("edgeStart[0] = %d, want 0", g.edgeStart[0])
	}
	if int(g.edgeStart[n]) != g.NumEdges() {
		t.Fatalf("edgeStart[n] = %d, want NumEdges %d", g.edgeStart[n], g.NumEdges())
	}
	if len(g.edgeTarget) != len(g.edgeProb) {
		t.Fatalf("edgeTarget/edgeProb length mismatch: %d vs %d", len(g.edgeTarget), len(g.edgeProb))
	}
	if g.NumEdges() != n*k {
		t.Fatalf("NumEdges = %d, want %d", g.NumEdges(), n*k)
	}
	// edgeStart must be non-decreasing and consistent with per-node degree.
	for i := 0; i < n; i++ {
		if g.edgeStart[i+1] < g.edgeStart[i] {
			t.Fatalf("edgeStart not monotone at %d", i)
		}
	}
}

func TestGenerateOutDegreeDistinct(t *testing.T) {
	const n, k = 1000, 10
	g := GenerateGraph(n, k, 7)
	for i := 0; i < n; i++ {
		if d := g.OutDegree(i); d != k {
			t.Fatalf("node %d out-degree = %d, want %d", i, d, k)
		}
		seen := make(map[int32]bool, k)
		for e := g.edgeStart[i]; e < g.edgeStart[i+1]; e++ {
			tgt := g.edgeTarget[e]
			if int(tgt) == i {
				t.Fatalf("node %d has a self-loop", i)
			}
			if seen[tgt] {
				t.Fatalf("node %d has duplicate target %d", i, tgt)
			}
			if tgt < 0 || int(tgt) >= n {
				t.Fatalf("node %d target %d out of range", i, tgt)
			}
			seen[tgt] = true
			if p := g.edgeProb[e]; p < 0 || p >= 1 {
				t.Fatalf("edge prob %f out of [0,1)", p)
			}
		}
	}
}

// avgDegree larger than n-1 must clamp to n-1 distinct targets, not spin.
func TestGenerateDegreeClamp(t *testing.T) {
	const n, k = 5, 50
	g := GenerateGraph(n, k, 3)
	for i := 0; i < n; i++ {
		if d := g.OutDegree(i); d != n-1 {
			t.Fatalf("node %d degree = %d, want %d (clamped)", i, d, n-1)
		}
	}
}

func TestGenerateRiskAndPopulation(t *testing.T) {
	const n, k = 3000, 6
	g := GenerateGraph(n, k, 99)
	for i := 0; i < n; i++ {
		if g.Populations[i] == 0 {
			t.Fatalf("node %d has zero population", i)
		}
		if g.Infected[i] > g.Populations[i] {
			t.Fatalf("node %d infected %d > pop %d", i, g.Infected[i], g.Populations[i])
		}
		if g.Recovered[i] != 0 {
			t.Fatalf("node %d starts with nonzero recovered %d", i, g.Recovered[i])
		}
		if r := g.RiskScore[i]; r < 0 || r > 1 {
			t.Fatalf("node %d risk %f out of [0,1]", i, r)
		}
		if want := float64(g.Infected[i]) / float64(g.Populations[i]); g.RiskScore[i] != want {
			t.Fatalf("node %d risk %f != infected/pop %f", i, g.RiskScore[i], want)
		}
	}
}

func TestGenerateReproducible(t *testing.T) {
	a := GenerateGraph(5000, 12, 2024)
	b := GenerateGraph(5000, 12, 2024)
	if !sameGraph(a, b) {
		t.Fatal("same seed produced different graphs")
	}
	c := GenerateGraph(5000, 12, 2025)
	if sameGraph(a, c) {
		t.Fatal("different seeds produced identical graphs")
	}
}

func TestGenerateEmpty(t *testing.T) {
	g := GenerateGraph(0, 4, 1)
	if g.NumNodes() != 0 || g.NumEdges() != 0 {
		t.Fatalf("empty graph has %d nodes / %d edges", g.NumNodes(), g.NumEdges())
	}
	if len(g.edgeStart) != 1 || g.edgeStart[0] != 0 {
		t.Fatalf("empty graph edgeStart = %v", g.edgeStart)
	}
}

func sameGraph(a, b *Graph) bool {
	if a.NumNodes() != b.NumNodes() || a.NumEdges() != b.NumEdges() {
		return false
	}
	for i := range a.Populations {
		if a.Populations[i] != b.Populations[i] ||
			a.Infected[i] != b.Infected[i] ||
			a.RiskScore[i] != b.RiskScore[i] {
			return false
		}
	}
	for e := range a.edgeTarget {
		if a.edgeTarget[e] != b.edgeTarget[e] || a.edgeProb[e] != b.edgeProb[e] {
			return false
		}
	}
	for i := range a.edgeStart {
		if a.edgeStart[i] != b.edgeStart[i] {
			return false
		}
	}
	return true
}
