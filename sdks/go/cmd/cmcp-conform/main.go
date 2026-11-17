// Command cmcp-conform runs every vector file of the CMCP conformance suite against the Go core
// and prints a pass/fail table. Exit status 0 only when every vector passes.
//
//	go run ./cmd/cmcp-conform [-root ../] [-v]
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/itsnotyoutoday/cmcp/sdks/go/internal/conform"
)

func main() {
	root := flag.String("root", "../..", "the cmcp repository root (holds conformance/)")
	verbose := flag.Bool("v", false, "list every case")
	gen := flag.Bool("gen-signatures", false, "print conformance/signatures.json (Ed25519 vectors) to stdout and exit")
	flag.Parse()
	if *gen {
		b, err := conform.GenerateSignatures()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(string(b))
		return
	}
	cases := conform.Run(*root)
	cases = append(cases, conform.RunV2(*root)...)
	fmt.Print(conform.Table(cases))
	if *verbose {
		for _, c := range cases {
			state := "ok  "
			if !c.Pass {
				state = "FAIL"
			}
			fmt.Printf("%s %s: %s\n", state, c.File, c.Name)
		}
	}
	if !conform.OK(cases) {
		os.Exit(1)
	}
}
