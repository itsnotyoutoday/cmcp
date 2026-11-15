// Package cmcp is the shared Go core of the CobraMUSH Client Protocol (CMCP).
//
// Policy (spec chapter 12.3): protocol parsing and CMCP logic live here, once;
// the two clients (gtf, SquatClient) only render and wire user input. Nothing in
// this module depends on either client.
//
// Layout of the module:
//
//	frame    GMCP subnegotiation framing (spec 1.4): IAC doubling, limits, malformed input
//	msg      typed CMCP messages (spec 2-5, 8, 9); hand-written, schema-checked by tests
//	data     JSON Merge Patch (RFC 7386), per-package document store with seq/epoch/resync (spec 3.2)
//	session  client and server endpoint state machines, console and context stack, commands, UI model (spec 1.6, 2, 3, 4, 16)
//	pack     layout pack validation, expression language, sprites, views, viewscreen maths (spec 6, 7)
//	audio    sound resolution order, era selection, recipe values, mulberry32 (spec 9; no rendering)
//	fetch    inline chunk reassembly, origin-pinned HTTPS fetch, content-addressed cache, signatures (spec 8)
//	schema   embedded JSON Schemas + a stdlib JSON Schema validator (packs are validated with it)
//	crew     order/request and role-roster state machines of chapter 18 (reference for the vectors)
//	raster   gtf's vector rasteriser (cells, half-blocks), importable
//	cmd/cmcp-conform  runs every file of conformance/*.json against these packages
//
// Typical client wiring (see package session for the details):
//
//	c := session.NewClient(session.Config{Name: "gtf", Version: "1", Kind: "tty", ...})
//	dec := frame.NewDecoder(c.MaxBody())            // or let the telnet layer hand over bodies
//	c.TelnetEvent(session.WillGMCP, now)            // on IAC WILL 201
//	for _, r := range dec.Feed(bytes) { c.Receive(now, r) }
//	out := c.Drain()                                // frames to send, UI notifications
//	ui := c.UI()                                    // render from this immutable snapshot
//
// Everything is deterministic given the injected clock, so the conformance
// runner and the unit tests need no sleeping.
package cmcp
