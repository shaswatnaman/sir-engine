// Package sir implements a dependency-free, structure-of-arrays SIR
// (Susceptible-Infected-Recovered) epidemic simulation core over a random
// contact network stored in CSR (compressed sparse row) form.
//
// Design intent: this is the systems-language companion to a TypeScript SIR
// engine. Where the TS version leans on TypedArrays for a cache-friendly
// structure-of-arrays layout, this package does the idiomatic Go equivalent —
// every node field is its own flat slice (not a []Node slice of structs), so a
// phase that touches one field streams contiguous memory instead of hopping
// over struct padding. Adjacency uses CSR so the whole edge set is three packed
// slices with no per-node allocation.
package sir

// Graph holds the entire simulation state in a structure-of-arrays (SoA) layout.
//
// Per-node state (each slice has length n; index i is node i):
//
//	Populations[i] — fixed total sub-population at node i (S + I + R == Populations[i]).
//	Infected[i]    — currently infected count at node i.
//	Recovered[i]   — cumulative recovered count at node i (monotonic non-decreasing).
//	RiskScore[i]   — Infected[i] / Populations[i], recomputed every step, in [0, 1].
//
// Directed contact edges are stored in CSR form:
//
//	edgeStart  — length n+1; node i owns the edges [edgeStart[i], edgeStart[i+1]).
//	edgeTarget — length e; edgeTarget[k] is the destination node of edge k.
//	edgeProb   — length e; edgeProb[k] is the per-edge transmission weight in [0, 1).
//
// Memory footprint (n nodes, e = n*avgDegree edges):
//
//	node arrays: Populations + Infected + Recovered (3*4n)
//	           + RiskScore (8n) + edgeStart (4*(n+1))          = 24n + 4 bytes
//	edge arrays: edgeTarget (4e) + edgeProb (4e)               = 8e bytes
//	total ≈ 24n + 8e = 8n(3 + avgDegree) bytes
//
// Worked example — n = 50,000 at avgDegree 16 (e = 800,000):
//
//	nodes: 24 * 50,000            ≈ 1.20 MB
//	edges: 8  * 800,000           ≈ 6.40 MB
//	total                          ≈ 7.6 MB
type Graph struct {
	// Structure-of-arrays node state.
	Populations []uint32
	Infected    []uint32
	Recovered   []uint32
	RiskScore   []float64

	// CSR adjacency.
	edgeStart  []int32
	edgeTarget []int32
	edgeProb   []float32

	// seed fixes all per-step randomness; stepCount is the number of applied
	// steps and feeds the per-node seed so serial/parallel stay in lockstep.
	seed      uint64
	stepCount uint64

	// deltaScratch is a reusable phase-1 output buffer: deltaScratch[i] holds
	// the new-infection count computed for node i, consumed in phase 2. Kept on
	// the Graph so the hot stepping path allocates nothing.
	deltaScratch []uint32
}

// NumNodes returns the number of nodes n.
func (g *Graph) NumNodes() int { return len(g.Populations) }

// NumEdges returns the number of directed edges e.
func (g *Graph) NumEdges() int { return len(g.edgeTarget) }

// StepCount returns how many Step/StepParallel calls have been applied.
func (g *Graph) StepCount() uint64 { return g.stepCount }

// Seed returns the base seed the graph was generated with. Every subsequent
// per-step draw derives from it, so an entire run is reproducible.
func (g *Graph) Seed() uint64 { return g.seed }

// OutDegree returns the number of out-edges of node i.
func (g *Graph) OutDegree(i int) int { return int(g.edgeStart[i+1] - g.edgeStart[i]) }

// EstimateMemoryBytes reports the resident size of the backing slices, matching
// the footprint formula documented on Graph.
func (g *Graph) EstimateMemoryBytes() int64 {
	n := int64(len(g.Populations))
	e := int64(len(g.edgeTarget))
	node := n*4*3 + n*8 + int64(len(g.edgeStart))*4
	edge := e*4 + e*4
	scratch := int64(len(g.deltaScratch)) * 4
	return node + edge + scratch
}
