package ssa

import (
	"go/token"
	"sort"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/ssa"
)

func computeBlastRadius(cg *callgraph.Graph, fnMap map[*ssa.Function]*FuncProfile, targetPkgs map[string]bool) {
	for fn, prof := range fnMap {
		node := cg.Nodes[fn]
		if node == nil {
			continue
		}
		visited := make(map[*callgraph.Node]bool)
		var walk func(n *callgraph.Node)
		walk = func(n *callgraph.Node) {
			if visited[n] {
				return
			}
			visited[n] = true
			if n.Func != nil && n.Func.Pkg != nil && targetPkgs[n.Func.Pkg.Pkg.Path()] {
				if token.IsExported(n.Func.Name()) || n.Func.Name() == "main" {
					prof.Entrypoints = append(prof.Entrypoints, n.Func.RelString(nil))
				}
			}
			for _, edge := range n.In {
				walk(edge.Caller)
			}
		}
		walk(node)
		sort.Strings(prof.Entrypoints)
	}
}
