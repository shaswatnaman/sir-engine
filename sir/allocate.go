package sir

import (
	"math"
	"sort"
)

// AllocateResources distributes `total` indivisible units across the nodes in
// proportion to RiskScore, then hands every leftover unit (produced by
// flooring) to the highest-risk nodes first.
//
// Guarantees:
//   - sum(result) == total, exactly.
//   - a strictly higher-risk node never receives fewer units than a lower-risk
//     one (floor is monotonic, and remainder units go to the top of the
//     risk-sorted order, so both components respect the ordering).
//
// Complexity: O(n log n), dominated by the sort used to rank remainder recipients.
func (g *Graph) AllocateResources(total uint32) []uint32 {
	n := len(g.RiskScore)
	alloc := make([]uint32, n)
	if n == 0 || total == 0 {
		return alloc
	}

	var sumRisk float64
	for _, r := range g.RiskScore {
		if r > 0 {
			sumRisk += r
		}
	}

	// Degenerate case: no risk signal anywhere → spread as evenly as possible,
	// remainder to the lowest indices. Still sums to total.
	if sumRisk == 0 {
		base := total / uint32(n)
		rem := total % uint32(n)
		for i := range alloc {
			alloc[i] = base
			if uint32(i) < rem {
				alloc[i]++
			}
		}
		return alloc
	}

	// Proportional floor per node; track how much remains unassigned.
	var assigned uint32
	for i, r := range g.RiskScore {
		if r <= 0 {
			continue
		}
		exact := float64(total) * (r / sumRisk)
		whole := uint32(math.Floor(exact))
		alloc[i] = whole
		assigned += whole
	}
	if assigned > total { // defensive; floor guarantees assigned <= total
		assigned = total
	}
	remaining := total - assigned

	if remaining > 0 {
		// Rank nodes by risk descending (index ascending as a stable tiebreak)
		// and give one leftover unit to each of the top `remaining` nodes.
		// remaining <= n always, since flooring loses < 1 unit per node.
		order := make([]int, n)
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(a, b int) bool {
			ra, rb := g.RiskScore[order[a]], g.RiskScore[order[b]]
			if ra != rb {
				return ra > rb
			}
			return order[a] < order[b]
		})
		for k := uint32(0); k < remaining && int(k) < n; k++ {
			alloc[order[k]]++
		}
	}
	return alloc
}
