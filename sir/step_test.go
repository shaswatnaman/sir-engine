package sir

import "testing"

// TestConservation checks the core SIR invariants hold at every node after
// every step: S+I+R == P (via I+R <= P), I <= P, R monotonic non-decreasing,
// and risk == I/P.
func TestConservation(t *testing.T) {
	const n, k = 4000, 10
	g := GenerateGraph(n, k, 123)

	prevRec := make([]uint32, n)
	copy(prevRec, g.Recovered)

	for step := 0; step < 25; step++ {
		g.Step(0.35, 0.1)
		for i := 0; i < n; i++ {
			pop := g.Populations[i]
			inf := g.Infected[i]
			rec := g.Recovered[i]

			if inf > pop {
				t.Fatalf("step %d node %d: infected %d > pop %d", step, i, inf, pop)
			}
			if inf+rec > pop {
				t.Fatalf("step %d node %d: I+R %d > pop %d (S went negative)", step, i, inf+rec, pop)
			}
			if rec < prevRec[i] {
				t.Fatalf("step %d node %d: recovered decreased %d -> %d", step, i, prevRec[i], rec)
			}
			if want := float64(inf) / float64(pop); g.RiskScore[i] != want {
				t.Fatalf("step %d node %d: risk %f != I/P %f", step, i, g.RiskScore[i], want)
			}
			prevRec[i] = rec
		}
	}
}

// TestSerialParallelEquivalence is the determinism guarantee: parallel stepping
// with any worker count must produce arrays bitwise-identical to serial.
func TestSerialParallelEquivalence(t *testing.T) {
	const n, k = 6000, 12
	const steps = 15
	const beta, gamma = 0.4, 0.12

	ref := GenerateGraph(n, k, 555)
	for s := 0; s < steps; s++ {
		ref.Step(beta, gamma)
	}

	for _, workers := range []int{1, 2, 4, 8} {
		g := GenerateGraph(n, k, 555)
		for s := 0; s < steps; s++ {
			g.StepParallel(beta, gamma, workers)
		}
		for i := 0; i < n; i++ {
			if g.Infected[i] != ref.Infected[i] {
				t.Fatalf("workers=%d node %d infected %d != serial %d", workers, i, g.Infected[i], ref.Infected[i])
			}
			if g.Recovered[i] != ref.Recovered[i] {
				t.Fatalf("workers=%d node %d recovered %d != serial %d", workers, i, g.Recovered[i], ref.Recovered[i])
			}
			if g.RiskScore[i] != ref.RiskScore[i] {
				t.Fatalf("workers=%d node %d risk %v != serial %v", workers, i, g.RiskScore[i], ref.RiskScore[i])
			}
		}
		if g.StepCount() != ref.StepCount() {
			t.Fatalf("workers=%d stepCount %d != serial %d", workers, g.StepCount(), ref.StepCount())
		}
	}
}

func TestStepCountAdvances(t *testing.T) {
	g := GenerateGraph(100, 4, 1)
	if g.StepCount() != 0 {
		t.Fatalf("fresh graph stepCount = %d, want 0", g.StepCount())
	}
	g.Step(0.3, 0.1)
	g.StepParallel(0.3, 0.1, 4)
	if g.StepCount() != 2 {
		t.Fatalf("stepCount = %d, want 2", g.StepCount())
	}
}

// TestEpidemicProgresses is a sanity guard against a dead simulation: with a
// nonzero infection rate, recoveries must accumulate over time.
func TestEpidemicProgresses(t *testing.T) {
	g := GenerateGraph(5000, 16, 321)
	for s := 0; s < 20; s++ {
		g.Step(0.5, 0.08)
	}
	var totalRec uint64
	for _, v := range g.Recovered {
		totalRec += uint64(v)
	}
	if totalRec == 0 {
		t.Fatal("no recoveries accumulated after 20 steps; simulation appears inert")
	}
}

// TestStepParallelZeroWorkersActsSerial ensures degenerate worker counts fall
// back to serial behaviour deterministically.
func TestStepParallelWorkerFallback(t *testing.T) {
	const n, k = 500, 6
	ref := GenerateGraph(n, k, 88)
	ref.Step(0.4, 0.1)

	for _, workers := range []int{0, -3, 1} {
		g := GenerateGraph(n, k, 88)
		g.StepParallel(0.4, 0.1, workers)
		for i := 0; i < n; i++ {
			if g.Infected[i] != ref.Infected[i] || g.Recovered[i] != ref.Recovered[i] {
				t.Fatalf("workers=%d diverged from serial at node %d", workers, i)
			}
		}
	}
}
