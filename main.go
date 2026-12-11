package main

import (
	"flag"
	"fmt"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/vta"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

type FuncProfile struct {
	ID             string
	Name           string
	PkgPath        string
	FilePos        string
	IsExported     bool
	IsTest         bool
	ExternalCalls  map[string]int
	StateStores    int
	MapUpdates     int
	Goroutines     int
	LoopGoroutines int
	ChannelSends   int
	Panics         int
	BranchCount    int
	SwallowedErrs  int
	Entrypoints    []string
}

type DiffFinding struct {
	FuncID      string
	FilePos     string
	Score       float64
	Reasons     []string
	Entrypoints []string
}

func main() {
	repoDir := flag.String("repo", ".", "Path to git repository")
	baseRef := flag.String("base", "HEAD~1", "Base git revision")
	headRef := flag.String("head", "HEAD", "Head git revision")
	pattern := flag.String("pkg", "./...", "Package pattern to analyze")
	flag.Parse()

	baseDir, cleanupBase, err := createWorktree(*repoDir, *baseRef)
	if err != nil {
		fatalf("base worktree: %v", err)
	}
	defer cleanupBase()

	headDir, cleanupHead, err := createWorktree(*repoDir, *headRef)
	if err != nil {
		fatalf("head worktree: %v", err)
	}
	defer cleanupHead()

	fmt.Printf("Analyzing SSA behavioral diff: %s -> %s\n", *baseRef, *headRef)

	baseProfiles, err := analyzeRevision(baseDir, *pattern)
	if err != nil {
		fatalf("analyze base: %v", err)
	}

	headProfiles, err := analyzeRevision(headDir, *pattern)
	if err != nil {
		fatalf("analyze head: %v", err)
	}

	findings := diffAndRank(baseProfiles, headProfiles)
	printReport(findings)
}

func createWorktree(repoDir, rev string) (string, func(), error) {
	tmpDir, err := os.MkdirTemp("", "go-bdiff-*")
	if err != nil {
		return "", nil, err
	}
	cmd := exec.Command("git", "-C", repoDir, "worktree", "add", "--detach", tmpDir, rev)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(tmpDir)
		return "", nil, fmt.Errorf("%v: %s", err, string(out))
	}
	cleanup := func() {
		exec.Command("git", "-C", repoDir, "worktree", "remove", "--force", tmpDir).Run()
		os.RemoveAll(tmpDir)
	}
	return tmpDir, cleanup, nil
}

func analyzeRevision(dir, pattern string) (map[string]*FuncProfile, error) {
	cfg := &packages.Config{
		Dir: dir,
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
		profiles[prof.ID] = prof
		fnMap[fn] = prof
	}

	computeBlastRadius(cg, fnMap, targetPkgs)
	return profiles, nil
}

func extractProfile(prog *ssa.Program, fn *ssa.Function, targetPkgs map[string]bool) *FuncProfile {
	pos := prog.Fset.Position(fn.Pos())
	relPos := fmt.Sprintf("%s:%d", filepath.Base(pos.Filename), pos.Line)

	prof := &FuncProfile{
		ID:            fn.RelString(nil),
		Name:          fn.Name(),
		PkgPath:       fn.Pkg.Pkg.Path(),
		FilePos:       relPos,
		IsExported:    token.IsExported(fn.Name()),
		IsTest:        strings.HasSuffix(pos.Filename, "_test.go"),
		ExternalCalls: make(map[string]int),
	}

	for _, block := range fn.Blocks {
		inLoop := isLoopBlock(block)

		for _, instr := range block.Instrs {
			switch v := instr.(type) {
			case *ssa.If:
				prof.BranchCount++
			case *ssa.Panic:
				prof.Panics++
			case *ssa.Store:
				if _, isAlloc := v.Addr.(*ssa.Alloc); !isAlloc {
					prof.StateStores++
				}
			case *ssa.MapUpdate:
				prof.MapUpdates++
			case *ssa.Send:
				prof.ChannelSends++
			case *ssa.Go:
				prof.Goroutines++
				if inLoop {
					prof.LoopGoroutines++
				}
			case *ssa.Call:
				if callee := v.Call.StaticCallee(); callee != nil && callee.Pkg != nil {
					if !targetPkgs[callee.Pkg.Pkg.Path()] {
						prof.ExternalCalls[callee.RelString(nil)]++
					}
				} else if v.Call.IsInvoke() {
					ifaceName := fmt.Sprintf("%s.%s", v.Call.Value.Type().String(), v.Call.Method.Name())
					prof.ExternalCalls[ifaceName]++
				}
				if returnsError(v.Type()) && !isErrorChecked(v) {
					prof.SwallowedErrs++
				}
			}
		}
	}
	return prof
}

func isLoopBlock(b *ssa.BasicBlock) bool {
	for _, succ := range b.Succs {
		if succ.Dominates(b) {
			return true
		}
	}
	return false
}

func returnsError(t types.Type) bool {
	errType := types.Universe.Lookup("error").Type()
	if types.Identical(t, errType) {
		return true
	}
	if tup, ok := t.(*types.Tuple); ok {
		for i := 0; i < tup.Len(); i++ {
			if types.Identical(tup.At(i).Type(), errType) {
				return true
			}
		}
	}
	return false
}

func isErrorChecked(call *ssa.Call) bool {
	refs := call.Referrers()
	if refs == nil {
		return false
	}
	errType := types.Universe.Lookup("error").Type()
	for _, r := range *refs {
		if types.Identical(call.Type(), errType) {
			if _, ok := r.(*ssa.If); ok {
				return true
			}
			if _, ok := r.(*ssa.Return); ok {
				return true
			}
		}
		if ext, ok := r.(*ssa.Extract); ok && types.Identical(ext.Type(), errType) {
			if extRefs := ext.Referrers(); extRefs != nil && len(*extRefs) > 0 {
				return true
			}
		}
	}
	return false
}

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

func diffAndRank(baseMap, headMap map[string]*FuncProfile) []DiffFinding {
	var findings []DiffFinding

	for id, head := range headMap {
		base, exists := baseMap[id]
		var deltaScore float64
		var reasons []string

		if !exists {
			deltaScore += 10
			reasons = append(reasons, "New function introduced")
			base = &FuncProfile{ExternalCalls: make(map[string]int)}
		}

		if diff := head.LoopGoroutines - base.LoopGoroutines; diff > 0 {
			deltaScore += float64(diff * 40)
			reasons = append(reasons, fmt.Sprintf("+%d goroutine(s) spawned inside loop", diff))
		}
		if diff := head.SwallowedErrs - base.SwallowedErrs; diff > 0 {
			deltaScore += float64(diff * 45)
			reasons = append(reasons, fmt.Sprintf("+%d unchecked/swallowed error return(s)", diff))
		}
		if diff := head.StateStores - base.StateStores; diff > 0 {
			deltaScore += float64(diff * 25)
			reasons = append(reasons, fmt.Sprintf("+%d pointer/field/global store(s)", diff))
		}
		if diff := head.MapUpdates - base.MapUpdates; diff > 0 {
			deltaScore += float64(diff * 25)
			reasons = append(reasons, fmt.Sprintf("+%d map mutation(s)", diff))
		}
		if diff := head.Panics - base.Panics; diff > 0 {
			deltaScore += float64(diff * 25)
			reasons = append(reasons, fmt.Sprintf("+%d panic site(s)", diff))
		}
		if diff := head.Goroutines - base.Goroutines; diff > 0 {
			deltaScore += float64(diff * 20)
			reasons = append(reasons, fmt.Sprintf("+%d goroutine spawn(s)", diff))
		}
		if diff := head.ChannelSends - base.ChannelSends; diff > 0 {
			deltaScore += float64(diff * 15)
			reasons = append(reasons, fmt.Sprintf("+%d channel send(s)", diff))
		}

		for callee, count := range head.ExternalCalls {
			if count > base.ExternalCalls[callee] {
				deltaScore += 30
				reasons = append(reasons, fmt.Sprintf("New external/interface call: %s", callee))
			}
		}

		if diff := head.BranchCount - base.BranchCount; diff >= 3 {
			deltaScore += 10
			reasons = append(reasons, fmt.Sprintf("Branch complexity surge (+%d conditionals)", diff))
		}

		if len(reasons) == 0 {
			continue
		}

		multiplier := 1.0
		if head.IsExported || head.Name == "main" {
			multiplier = 2.5
		} else if len(head.Entrypoints) > 0 {
			multiplier = 2.0 + float64(len(head.Entrypoints))*0.2
			if multiplier > 3.0 {
				multiplier = 3.0
			}
		}

		discount := 1.0
		if head.IsTest {
			discount = 0.2
		}

		findings = append(findings, DiffFinding{
			FuncID:      id,
			FilePos:     head.FilePos,
			Score:       deltaScore * multiplier * discount,
			Reasons:     reasons,
			Entrypoints: head.Entrypoints,
		})
	}

	sort.Slice(findings, func(i, j int) bool {
		return findings[i].Score > findings[j].Score
	})
	return findings
}

func printReport(findings []DiffFinding) {
	if len(findings) == 0 {
		fmt.Println("No behavioral deltas detected.")
		return
	}
	fmt.Printf("\n=== PR Behavioral Risk Triage (%d functions flagged) ===\n\n", len(findings))
	for i, f := range findings {
		tier := "SKIM"
		if f.Score >= 60 {
			tier = "MUST REVIEW FIRST"
		} else if f.Score >= 20 {
			tier = "VERIFY BEHAVIOR"
		}
		fmt.Printf("%d. [%s | Score: %.1f] %s (%s)\n", i+1, tier, f.Score, f.FuncID, f.FilePos)
		for _, r := range f.Reasons {
			fmt.Printf("   - %s\n", r)
		}
		if len(f.Entrypoints) > 0 {
			limit := len(f.Entrypoints)
			if limit > 3 {
				limit = 3
			}
			fmt.Printf("   - Blast radius (%d entrypoints): %s\n", len(f.Entrypoints), strings.Join(f.Entrypoints[:limit], ", "))
		}
		fmt.Println()
	}
}
func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
