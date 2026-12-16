// Package fixtures contains small functions used as test inputs for the SSA
// signal profiler. It lives under testdata, so it is not part of the module's
// normal ./... build.
package fixtures

import (
	"fmt"
	"net/http"
)

var globalCounter int

type box struct{ n int }

func mayFail() (string, error) { return "", nil }

// SwallowedError calls a function returning an error and drops the error.
func SwallowedError() {
	s, _ := mayFail()
	_ = s
}

// LoopGoroutine spawns a goroutine inside a loop body.
func LoopGoroutine(items []int) {
	for range items {
		go func() {}()
	}
}

// SpawnGoroutine spawns a single goroutine.
func SpawnGoroutine() {
	go func() {}()
}

// ChannelSend sends on a channel.
func ChannelSend(ch chan int) {
	ch <- 1
}

// StateMutation writes to a struct field and a global.
func StateMutation(b *box) {
	b.n = 1
	globalCounter = 2
}

// MapUpdate writes to a map.
func MapUpdate(m map[string]int) {
	m["k"] = 1
}

// PanicSite panics.
func PanicSite() {
	panic("boom")
}

// ExternalCall calls a function from another package.
func ExternalCall() {
	fmt.Println("external")
}

// Branchy contains many conditional branches.
func Branchy(x int) int {
	if x == 0 {
		x++
	}
	if x == 1 {
		x++
	} else {
		x--
	}
	if x == 2 {
		x++
	}
	if x == 3 {
		x++
	}
	if x == 4 {
		x++
	}
	if x == 5 {
		x++
	}
	if x == 6 {
		x++
	}
	if x == 7 {
		x++
	}
	if x == 8 {
		x++
	}
	if x == 9 {
		x++
	}
	return x
}

// CloneA and CloneB are structurally identical; used to verify the structural
// fingerprint is name-independent (rename tolerance).
func CloneA(x int) int {
	if x > 3 {
		return x
	}
	return -x
}

func CloneB(x int) int {
	if x > 3 {
		return x
	}
	return -x
}

// HTTPHandler is a free-function HTTP handler (entrypoint by signature).
func HTTPHandler(w http.ResponseWriter, r *http.Request) {}

// Server holds handler methods used to test method-based entrypoint detection.
type Server struct{}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {}

func (s *Server) format(n int) string {
	if n > 0 {
		return fmt.Sprintf("%d: positive", n)
	}
	return fmt.Sprintf("%d: non-positive", n)
}
