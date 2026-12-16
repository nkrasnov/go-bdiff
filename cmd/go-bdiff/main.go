package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/nkrasnov/go-bdiff"
	"github.com/nkrasnov/go-bdiff/internal/git"
	"gopkg.in/yaml.v3"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "diff":
		os.Exit(runDiff(os.Args[2:]))
	case "scan":
		os.Exit(runScan(os.Args[2:]))
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func runDiff(args []string) int {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	repoDir := fs.String("repo", ".", "Path to git repository")
	baseRef := fs.String("base", "HEAD~1", "Base git revision")
	headRef := fs.String("head", "HEAD", "Head git revision")
	pattern := fs.String("pkg", "./...", "Go package pattern to analyze")
	format := fs.String("format", "text", "Output format: text or markdown")
	gate := fs.String("gate", "", "Gate tier (off, skim, verify, must); overrides .go-bdiff.yml")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}

	gateTier, err := resolveGate(*repoDir, *gate)
	if err != nil {
		fatalf("%v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	baseDir, cleanupBase, err := git.CreateWorktree(*repoDir, *baseRef)
	if err != nil {
		fatalf("base worktree: %v", err)
	}
	defer cleanupBase()

	headDir, cleanupHead, err := git.CreateWorktree(*repoDir, *headRef)
	if err != nil {
		fatalf("head worktree: %v", err)
	}
	defer cleanupHead()

	base, err := bdiff.Load(ctx, baseDir, *pattern)
	if err != nil {
		fatalf("analyze base: %v", err)
	}

	head, err := bdiff.Load(ctx, headDir, *pattern)
	if err != nil {
		fatalf("analyze head: %v", err)
	}

	findings, err := bdiff.Diff(ctx, base, head)
	if err != nil {
		fatalf("diff: %v", err)
	}

	fmt.Fprintf(os.Stdout, "Comparing %s -> %s\n", *baseRef, *headRef)
	if err := bdiff.Write(os.Stdout, bdiff.Format(*format), findings); err != nil {
		fatalf("%v", err)
	}
	return gateExit(gateTier, findings)
}

func runScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dir := fs.String("dir", ".", "Path to Go module directory")
	pattern := fs.String("pkg", "./...", "Go package pattern to analyze")
	format := fs.String("format", "text", "Output format: text or markdown")
	gate := fs.String("gate", "", "Gate tier (off, skim, verify, must); overrides .go-bdiff.yml")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}

	gateTier, err := resolveGate(*dir, *gate)
	if err != nil {
		fatalf("%v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	snap, err := bdiff.Load(ctx, *dir, *pattern)
	if err != nil {
		fatalf("scan failed: %v", err)
	}

	findings, err := bdiff.Scan(ctx, snap)
	if err != nil {
		fatalf("scan: %v", err)
	}

	if err := bdiff.Write(os.Stdout, bdiff.Format(*format), findings); err != nil {
		fatalf("%v", err)
	}
	return gateExit(gateTier, findings)
}

// config is the subset of .go-bdiff.yml that the CLI understands.
type config struct {
	Gate string `yaml:"gate"`
}

// resolveGate determines the effective gate tier from the flag (highest
// priority) and the config file. It returns "" when gating is disabled.
func resolveGate(dir, flagGate string) (bdiff.Tier, error) {
	s := flagGate
	if s == "" {
		cfg, err := loadConfig(dir)
		if err != nil {
			return "", err
		}
		s = cfg.Gate
	}
	switch s {
	case "", "off":
		return "", nil
	case "skim":
		return bdiff.TierSkim, nil
	case "verify":
		return bdiff.TierVerify, nil
	case "must":
		return bdiff.TierMustReview, nil
	default:
		return "", fmt.Errorf("invalid gate %q (expected off, skim, verify, or must)", s)
	}
}

func loadConfig(dir string) (config, error) {
	data, err := os.ReadFile(filepath.Join(dir, ".go-bdiff.yml"))
	if err != nil {
		if os.IsNotExist(err) {
			return config{}, nil
		}
		return config{}, err
	}
	var c config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return config{}, fmt.Errorf("parse .go-bdiff.yml: %w", err)
	}
	return c, nil
}

// gateExit returns 2 if any finding meets or exceeds the gate tier, else 0.
func gateExit(gate bdiff.Tier, findings []bdiff.Finding) int {
	if gate == "" {
		return 0
	}
	for _, f := range findings {
		if f.Tier.Rank() >= gate.Rank() {
			return 2
		}
	}
	return 0
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage:
  go-bdiff diff -repo . -base main -head HEAD [-pkg ./...] [-format text|markdown] [-gate off|skim|verify|must]
  go-bdiff scan -dir . [-pkg ./...] [-format text|markdown] [-gate off|skim|verify|must]`)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
