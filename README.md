# sir-engine

A hand-written, **zero-dependency** Go core for stochastic **SIR**
(Susceptible → Infected → Recovered) epidemic simulation over a random contact
network. Standard library only — no third-party modules, no code generation, no
framework. It is the systems-language companion to a TypeScript SIR engine: the
same cache-friendly *structure-of-arrays* idea, rebuilt idiomatically in Go with
explicit memory layout, a goroutine worker pool, and deterministic-by-seed
randomness.

```
import "github.com/shaswatnaman/sir-engine/sir"
```

---

## Why it looks the way it does

The TypeScript version leans on `TypedArray`s so that each field of every node
lives in one contiguous buffer (a *structure of arrays*), which keeps a
tight loop streaming linear memory instead of chasing pointers. This Go port
does the same thing the idiomatic Go way:

* **Structure-of-arrays (SoA), not array-of-structs.** There is no `[]Node`.
  Each node attribute is its own flat slice (`Populations`, `Infected`,
  `Recovered`, `RiskScore`). A phase that only reads infection counts touches
  one packed `[]uint32` and nothing else — no struct padding, no wasted cache
  lines.
* **CSR (compressed sparse row) adjacency.** The entire edge set is three packed
  slices — `edgeStart` (`len n+1`), `edgeTarget`, `edgeProb` — instead of a
  per-node slice-of-slices. Node `i` owns edges `[edgeStart[i], edgeStart[i+1])`.
  One allocation for all edges; neighbour iteration is a contiguous scan.

### Memory footprint

For `n` nodes and `e = n · avgDegree` directed edges:

```
node arrays: Populations+Infected+Recovered (3·4n) + RiskScore (8n) + edgeStart (4·(n+1))   = 24n + 4 bytes
edge arrays: edgeTarget (4e) + edgeProb (4e)                                                 = 8e bytes
total ≈ 24n + 8e  =  8n·(3 + avgDegree) bytes   (+ a reused 4n-byte step scratch buffer)
```

Measured by `Graph.EstimateMemoryBytes()` at `avgDegree = 16`:

| nodes   | edges     | memory   |
| ------: | --------: | -------: |
| 10,000  |   160,000 |  1.49 MB |
| 25,000  |   400,000 |  3.72 MB |
| 50,000  |   800,000 |  7.44 MB |
| 100,000 | 1,600,000 | 14.88 MB |

So one **50k-node** graph is ~7.4 MiB — the whole working set fits comfortably in
L3, which is the point of the layout.

---

## The simulation step

`Step(beta, gamma)` advances the system one discrete, stochastic tick and is
deliberately **two-phase**:

1. **Compute phase.** For every node, compute how many *new* infections it will
   receive this tick — reading only the start-of-tick state of its neighbours —
   and stash the count in a reused scratch buffer. The per-node force of
   infection is a prevalence-weighted sum over its CSR neighbour list:

   ```
   force_i  = Σ  edgeProb[e] · (Infected[j] / Population[j])    for edges i→j
   p_i      = 1 − exp(−beta · force_i)                          per-susceptible prob.
   newInf_i = floor(S_i · p_i) + Bernoulli(fractional remainder)
   ```

2. **Apply phase.** For every node, retire `floor(gamma · Infected)` into
   `Recovered`, admit the new infections (clamped to the susceptible pool), and
   recompute `RiskScore = Infected / Population`.

Splitting compute from apply means one node's update can never perturb a
neighbour's computation mid-tick. Conservation is therefore exact at every node,
every step:

```
I' = I − newRec + newInf,   R' = R + newRec,   S' = P − I' − R' = S − newInf
⇒  S' + I' + R' == P   and   R' ≥ R   (Recovered is monotonic non-decreasing)
```

### Parallel infection phase

`StepParallel(beta, gamma, workers)` fans the **compute phase** out across a
goroutine worker pool. The node range `[0, n)` is split into `workers` disjoint,
contiguous chunks; each worker writes only its own sub-slice of the scratch
buffer (its private delta buffer). Because the ranges never overlap, no two
goroutines touch the same memory — the phase is **race-clean by construction**,
verified under `go test -race`. The apply phase runs serially once the workers
join.

### Determinism across serial *and* parallel

A node's randomness must not depend on the order nodes happen to be visited, or
serial and parallel runs would diverge. So each node's per-step draw is seeded by
a pure hash of its identity:

```
nodeSeed(baseSeed, stepCount, nodeIndex)   // two SplitMix64 mixes
```

`baseSeed` is fixed at generation time and `stepCount` lives on the graph, so a
given node at a given step always draws the same value — no matter which
goroutine handles it, or how many goroutines there are. The result:
`StepParallel` produces arrays **bitwise-identical** to `Step` for any worker
count (asserted in tests for `workers ∈ {1, 2, 4, 8}`). **No wall-clock
seeding anywhere** — every run is reproducible from `(n, avgDegree, seed)`.

---

## Complexity

| Operation                     | Time                    | Extra space         | Notes                                                        |
| ----------------------------- | ----------------------- | ------------------- | ----------------------------------------------------------- |
| `GenerateGraph(n, k, seed)`   | `O(n·k)` expected       | `O(n + n·k)`        | linear-probe dedupe keeps each node's `k` targets distinct  |
| `Step(beta, gamma)`           | `O(n + e)`              | `O(1)` (reused buf) | two-phase; allocation-free hot path                         |
| `StepParallel(…, p)`          | `O((n + e)/p + n)`      | `O(1)` (reused buf) | compute phase parallel over `p` workers, apply phase serial |
| `AllocateResources(total)`    | `O(n log n)`            | `O(n)`              | sort ranks the remainder recipients                         |

`AllocateResources` distributes indivisible units in proportion to `RiskScore`,
then greedily hands each leftover unit (from flooring) to the highest-risk nodes.
It guarantees `sum == total` exactly and that a strictly higher-risk node never
receives fewer units than a lower-risk one.

---

## Public API

```go
g := sir.GenerateGraph(50_000, 16, 0xC0FFEE) // n nodes, avgDegree, seed

g.Step(0.3, 0.1)                 // one serial stochastic SIR step
g.StepParallel(0.3, 0.1, 8)      // same result, 8-way parallel compute phase

units := g.AllocateResources(1_000_000) // risk-proportional, sums to total

g.NumNodes(); g.NumEdges(); g.OutDegree(i)
g.StepCount(); g.Seed()
g.EstimateMemoryBytes()
// Node state is exported for inspection: g.Populations, g.Infected,
// g.Recovered, g.RiskScore.
```

---

## Running it

```bash
go build ./...          # compile everything
go vet ./...            # static checks
go test -race ./...     # unit tests under the race detector
go test -bench . -benchmem ./sir/   # micro-benchmarks
go run ./cmd/bench      # end-to-end sizing benchmark (10k → 100k)
```

---

## Benchmarks (real numbers)

Hardware: **Apple M2, 8 logical cores, `GOMAXPROCS=8`**, Go 1.26, `darwin/arm64`.
Absolute times are machine-dependent; the shape (linear scaling, parallel
speedup, zero-alloc serial step) is what matters.

### `go run ./cmd/bench`

Fixed seed, `avgDegree=16`, `beta=0.30`, `gamma=0.10`, 3 warm-up steps then 30
measured steps per size. This window sits during **active epidemic spread**, so
it reflects near-peak per-step cost.

```
sir-engine benchmark
  avgDegree=16  seed=0x5eed1234cafe  beta=0.30  gamma=0.10
  workers=8  GOMAXPROCS=8  measured steps=30 (warmup=3)

nodes   edges    gen(ms)  serial(ms/step)  parallel(ms/step)  speedup  serial(nodes/ms)  parallel(nodes/ms)  mem(MB)
10000   160000   0.90     0.2636           0.1370             1.92x    37936             72975               1.49
25000   400000   2.03     0.6953           0.2539             2.74x    35957             98451               3.72
50000   800000   4.22     1.4086           0.5137             2.74x    35495             97339               7.44
100000  1600000  8.21     2.8753           1.0368             2.77x    34779             96448               14.88
```

Serial step latency scales linearly with graph size (~35k nodes/ms throughout),
and the parallel compute phase reaches **~2.7–2.8× speedup** at 25k+ nodes on 8
cores — sub-linear because the apply phase stays serial (Amdahl) and small
graphs are dominated by goroutine fan-out overhead.

### `go test -bench . -benchmem ./sir/`

```
goos: darwin  goarch: arm64  cpu: Apple M2
pkg: github.com/shaswatnaman/sir-engine/sir
BenchmarkGenerate50k-8         367     3510259 ns/op   8036629 B/op   10 allocs/op
BenchmarkStep50k-8            2856      404327 ns/op         0 B/op    0 allocs/op
BenchmarkStepParallel50k-8   4015      322564 ns/op       784 B/op   17 allocs/op
```

Two honest notes on these micro-benchmarks:

* **`BenchmarkStep50k` is allocation-free** (`0 B/op`, `0 allocs/op`) — the
  reused scratch buffer means the hot stepping path never touches the allocator.
  `StepParallel` adds a tiny fixed cost (goroutine/waitgroup bookkeeping, ~17
  allocs) independent of graph size.
* The micro-benchmarks run **thousands of steps on a single graph**, so the
  epidemic burns out (infected → 0) and most measured steps are cheap. That is
  why `BenchmarkStep50k` (~0.40 ms, amortized over the full epidemic lifecycle)
  reads faster than the `cmd/bench` serial figure (~1.41 ms, measured during
  active spread). Both are real; they measure different regimes. Per-step cost
  is genuinely state-dependent — a burned-out node with no susceptibles or no
  infected neighbours short-circuits early.

---

## Tests

`go test -race ./...` runs 15 tests covering:

* **Generation invariants** — node/edge counts, `edgeStart` consistency, exact
  out-degree, distinct targets, no self-loops, `avgDegree > n−1` clamping,
  populations non-zero, `RiskScore ∈ [0,1]`, and reproducibility (same seed ⇒
  identical graph; different seed ⇒ different).
* **SIR conservation** — `S+I+R == P`, `I ≤ P`, `R` monotonic non-decreasing,
  and `risk == I/P` at every node after every step.
* **Serial/parallel equivalence** — identical `Infected`/`Recovered`/`RiskScore`
  arrays for `workers ∈ {1, 2, 4, 8}`, plus degenerate worker-count fallback.
* **Allocation** — sums to `total` across many totals; monotone in risk;
  even-spread on a zero-risk graph; empty-graph edge case.

CI (`.github/workflows/ci.yml`) runs `go vet`, `go build`, and `go test -race`
on Ubuntu with Go 1.22 on every push and pull request.

---

## Limitations (honest)

* **This is a simulation core, not epidemiology research.** The dynamics are a
  reasonable discrete stochastic network-SIR, but the parameterisation
  (population ranges, initial seeding, edge weights) is illustrative, not
  calibrated to any real disease.
* **Directed, static graph.** Edges are generated once and never rewired; there
  is no birth/death, no latency (no "Exposed" compartment), no reinfection.
* **Stochasticity is lightweight.** New infections use a floor-plus-one-Bernoulli
  draw with the correct expectation rather than a full binomial sample — fast and
  reproducible, but not a draw from the exact binomial distribution.
* **Parallel apply phase is serial by design.** Only the `O(e)` compute phase is
  parallelised; the `O(n)` apply phase runs single-threaded to keep determinism
  trivial. This caps speedup below the core count (visible in the numbers above).
* **Modulo RNG bias.** `uintn` uses modulo reduction; the bias is negligible at
  these sizes and irrelevant to a simulation, but it is not rejection-sampled.
* **`int32` edge indices** cap the graph at ~2.1B edges — far beyond the
  intended scale, but a real limit worth stating.
```
