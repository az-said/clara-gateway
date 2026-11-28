// Command canary generates the CI canary set and scans captured
// agent-bound traffic (and the repository) for leaks of it.
//
//	canary gen    -seed S -count N -out testdata/canaries.json
//	canary verify -canaries testdata/canaries.json
//	canary variants -canaries testdata/canaries.json [-id name-1]
//	canary scan   -canaries testdata/canaries.json [-exclude P]... PATH...
//
// `scan` exits 0 when nothing is found, 2 on any hit, 1 on error. It is the
// CI gate described in spec §9.2.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"

	"github.com/az-said/clara-gateway/internal/canary"
)

type multiFlag []string

func (m *multiFlag) String() string     { return fmt.Sprint([]string(*m)) }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "gen":
		err = cmdGen(os.Args[2:])
	case "verify":
		err = cmdVerify(os.Args[2:])
	case "variants":
		err = cmdVariants(os.Args[2:])
	case "scan":
		code := cmdScan(os.Args[2:])
		os.Exit(code)
	default:
		usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "canary:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: canary gen|verify|variants|scan [flags] [paths]")
}

func cmdGen(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ExitOnError)
	seed := fs.String("seed", "clara-ci", "deterministic seed")
	count := fs.Int("count", 3, "number of synthetic identities")
	out := fs.String("out", "testdata/canaries.json", "output file")
	_ = fs.Parse(args)
	s := canary.Generate(*seed, *count)
	if err := s.Save(*out); err != nil {
		return err
	}
	fmt.Printf("wrote %d canaries (%d identities) to %s\n", len(s.Items), *count, *out)
	return nil
}

func cmdVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	path := fs.String("canaries", "testdata/canaries.json", "canary file")
	_ = fs.Parse(args)
	s, err := canary.Load(*path)
	if err != nil {
		return err
	}
	want := canary.Generate(s.Seed, s.Count)
	if s.Version != canary.CurrentVersion {
		return fmt.Errorf("%s has version %d, generator is %d; regenerate", *path, s.Version, canary.CurrentVersion)
	}
	if !reflect.DeepEqual(want.Items, s.Items) {
		return fmt.Errorf("%s does not match generator output for seed %q; regenerate with `canary gen`", *path, s.Seed)
	}
	fmt.Printf("%s: %d canaries verified against seed %q\n", *path, len(s.Items), s.Seed)
	return nil
}

func cmdVariants(args []string) error {
	fs := flag.NewFlagSet("variants", flag.ExitOnError)
	path := fs.String("canaries", "testdata/canaries.json", "canary file")
	id := fs.String("id", "", "only this canary id")
	asJSON := fs.Bool("json", false, "JSON output")
	_ = fs.Parse(args)
	s, err := canary.Load(*path)
	if err != nil {
		return err
	}
	var vs []canary.Variant
	for _, c := range s.Sorted() {
		if *id != "" && c.ID != *id {
			continue
		}
		vs = append(vs, canary.Variants(c)...)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(vs)
	}
	for _, v := range vs {
		if v.Digits != "" {
			fmt.Printf("%-12s %-16s %q (digits %s)\n", v.CanaryID, v.Type, v.Text, v.Digits)
		} else {
			fmt.Printf("%-12s %-16s %q\n", v.CanaryID, v.Type, v.Text)
		}
	}
	return nil
}

func cmdScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	path := fs.String("canaries", "testdata/canaries.json", "canary file")
	var exclude multiFlag
	fs.Var(&exclude, "exclude", "path prefix or basename glob to skip (repeatable)")
	quiet := fs.Bool("q", false, "only print hits")
	_ = fs.Parse(args)
	paths := fs.Args()
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, "scan: at least one path required")
		return 1
	}
	s, err := canary.Load(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "canary:", err)
		return 1
	}
	// The canary file itself is always excluded.
	exclude = append(exclude, *path, ".git", "node_modules", "target")
	sc := canary.NewScanner(s)
	hits, files, err := sc.ScanPaths(paths, exclude)
	if err != nil {
		fmt.Fprintln(os.Stderr, "canary:", err)
		return 1
	}
	for _, h := range hits {
		fmt.Println(h.String())
	}
	if len(hits) > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: %d canary hit(s) in %d file(s) scanned. A real value from the session vault reached an agent-bound surface (invariant I1).\n", len(hits), files)
		return 2
	}
	if !*quiet {
		fmt.Printf("OK: no canaries in %d file(s) (%d variants checked)\n", files, len(canary.AllVariants(s)))
	}
	return 0
}
