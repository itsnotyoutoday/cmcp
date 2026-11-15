// dump_layout: binds every screen of a pack with the Go core (pack.Bind, Caps{Class: cell|gpu}) and prints the arrangement
// as text: usage: dump_layout <pack.json> <screen|all> <cell|gpu>
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/itsnotyoutoday/cmcp/pack"
)

func dump(b *pack.BoundNode, d int) {
	if b == nil || !b.Visible {
		return
	}
	id := b.Node.ID
	w := b.Widget
	if w == "label" && b.Props["text"] == "" {
		w = "box"
	}
	var lay []string
	if b.Layout.Dir != "" {
		lay = append(lay, "dir="+b.Layout.Dir)
	}
	if b.Layout.Weight != 0 {
		lay = append(lay, fmt.Sprintf("w=%g", b.Layout.Weight))
	}
	if b.Layout.Size != 0 {
		lay = append(lay, fmt.Sprintf("size=%g", b.Layout.Size))
	}
	txt := ""
	if s, ok := b.Props["text"].(string); ok && s != "" && len(s) < 40 {
		txt = " \"" + s + "\""
	}
	if w == "box" || b.Node.Widget != "label" || id != "" || len(lay) > 0 {
		fmt.Printf("%s%s %s %s%s\n", strings.Repeat("  ", d), w, id, strings.Join(lay, " "), txt)
	}
	if d < 3 {
		for _, c := range b.Children {
			dump(c, d+1)
		}
	}
}

func main() {
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	p, err := pack.Parse(raw, pack.Options{})
	if err != nil {
		fmt.Println("PARSE ERROR:", err)
		os.Exit(1)
	}
	names := []string{}
	for k := range p.Screens {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, n := range names {
		if os.Args[2] != "all" && os.Args[2] != n {
			continue
		}
		fmt.Printf("== %s [%s]\n", n, os.Args[3])
		dump(p.Screens[n].Bind(&pack.Env{}, pack.Caps{Class: os.Args[3]}), 0)
	}
}
