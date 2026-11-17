// Command genstd regenerates go/pack/builtin/std.json (the embedded built-in screens) from the
// reference packs. Run from go/:  go run ./cmd/genstd
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/itsnotyoutoday/cmcp/sdks/go/internal/stdpack"
)

func main() {
	root := flag.String("root", "../..", "cmcp repository root")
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
	themes, err := stdpack.Themes(*root + "/examples/themes")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.MkdirAll("theme/builtin", 0o755)
	for name, tb := range themes {
		if err := os.WriteFile("theme/builtin/"+name, tb, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Printf("wrote %d built-in themes\n", len(themes))
}
