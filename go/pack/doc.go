// Package pack validates and interprets layout packs (spec 6, 7) and gives clients everything they
// need to render a screen WITHOUT implementing any protocol logic: they receive evaluated props.
//
// # Shape of the API (stable; clients build against it)
//
//	p, err := pack.Parse(bytes, pack.Options{...})   // whole-or-nothing validation (spec 10.2 rule 3)
//	scr := p.Screens["operations"]                    // or pack.Builtin("std.operations")
//	env := &pack.Env{Docs: ui.Docs, UI: uiState}      // current data documents + the screen's $ui state
//	tree := scr.Bind(env, caps)                       // *BoundNode tree: visible flags, evaluated props,
//	                                                  // widget fallbacks applied for caps
//	... render tree; on a widget event:
//	res := node.Perform(event, value, env, uiState, client, now)   // action path -> session.Command + echo
//
// Rendering rules for a BoundNode: skip it when !Visible; draw Widget with Props (all values are
// plain Go/JSON values, bindings already evaluated, tokens still symbolic unless you resolve them
// with Tokens); lay out Children by Layout. Re-Bind when Env.Docs or UI changed (cheap; evaluation
// is budgeted, see Env.Budget). Sprites: Pack.Sprites[id].Evaluate(env) gives the zone tints and
// glow intensities (0..1) to hand to the rasteriser or Canvas2D, Sprite.Resolve(tokens) gives
// the rasteriser input with @tokens replaced by colours.
//
// Built-in screens (spec 6.11, 2.3.1): pack.Builtin("std.operations") etc. are ordinary packs
// embedded in the module; every client starts with them and falls back to them (spec 16.6).
package pack
