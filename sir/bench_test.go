package sir

import (
	"runtime"
	"testing"
)

const (
	benchNodes  = 50_000
	benchDegree = 16
	benchSeed   = 0xabc
	benchBeta   = 0.30
	benchGamma  = 0.10
)

func BenchmarkGenerate50k(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = GenerateGraph(benchNodes, benchDegree, benchSeed)
	}
}

func BenchmarkStep50k(b *testing.B) {
	g := GenerateGraph(benchNodes, benchDegree, benchSeed)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.Step(benchBeta, benchGamma)
	}
}

func BenchmarkStepParallel50k(b *testing.B) {
	g := GenerateGraph(benchNodes, benchDegree, benchSeed)
	workers := runtime.NumCPU()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.StepParallel(benchBeta, benchGamma, workers)
	}
}
