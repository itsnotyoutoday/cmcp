// Package session holds the CMCP endpoint state machines and the UI model the clients render.
//
// # Client
//
// A Client is one connection's CMCP state (spec 1.6 client table, 2, 3, 4, 16). It is a pure
// state machine around an injected clock: you feed it events, it hands back frames to send and
// notifications, and it maintains a UI model. It is safe for concurrent use (one mutex); UI()
// returns an immutable snapshot, so a render goroutine never blocks the network goroutine.
//
// Events in (spec 14.2):
//
//	TelnetEvent(WillGMCP|WontGMCP|DontGMCP|DoGMCP)    option state of telnet option 201
//	Receive(now, frame.Frame)                         one decoded GMCP frame from the game
//	ReceiveError(now, *frame.Error)                   a malformed frame (counted for protocol_error)
//	Tick(now)                                         timers: resync retries, command timeouts
//	Command / Subscribe / Unsubscribe / Say           user actions
//	SetCapabilities / SetPackCache / PackAvailable    local changes that re-trigger Hello or screens
//
// Events out:
//
//	Drain() Output   frames to write to the game (already addressed by package name), UI
//	                 notifications (Note), sound requests (SoundRequest)
//	UI() *UI         the model: active screen, merged data documents, console state, ...
//
// Frames in Output carry package + JSON payload; encode them with frame.Encode and write the
// bytes through the telnet layer (SquatClient: telnet.GMCP(pkg, json), gtf: its gmcp handler).
//
// # Server
//
// Server is the server-side endpoint (gating, offer, Hello validation, Welcome, Cmd processing
// order of spec 4.3, idempotence, rate limits). The Evennia PoC and CobraMUSH do not use it;
// it exists so every client behaviour can be tested end to end in Go, and for the squatter,
// which is a server to its peers (see IDMap).
package session
