package ssa

import (
	"fmt"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/ssa"
)

type SignalLoc struct {
	File string
	Line int
	Note string // optional detail, e.g., callee name
}

func (s SignalLoc) String() string {
	if s.Note != "" {
		return fmt.Sprintf("%s:%d (%s)", s.File, s.Line, s.Note)
	}
	return fmt.Sprintf("%s:%d", s.File, s.Line)
}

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
		ExternalCalls: map[string]int{},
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
				if returnsError(v.Type()) && !isErrorChecked(v) && !isBenignErrorCall(v) {
					prof.SwallowedErrs++
				}
			}
		}
	}
	return prof
}

func locOf(prog *ssa.Program, instr ssa.Instruction, note string) SignalLoc {
	p := prog.Fset.Position(instr.Pos())
	if !p.IsValid() {
		return SignalLoc{File: "unknown", Line: 0, Note: note}
	}
	return SignalLoc{
		File: filepath.Base(p.Filename),
		Line: p.Line,
		Note: note,
	}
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
