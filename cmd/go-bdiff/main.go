package main

import (
	"flag"
	"fmt"
	"os"

	"gtihub.com/nkrasnov/go-bdiff/internal/git"
	"gtihub.com/nkrasnov/go-bdiff/internal/rank"
	"gtihub.com/nkrasnov/go-bdiff/internal/report"
	gossa "gtihub.com/nkrasnov/go-bdiff/internal/ssa"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "diff":
		runDiff(os.Args[2:])
	case "scan":
		runScan(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func runDiff(args []string) {
	fs := flag.NewFlagSet("diff", flag.ExitOnError)
	repoDir := fs.String("repo", ".", "Path to git repository")
	baseRef := fs.String("base", "HEAD~1", "Base git revision")
	headRef := fs.String("head", "HEAD", "Head git revision")
	pattern := fs.String("pkg", "./...", "Go package pattern to analyze")
	format := fs.String("format", "text", "Output format: text or markdown")
	fs.Parse(args)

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

	baseProfiles, err := gossa.AnalyzeDir(baseDir, *pattern)
	if err != nil {
		fatalf("analyze base: %v", err)
	}

	headProfiles, err := gossa.AnalyzeDir(headDir, *pattern)
	if err != nil {
		fatalf("analyze head: %v", err)
	}

	findings := rank.Diff(baseProfiles, headProfiles)
	title := fmt.Sprintf("PR Behavioral Risk Triage (%s -> %s)", *baseRef, *headRef)
	render(title, findings, *format)
}

func runScan(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	dir := fs.String("dir", ".", "Path to Go module directory")
	pattern := fs.String("pkg", "./...", "Go package pattern to analyze")
	format := fs.String("format", "text", "Output format: text or markdown")
	fs.Parse(args)

	profiles, err := gossa.AnalyzeDir(*dir, *pattern)
	if err != nil {
		fatalf("scan failed: %v", err)
	}

	findings := rank.Scan(profiles)
	title := fmt.Sprintf("Codebase Behavioral Hotspot Audit (%s)", *pattern)
	render(title, findings, *format)
}

func render(title string, findings []rank.Finding, format string) {
	switch format {
	case "markdown", "md":
		report.PrintMarkdown(os.Stdout, title, findings)
	case "text":
		report.PrintText(os.Stdout, title, findings)
	default:
		fatalf("unknown format %q (expected text or markdown)", format)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage:
  ssadiff diff -repo . -base main -head HEAD [-pkg ./...] [-format text|markdown]
  ssadiff scan -dir . [-pkg ./...] [-format text|markdown]`)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
