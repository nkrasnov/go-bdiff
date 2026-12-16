package ssa

import (
	"go/token"
	"go/types"

	"golang.org/x/tools/go/ssa"
)

// entrypointLabel returns a short label if fn is a program entrypoint:
// the process main, an HTTP handler, a gRPC method handler, a CLI command,
// or an exported function. It returns "" otherwise.
func entrypointLabel(fn *ssa.Function) string {
	if fn == nil || fn.Pkg == nil || fn.Pkg.Pkg == nil {
		return ""
	}
	if fn.Pkg.Pkg.Name() == "main" && fn.Name() == "main" {
		return "main"
	}
	sig := fn.Signature
	if isHTTPHandler(sig) {
		return "http"
	}
	if isGRPCHandler(sig) {
		return "grpc"
	}
	if isCLICommand(sig) {
		return "cli"
	}
	if token.IsExported(fn.Name()) {
		return "exported"
	}
	return ""
}

// isHTTPHandler reports whether sig is func(..., http.ResponseWriter, *http.Request),
// covering both free functions and methods (whose receiver is the first param).
// This contract covers stdlib net/http and every router that registers an http.Handler.
func isHTTPHandler(sig *types.Signature) bool {
	p := sig.Params()
	if p.Len() < 2 || sig.Results().Len() != 0 {
		return false
	}
	return namedInPkg(p.At(p.Len()-2).Type(), "net/http", "ResponseWriter") &&
		namedInPkg(p.At(p.Len()-1).Type(), "net/http", "Request")
}

// isGRPCHandler reports whether sig is the generated gRPC unary handler wrapper:
//
//	func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error)
func isGRPCHandler(sig *types.Signature) bool {
	p := sig.Params()
	if p.Len() != 4 || sig.Results().Len() != 2 {
		return false
	}
	if !namedInPkg(p.At(1).Type(), "context", "Context") {
		return false
	}
	return namedInPkg(p.At(3).Type(), "google.golang.org/grpc", "UnaryServerInterceptor")
}

// isCLICommand reports whether sig is a cobra Run/RunE or urfave/cli Action function.
func isCLICommand(sig *types.Signature) bool {
	p := sig.Params()
	if p.Len() == 2 && sig.Results().Len() <= 1 &&
		namedInPkg(p.At(0).Type(), "github.com/spf13/cobra", "Command") {
		return true
	}
	if p.Len() == 1 && sig.Results().Len() == 1 &&
		namedInPkg(p.At(0).Type(), "github.com/urfave/cli/v2", "Context") {
		return true
	}
	return false
}

// namedInPkg reports whether t is a named type (or pointer to one) in pkgPath with the given name.
func namedInPkg(t types.Type, pkgPath, name string) bool {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := n.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == pkgPath && obj.Name() == name
}
