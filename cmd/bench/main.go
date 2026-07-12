// Command bench generates SIR contact networks at 10k/25k/50k/100k nodes and
// reports, for each size: generation time, mean serial step latency, mean
// parallel step latency, the resulting speedup, throughput in nodes/ms, and the
// estimated resident memory. All runs use a fixed seed, so the numbers are
// reproducible from one machine to the next (absolute times vary with hardware).
package main

import (
	"fmt"
	"os"
	"runtime"
	"text/tabwriter"
	"time"

	"github.com/shaswatnaman/sir-engine/sir"
)

const (
	avgDegree = 16
	seed      = 0x5eed1234cafe
	beta      = 0.30
	gamma     = 0.10
	warmup    = 3  // steps discarded to let the epidemic reach a steady work profile
	steps     = 30 // measured steps, averaged
)

func main() {
	sizes := []int{10_000, 25_000, 50_000, 100_000}
	workers := runtime.NumCPU()

	fmt.Printf("sir-engine benchmark\n")
	fmt.Printf("  avgDegree=%d  seed=0x%x  beta=%.2f  gamma=%.2f\n", avgDegree, uint64(seed), beta, gamma)
	fmt.Printf("  workers=%d  GOMAXPROCS=%d  measured steps=%d (warmup=%d)\n\n", workers, runtime.GOMAXPROCS(0), steps, warmup)

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "nodes\tedges\tgen(ms)\tserial(ms/step)\tparallel(ms/step)\tspeedup\tserial(nodes/ms)\tparallel(nodes/ms)\tmem(MB)")

	for _, n := range sizes {
		t0 := time.Now()
		g := sir.GenerateGraph(n, avgDegree, seed)
		genMS := msSince(t0)

		serialMS := benchSteps(g, false, workers)

		// Regenerate so the parallel run starts from the identical state.
		gp := sir.GenerateGraph(n, avgDegree, seed)
		parallelMS := benchSteps(gp, true, workers)

		serialThroughput := float64(n) / serialMS // nodes per millisecond
		parallelThroughput := float64(n) / parallelMS
		speedup := serialMS / parallelMS
		memMB := float64(g.EstimateMemoryBytes()) / (1024 * 1024)

		fmt.Fprintf(tw, "%d\t%d\t%.2f\t%.4f\t%.4f\t%.2fx\t%.0f\t%.0f\t%.2f\n",
			n, g.NumEdges(), genMS, serialMS, parallelMS, speedup,
			serialThroughput, parallelThroughput, memMB)
	}
	tw.Flush()
}

// benchSteps runs warmup + measured steps and returns mean milliseconds/step.
func benchSteps(g *sir.Graph, parallel bool, workers int) float64 {
	for i := 0; i < warmup; i++ {
		stepOnce(g, parallel, workers)
	}
	t0 := time.Now()
	for i := 0; i < steps; i++ {
		stepOnce(g, parallel, workers)
	}
	return msSince(t0) / float64(steps)
}

func stepOnce(g *sir.Graph, parallel bool, workers int) {
	if parallel {
		g.StepParallel(beta, gamma, workers)
	} else {
		g.Step(beta, gamma)
	}
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000.0
}
