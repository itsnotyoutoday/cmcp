package pack

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed builtin/std.json
var stdPackJSON []byte

var (
	builtinOnce sync.Once
	builtinPack *Pack
	builtinErr  error
)

// BuiltinPack returns the embedded pack that holds the built-in std.* screens (spec 2.3.1, 6.11).
// Its screens are addressed as "std.<name>" through Builtin.
func BuiltinPack() *Pack {
	builtinOnce.Do(func() {
		builtinPack, builtinErr = Parse(stdPackJSON, Options{})
		if builtinErr != nil {
			panic("pack: embedded std pack invalid: " + builtinErr.Error())
		}
		builtinPack.Builtin = true
	})
	return builtinPack
}

// Builtin returns a built-in screen by id ("std.operations", "std.sensors", ...) or nil.
func Builtin(id string) *Screen {
	if !strings.HasPrefix(id, "std.") {
		return nil
	}
	return BuiltinPack().Screens[strings.TrimPrefix(id, "std.")]
}

// BuiltinScreenIDs lists the built-in screen ids ("std.damage", ...), sorted.
func BuiltinScreenIDs() []string {
	var out []string
	for _, id := range BuiltinPack().ScreenIDs {
		out = append(out, "std."+id)
	}
	return out
}
