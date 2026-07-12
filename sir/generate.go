package sir

// GenerateGraph builds a random directed contact network of n nodes in CSR
// layout. Every node is given exactly min(avgDegree, n-1) distinct out-edges to
// random targets (no self-loops, no duplicates), a random non-zero
// sub-population, a few initial infected, and risk = infected/population.
//
// Complexity: O(n * avgDegree) expected time, O(n + n*avgDegree) memory. The
// result is fully determined by seed — the same (n, avgDegree, seed) always
// yields an identical Graph; a different seed yields a different one.
func GenerateGraph(n int, avgDegree int, seed uint64) *Graph {
	if n < 0 {
		n = 0
	}
	deg := avgDegree
	if deg < 0 {
		deg = 0
	}
	if n > 0 && deg > n-1 {
		deg = n - 1 // cannot have more distinct targets than there are other nodes
	}

	g := &Graph{
		seed:         seed,
		Populations:  make([]uint32, n),
		Infected:     make([]uint32, n),
		Recovered:    make([]uint32, n),
		RiskScore:    make([]float64, n),
		edgeStart:    make([]int32, n+1),
		edgeTarget:   make([]int32, n*deg),
		edgeProb:     make([]float32, n*deg),
		deltaScratch: make([]uint32, n),
	}
	if n == 0 {
		return g
	}

	// Generation stream is decorrelated from the per-step seed space so graph
	// construction and epidemic randomness never share values.
	rng := newSplitMix64(seed ^ 0xd1b54a32d192ed03)

	// seen implements per-node dedupe via a generation stamp: seen[t] == i means
	// target t has already been chosen for node i during this node's pass.
	seen := make([]int32, n)
	for i := range seen {
		seen[i] = -1
	}

	const (
		popMin  = 100  // smallest sub-population
		popSpan = 9900 // sub-population drawn from [popMin, popMin+popSpan)
		infFrac = 50   // up to ~1/infFrac (~2%) of a node starts infected
	)

	edge := 0
	for i := 0; i < n; i++ {
		g.edgeStart[i] = int32(edge)

		pop := uint32(popMin + int(rng.uintn(popSpan)))
		g.Populations[i] = pop

		inf := uint32(rng.uintn(uint64(pop/infFrac) + 1))
		if inf > pop {
			inf = pop
		}
		g.Infected[i] = inf
		g.Recovered[i] = 0
		g.RiskScore[i] = float64(inf) / float64(pop)

		gen := int32(i)
		for d := 0; d < deg; d++ {
			// Random start, then linear-probe forward to the next slot that is
			// neither self nor already taken. With deg << n the probe almost
			// always terminates immediately, keeping this O(deg) per node.
			t := int(rng.uintn(uint64(n)))
			for t == i || seen[t] == gen {
				t++
				if t == n {
					t = 0
				}
			}
			seen[t] = gen
			g.edgeTarget[edge] = int32(t)
			g.edgeProb[edge] = rng.float32()
			edge++
		}
	}
	g.edgeStart[n] = int32(edge)
	return g
}
