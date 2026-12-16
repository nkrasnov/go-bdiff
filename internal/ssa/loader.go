package ssa

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/tools/go/callgraph/vta"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

func AnalyzeDir(ctx context.Context, dir, pattern string) (map[string]*FuncProfile, error) {
	cfg := &packages.Config{
		Context: ctx,
		Dir:     dir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
			packages.NeedImports | packages.NeedDeps | packages.NeedTypes |
			packages.NeedSyntax | packages.NeedTypesInfo | packages.NeedModule,
		Tests: false,
	}

	pkgs, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, err
	}
	if packages.PrintErrors(pkgs) > 0 {
		return nil, fmt.Errorf("package load errors")
	}

	prog, ssaPkgs := ssautil.AllPackages(pkgs, ssa.InstantiateGenerics)
	prog.Build()

	targetPkgs := make(map[string]bool)
	for _, p := range ssaPkgs {
		if p != nil {
			targetPkgs[p.Pkg.Path()] = true
		}
	}

	// Count in-repo import fan-in for each target package.
	fanIn := make(map[string]int)
	for _, p := range pkgs {
		if !targetPkgs[p.PkgPath] {
			continue
		}
		for _, imp := range p.Imports {
			if targetPkgs[imp.PkgPath] {
				fanIn[imp.PkgPath]++
			}
		}
	}

	allFuncs := ssautil.AllFunctions(prog)
	cg := vta.CallGraph(allFuncs, nil)

	profiles := make(map[string]*FuncProfile)
	fnMap := make(map[*ssa.Function]*FuncProfile)

	for fn := range allFuncs {
		if fn == nil || fn.Pkg == nil || !targetPkgs[fn.Pkg.Pkg.Path()] {
			continue
		}
		if fn.Synthetic != "" && !strings.Contains(fn.Synthetic, "bound") {
			continue
		}
		prof := extractProfile(prog, fn, targetPkgs)
		prof.Impact = impactBand(fanIn[fn.Pkg.Pkg.Path()])
		profiles[prof.ID] = prof
		fnMap[fn] = prof
	}

	computeBlastRadius(cg, fnMap, targetPkgs)
	return profiles, nil
}
