/*

FVersion #1

package main

import (
	"encoding/json"
	"fmt"
	"go/token"
	"go/types"
	"os"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// FunctionProfile captures the deterministic behavioral footprint of a Go function or method.
type FunctionProfile struct {
	Name            string   `json:"name"`
	Position        string   `json:"position"`
	SideEffects     []string `json:"side_effects,omitempty"`
	DynamicCalls    []string `json:"dynamic_calls,omitempty"`
	MutatedGlobals  []string `json:"mutated_globals,omitempty"`
	Goroutines      int      `json:"goroutines_spawned,omitempty"`
	ChannelSends    int      `json:"channel_sends,omitempty"`
	Panics          int      `json:"panics,omitempty"`
	MutatesReceiver bool     `json:"mutates_receiver,omitempty"`
}

var sideEffectPrefixes = []string{
	"net/",
	"database/sql",
	"os",
	"io",
	"syscall",
	"os/exec",
	"time",
	"log",
	"sync",
}

func main() {
	pattern := "./..."
	if len(os.Args) > 1 {
		pattern = os.Args[1]
	}

	profiles, err := inspectPackages(pattern)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(profiles); err != nil {
		fmt.Fprintf(os.Stderr, "encode error: %v\n", err)
		os.Exit(1)
	}
}

func inspectPackages(pattern string) ([]FunctionProfile, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedCompiledGoFiles |
			packages.NeedImports |
			packages.NeedDeps |
			packages.NeedTypes |
			packages.NeedSyntax |
			packages.NeedTypesInfo,
	}

	initial, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", err)
	}
	if packages.PrintErrors(initial) > 0 {
		return nil, fmt.Errorf("packages contained type/syntax errors")
	}

	prog, ssaPkgs := ssautil.AllPackages(initial, ssa.InstantiateGenerics)
	prog.Build()

	visited := make(map[*ssa.Function]bool)
	var results []FunctionProfile

	var collect func(fn *ssa.Function)
	collect = func(fn *ssa.Function) {
		// Skip nil, already visited, external/stdlib declarations without bodies,
		// and compiler-generated wrapper methods (e.g. embedded struct forwarding).
		if fn == nil || visited[fn] || fn.Blocks == nil || fn.Synthetic != "" {
			return
		}
		visited[fn] = true

		results = append(results, extractProfile(prog.Fset, fn))

		// Recursively capture anonymous closures defined inside this function or method.
		for _, anon := range fn.AnonFuncs {
			collect(anon)
		}
	}

	for _, pkg := range ssaPkgs {
		if pkg == nil {
			continue
		}
		for _, member := range pkg.Members {
			switch m := member.(type) {
			case *ssa.Function:
				// 1. Package-level functions (e.g., main, NewService)
				collect(m)

			case *ssa.Type:
				// 2. Named types (structs, custom primitives) -> inspect their method sets.
				// Querying the pointer type (*T) returns both value (T) and pointer (*T) methods.
				if _, isInterface := m.Type().Underlying().(*types.Interface); isInterface {
					continue
				}
				ptrType := types.NewPointer(m.Type())
				mset := prog.MethodSets.MethodSet(ptrType)
				for i := 0; i < mset.Len(); i++ {
					sel := mset.At(i)
					// Only collect methods actually declared on this type (skip promoted embedded methods).
					if sel.Obj().Pkg() != pkg.Pkg {
						continue
					}
					fn := prog.MethodValue(sel)
					collect(fn)
				}
			}
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Name < results[j].Name
	})
	return results, nil
}

func extractProfile(fset *token.FileSet, fn *ssa.Function) FunctionProfile {
	pos := fset.Position(fn.Pos())
	profile := FunctionProfile{
		Name:     fn.RelString(nil),
		Position: fmt.Sprintf("%s:%d", pos.Filename, pos.Line),
	}

	sideEffects := make(map[string]struct{})
	dynamicCalls := make(map[string]struct{})
	mutatedGlobals := make(map[string]struct{})

	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			switch v := instr.(type) {
			case *ssa.Call:
				classifyCall(&v.Call, sideEffects, dynamicCalls)

			case *ssa.Go:
				profile.Goroutines++
				classifyCall(&v.Call, sideEffects, dynamicCalls)

			case *ssa.Defer:
				classifyCall(&v.Call, sideEffects, dynamicCalls)

			case *ssa.Send:
				profile.ChannelSends++

			case *ssa.Panic:
				profile.Panics++

			case *ssa.Store:
				if g, ok := v.Addr.(*ssa.Global); ok {
					mutatedGlobals[g.RelString(nil)] = struct{}{}
				}
				if fa, ok := v.Addr.(*ssa.FieldAddr); ok {
					if param, ok := fa.X.(*ssa.Parameter); ok {
						if len(fn.Params) > 0 && param == fn.Params[0] && fn.Signature.Recv() != nil {
							profile.MutatesReceiver = true
						}
					}
				}
			}
		}
	}

	profile.SideEffects = mapToSortedSlice(sideEffects)
	profile.DynamicCalls = mapToSortedSlice(dynamicCalls)
	profile.MutatedGlobals = mapToSortedSlice(mutatedGlobals)
	return profile
}

func classifyCall(call *ssa.CallCommon, sideEffects, dynamicCalls map[string]struct{}) {
	if call.IsInvoke() {
		recvType := call.Value.Type().String()
		dynamicCalls[fmt.Sprintf("(%s).%s", recvType, call.Method.Name())] = struct{}{}
		return
	}

	callee := call.StaticCallee()
	if callee == nil || callee.Pkg == nil || callee.Pkg.Pkg == nil {
		return
	}

	pkgPath := callee.Pkg.Pkg.Path()
	for _, prefix := range sideEffectPrefixes {
		if pkgPath == prefix || strings.HasPrefix(pkgPath, prefix) {
			sideEffects[callee.RelString(nil)] = struct{}{}
			return
		}
	}
}

func mapToSortedSlice(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
*/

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
	tmpDir, err := os.MkdirTemp("", "ssadiff-*")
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
