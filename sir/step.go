package sir

import (
	"math"
	"sync"
)

// Step advances the simulation by one discrete, stochastic SIR time step.
//
// It is deliberately TWO-PHASE:
//
//	Phase 1 (compute): for every node, compute how many new infections it will
//	  receive this step from its infected neighbours — reading only the
//	  start-of-step state — and stash the count in deltaScratch.
//	Phase 2 (apply): for every node, retire a gamma-fraction of the infected as
//	  recovered, admit the phase-1 new infections, and recompute risk. Phase 2
//	  touches only each node's own compartments, so its result is independent of
//	  iteration order.
//
// Separating the phases guarantees a node's update can never perturb a
// neighbour's computation mid-step, which is what makes the outcome
// deterministic and identical to StepParallel. Complexity: O(n + e).
func (g *Graph) Step(beta, gamma float64) {
	n := len(g.Populations)
	for i := 0; i < n; i++ {
		g.deltaScratch[i] = g.computeDelta(i, beta)
	}
	g.applyPhase(gamma)
	g.stepCount++
}

// StepParallel is Step with the phase-1 infection-spread computation fanned out
// across `workers` goroutines. Each worker owns a disjoint, contiguous node
// range and writes only its own sub-slice of deltaScratch — its private delta
// buffer — so no two goroutines ever touch the same memory. That makes the
// parallel phase race-clean by construction (verified under `go test -race`).
// Phase 2 is applied serially once the workers join.
//
// Because per-node randomness is keyed by (seed, stepCount, nodeIndex) rather
// than by visitation order, StepParallel produces results BITWISE-IDENTICAL to
// Step for any worker count.
func (g *Graph) StepParallel(beta, gamma float64, workers int) {
	n := len(g.Populations)
	if workers < 1 {
		workers = 1
	}
	if workers > n {
		workers = n
	}
	if workers <= 1 || n == 0 {
		g.Step(beta, gamma)
		return
	}

	var wg sync.WaitGroup
	base := n / workers
	extra := n % workers
	lo := 0
	for w := 0; w < workers; w++ {
		size := base
		if w < extra {
			size++ // spread the remainder across the first `extra` workers
		}
		hi := lo + size

		// buf is this worker's private delta buffer: a disjoint sub-slice of
		// deltaScratch covering [lo, hi). Because the ranges never overlap, the
		// buffers are "merged" for free — phase 2 simply reads deltaScratch.
		buf := g.deltaScratch[lo:hi:hi]
		wg.Add(1)
		go func(lo, hi int, buf []uint32) {
			defer wg.Done()
			for i := lo; i < hi; i++ {
				buf[i-lo] = g.computeDelta(i, beta)
			}
		}(lo, hi, buf)

		lo = hi
	}
	wg.Wait()

	g.applyPhase(gamma)
	g.stepCount++
}

// computeDelta returns the number of newly infected individuals node i acquires
// this step. It is a pure function of the start-of-step state plus deterministic
// per-node randomness and writes nothing, so it is safe to call concurrently
// for distinct i.
func (g *Graph) computeDelta(i int, beta float64) uint32 {
	pop := g.Populations[i]
	inf := g.Infected[i]
	rec := g.Recovered[i]
	if pop == 0 || inf+rec >= pop {
		return 0 // no susceptibles left to infect
	}
	susc := pop - inf - rec

	// Force of infection: prevalence-weighted sum over this node's neighbours.
	// Reads neighbour Infected/Populations only (never written in phase 1).
	var force float64
	start := g.edgeStart[i]
	end := g.edgeStart[i+1]
	for e := start; e < end; e++ {
		j := g.edgeTarget[e]
		jpop := g.Populations[j]
		if jpop == 0 {
			continue
		}
		prevalence := float64(g.Infected[j]) / float64(jpop)
		force += float64(g.edgeProb[e]) * prevalence
	}

	// Convert force to a per-susceptible infection probability, then draw a
	// stochastic integer count with the correct expectation: floor of the mean
	// plus one Bernoulli trial on the fractional remainder.
	p := 1.0 - math.Exp(-beta*force)
	expected := float64(susc) * p
	whole := math.Floor(expected)
	frac := expected - whole

	rng := splitMix64{state: nodeSeed(g.seed, g.stepCount, uint64(i))}
	newInf := uint32(whole)
	if rng.float64() < frac {
		newInf++
	}
	if newInf > susc {
		newInf = susc
	}
	return newInf
}

// applyPhase performs phase 2 for every node: recover floor(gamma*I) infected,
// admit the phase-1 new infections (clamped to the susceptible pool), and
// recompute risk. It is serial and order-independent because each node reads
// and writes only its own compartments.
//
// Conservation holds exactly: with newRec ≤ I and newInf ≤ S,
//
//	I' = I - newRec + newInf,  R' = R + newRec,  S' = P - I' - R' = S - newInf,
//
// so S' + I' + R' == P and R' ≥ R at every node, every step.
func (g *Graph) applyPhase(gamma float64) {
	n := len(g.Populations)
	for i := 0; i < n; i++ {
		pop := g.Populations[i]
		if pop == 0 {
			g.RiskScore[i] = 0
			continue
		}
		inf := g.Infected[i]
		rec := g.Recovered[i]

		newRec := uint32(math.Floor(gamma * float64(inf)))
		if newRec > inf {
			newRec = inf // clamp for gamma outside [0,1]
		}

		var susc uint32
		if inf+rec < pop {
			susc = pop - inf - rec
		}
		newInf := g.deltaScratch[i]
		if newInf > susc {
			newInf = susc
		}

		infNew := inf - newRec + newInf
		if infNew > pop {
			infNew = pop // explicit cap; the clamps above already ensure this
		}
		g.Infected[i] = infNew
		g.Recovered[i] = rec + newRec
		g.RiskScore[i] = float64(infNew) / float64(pop)
	}
}
