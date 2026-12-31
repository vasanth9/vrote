package checker

import (
	"fmt"
	"sort"
)

// damerauLevenshtein computes the optimal string alignment distance (counting
// adjacent character transpositions like "prnit" -> "print" as 1 edit).
func damerauLevenshtein(a, b string) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			m := d[i-1][j] + 1
			if ins := d[i][j-1] + 1; ins < m {
				m = ins
			}
			if sub := d[i-1][j-1] + cost; sub < m {
				m = sub
			}
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				if tr := d[i-2][j-2] + 1; tr < m {
					m = tr
				}
			}
			d[i][j] = m
		}
	}
	return d[la][lb]
}

// suggestBest finds the closest candidate within a reasonable typo distance.
func suggestBest(target string, candidates []string) string {
	if len(target) == 0 || len(candidates) == 0 {
		return ""
	}
	maxDist := 2
	if len(target) >= 6 {
		maxDist = 3
	} else if len(target) <= 2 {
		maxDist = 1
	}
	best := ""
	bestDist := maxDist + 1
	for _, cand := range candidates {
		if cand == target {
			continue
		}
		d := damerauLevenshtein(target, cand)
		if d < bestDist || (d == bestDist && cand < best) {
			bestDist = d
			best = cand
		}
	}
	if bestDist > maxDist {
		return ""
	}
	return best
}

func formatHint(suggestion string) string {
	if suggestion == "" {
		return ""
	}
	return fmt.Sprintf(" (did you mean %q?)", suggestion)
}

var compilerIntrinsics = []string{
	"print", "eprint", "to_float", "to_int",
	"http_serve", "http_serve_n", "router_add",
}

func (c *checker) suggestFunc(name string) string {
	cands := make([]string, 0, len(c.info.Functions)+len(Builtins)+len(compilerIntrinsics))
	for k := range c.info.Functions {
		if len(k) > 0 && k[0] != '_' {
			cands = append(cands, k)
		}
	}
	for k := range Builtins {
		cands = append(cands, k)
	}
	cands = append(cands, compilerIntrinsics...)
	return suggestBest(name, cands)
}

func (c *checker) suggestVar(name string) string {
	seen := make(map[string]bool)
	var cands []string
	add := func(s string) {
		if s == "" || s[0] == '_' || seen[s] {
			return
		}
		seen[s] = true
		cands = append(cands, s)
	}
	for i := len(c.scopes) - 1; i >= 0; i-- {
		for k := range c.scopes[i] {
			add(k)
		}
	}
	for k := range c.info.Consts {
		add(k)
	}
	for k := range c.info.Functions {
		add(k)
	}
	return suggestBest(name, cands)
}

func (c *checker) suggestStruct(name string) string {
	cands := make([]string, 0, len(c.info.Structs))
	for k := range c.info.Structs {
		cands = append(cands, k)
	}
	return suggestBest(name, cands)
}

func (c *checker) suggestField(si *StructInfo, name string) string {
	cands := make([]string, 0, len(si.Fields))
	for _, f := range si.Fields {
		cands = append(cands, f.Name)
	}
	return suggestBest(name, cands)
}

func (c *checker) suggestMethod(m map[string]MethodInfo, name string) string {
	cands := make([]string, 0, len(m))
	for k := range m {
		cands = append(cands, k)
	}
	return suggestBest(name, cands)
}

func (c *checker) suggestVariant(ei *EnumInfo, name string) string {
	cands := make([]string, 0, len(ei.Variants))
	for k := range ei.Variants {
		cands = append(cands, k)
	}
	return suggestBest(name, cands)
}

func sortedMissingVariants(ei *EnumInfo, seen map[string]bool) []string {
	var missing []string
	for name := range ei.Variants {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}
