// Command genstd regenerates go/pack/builtin/std.json (the embedded built-in screens) from the
// reference packs. Run from go/:  go run ./cmd/genstd
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/itsnotyoutoday/cmcp/internal/stdpack"
)

func main() {
	root := flag.String("root", "..", "cmcp repository root")
	out := flag.String("out", "pack/builtin/std.json", "output file")
	flag.Parse()
	b, err := stdpack.Build(*root+"/examples/packs/fspace-std/pack.json", *root+"/examples/packs/fspace-crew/pack.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes)\n", *out, len(b))
}
