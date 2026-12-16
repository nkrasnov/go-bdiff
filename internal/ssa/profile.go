package ssa

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/token"
	"go/types"
	"path/filepath"

	"golang.org/x/tools/go/ssa"
)

// ValueFact identifies a value-bearing instruction for cross-revision diffing.
type ValueFact struct {
	ID  string // normalized identity, e.g. "const:untyped int:50" or "binop:>"
	Pos string // file:line
}

// ImpactBand is the architectural centrality band of a function's package,
// derived from in-repo import fan-in.
type ImpactBand string

const (
	ImpactLeaf       ImpactBand = "leaf"
	ImpactShared     ImpactBand = "shared"
	ImpactHub        ImpactBand = "hub"
	ImpactFoundation ImpactBand = "foundation"
)

// impactBand maps an import fan-in count to a centrality band.
func impactBand(fanIn int) ImpactBand {
	switch {
	case fanIn >= 20:
		return ImpactFoundation
	case fanIn >= 6:
		return ImpactHub
	case fanIn >= 2:
		return ImpactShared
	default:
		return ImpactLeaf
	}
}

type FuncProfile struct {
	ID             string
	Name           string
	PkgPath        string
	FilePos        string
	IsExported     bool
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
	EntrypointKind string               // "" or "main"/"http"/"grpc"/"cli"/"exported"
	Impact         ImpactBand           // architectural centrality band
	Fingerprint    string               // structural identity, stable under rename/move
	ValueFacts     map[string]ValueFact // value-bearing instructions (constants, operators)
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
		ExternalCalls: map[string]int{},
		EntrypointKind: entrypointLabel(fn),
		ValueFacts:    map[string]ValueFact{},
		Fingerprint:   structuralFingerprint(fn),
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
				if !localAddr(v.Addr) {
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
			case *ssa.BinOp:
				id := "binop:" + v.Op.String()
				if _, ok := prof.ValueFacts[id]; !ok {
					prof.ValueFacts[id] = ValueFact{ID: id, Pos: posOf(prog, v)}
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
				if returnsError(v.Type()) && !isErrorChecked(v) && !isBenignErrorCall(v) {
					prof.SwallowedErrs++
				}
			}

			// Constants are values, not instructions, so capture them from
			// whatever instruction consumes them as an operand.
			for _, r := range instr.Operands(nil) {
				if r == nil || *r == nil {
					continue
				}
				if c, ok := (*r).(*ssa.Const); ok && c != nil && c.Value != nil {
					id := "const:" + c.Type().String() + ":" + c.Value.String()
					if _, ok := prof.ValueFacts[id]; !ok {
						prof.ValueFacts[id] = ValueFact{ID: id, Pos: posOf(prog, instr)}
					}
				}
			}
		}
	}
	return prof
}

func posOf(prog *ssa.Program, instr ssa.Instruction) string {
	p := prog.Fset.Position(instr.Pos())
	if !p.IsValid() {
		return "unknown:0"
	}
	return fmt.Sprintf("%s:%d", filepath.Base(p.Filename), p.Line)
}

// localAddr reports whether addr is rooted in an ssa.Alloc — function-local
// scratch memory (locals, varargs arrays, freshly built structs) — rather than
// an external location such as a parameter field, a global, or a dereference.
func localAddr(addr ssa.Value) bool {
	switch a := addr.(type) {
	case *ssa.Alloc:
		return true
	case *ssa.IndexAddr:
		return localAddr(a.X)
	case *ssa.FieldAddr:
		return localAddr(a.X)
	default:
		return false
	}
}

func structuralFingerprint(fn *ssa.Function) string {
	h := sha256.New()
	sig := fn.Signature
	fmt.Fprintf(h, "params=%d results=%d\n", sig.Params().Len(), sig.Results().Len())
	for i := 0; i < sig.Params().Len(); i++ {
		fmt.Fprintf(h, "p:%s\n", sig.Params().At(i).Type().String())
	}
	for i := 0; i < sig.Results().Len(); i++ {
		fmt.Fprintf(h, "r:%s\n", sig.Results().At(i).Type().String())
	}
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			fmt.Fprintf(h, "%T\n", instr)
		}
		fmt.Fprintln(h, "--")
	}
	return hex.EncodeToString(h.Sum(nil))
}

func isLoopBlock(b *ssa.BasicBlock) bool {
	for _, succ := range b.Succs {
		if succ.Dominates(b) {
			return true
		}
	}
	return false
}

var benignErrorCallees = map[string]bool{
	"fmt.Print":                      true,
	"fmt.Printf":                     true,
	"fmt.Println":                    true,
	"fmt.Fprint":                     true,
	"fmt.Fprintf":                    true,
	"fmt.Fprintln":                   true,
	"(*bytes.Buffer).Write":          true,
	"(*bytes.Buffer).WriteByte":      true,
	"(*bytes.Buffer).WriteRune":      true,
	"(*bytes.Buffer).WriteString":    true,
	"(*strings.Builder).Write":       true,
	"(*strings.Builder).WriteByte":   true,
	"(*strings.Builder).WriteRune":   true,
	"(*strings.Builder).WriteString": true,
}

func isBenignErrorCall(call *ssa.Call) bool {
	callee := call.Call.StaticCallee()
	if callee == nil {
		return false
	}
	return benignErrorCallees[callee.RelString(nil)]
}

var errIface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

func isErrorType(t types.Type) bool {
	if t == nil {
		return false
	}
	if types.Identical(t, types.Universe.Lookup("error").Type()) {
		return true
	}
	return types.Implements(t, errIface)
}

func returnsError(t types.Type) bool {
	if isErrorType(t) {
		return true
	}
	if tup, ok := t.(*types.Tuple); ok {
		for i := 0; i < tup.Len(); i++ {
			if isErrorType(tup.At(i).Type()) {
				return true
			}
		}
	}
	return false
}

func isErrorChecked(call *ssa.Call) bool {
	// Case 1: Single error return
	if isErrorType(call.Type()) {
		return hasErrorConsumer(call)
	}

	// Case 2: Tuple return (e.g. (T, error))
	refs := call.Referrers()
	if refs == nil {
		return false
	}
	for _, r := range *refs {
		if ext, ok := r.(*ssa.Extract); ok && isErrorType(ext.Type()) {
			return hasErrorConsumer(ext)
		}
	}
	return false
}

func hasErrorConsumer(v ssa.Value) bool {
	refs := v.Referrers()
	if refs == nil {
		return false
	}
	for _, r := range *refs {
		switch r.(type) {
		case *ssa.DebugRef:
			// Ignore debug metadata; keep checking real referrers
			continue
		default:
			// Any real SSA instruction consuming the error value
			// (BinOp, If, Return, Phi, Call, Store, MakeInterface, Send, Panic, FieldAddr, etc.)
			return true
		}
	}
	return false
}
