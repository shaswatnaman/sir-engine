package sir

// This file contains the entire (tiny) randomness layer. It is deliberately
// hand-rolled and stdlib-free:
//
//   - splitMix64 is a fast, allocation-free bit-mixing PRNG used both for graph
//     generation and as the finalizer for per-node step seeds.
//   - nodeSeed derives a reproducible, independent seed for a given
//     (baseSeed, step, nodeIndex) triple. This is the keystone of the engine's
//     serial/parallel determinism: because a node's randomness is a pure
//     function of its identity and the step number — never of iteration order —
//     Step and StepParallel draw identical values for every node.

// splitMix64 is the reference SplitMix64 generator (Steele, Lea & Flood 2014).
// Its state is advanced by the golden-ratio constant and passed through an
// avalanche finalizer, giving well-distributed output from a trivial amount of
// state and arithmetic.
type splitMix64 struct {
	state uint64
}

func newSplitMix64(seed uint64) splitMix64 { return splitMix64{state: seed} }

// next advances the generator and returns the next 64-bit value.
func (r *splitMix64) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// float64 returns a uniformly distributed value in [0, 1) using 53 mantissa bits.
func (r *splitMix64) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

// float32 returns a uniformly distributed value in [0, 1) using 24 bits.
func (r *splitMix64) float32() float32 {
	return float32(r.next()>>40) / float32(uint32(1)<<24)
}

// uintn returns a value in [0, n) for n > 0. Uses modulo reduction; the small
// bias is irrelevant for random graph construction at these sizes.
func (r *splitMix64) uintn(n uint64) uint64 {
	return r.next() % n
}

// mix combines two 64-bit words into one, then runs the SplitMix64 finalizer.
// The (a<<6)+(a>>2) term is the classic hash-combine boost so that swapping or
// perturbing either input changes the result. mix is injective in each argument
// when the other is held fixed.
func mix(a, b uint64) uint64 {
	x := a ^ (b + 0x9e3779b97f4a7c15 + (a << 6) + (a >> 2))
	m := splitMix64{state: x}
	return m.next()
}

// nodeSeed derives the per-node, per-step seed. Deterministic and independent
// of the order in which nodes are visited — this is what makes serial and
// parallel stepping produce bitwise-identical results.
func nodeSeed(baseSeed, step, node uint64) uint64 {
	return mix(mix(baseSeed, step), node)
}
