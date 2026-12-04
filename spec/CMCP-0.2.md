# CMCP 0.2: the master specification

**Edition: 0.2 (alpha, in active development).** This document is the single description of CMCP as it is *now*. It stands alone: you do not need any other chapter to understand the protocol's shape, and nothing here is explained by reference to an older edition. It always describes the current state; when the protocol changes, this document changes with it.

CMCP is pre-1.0 on purpose. The version is **0.2**, and it will not call itself 1.0 until the design has stopped moving. Expect changes between 0.x editions; the rules for how they are announced are in part 12.

> **Naming status (decision pending).** Until now the code, the wire and the older documents called this generation "CMCP 2" (`Cobra 2`, `proto: [2]`). That is the same protocol as this document's 0.2. The rename of the **wire tokens** is planned for the next SquatClient and gtf releases (part 12.4); until those ship, the wire still says `Cobra 2`. Everything else in this document is current.

**Reading order.** Part 1 is what CMCP is. Parts 2 to 4 are the foundation (GMCP, negotiation, the session). Parts 5 to 9 are the model (definition, scopes, contexts, layouts, data, commands). Parts 10 to 12 are content delivery, presentation and safety. Part 13 is optional extensions (file sharing). Part 14 maps the detailed reference chapters that are still separate files.

---

## 1. What CMCP is

CMCP (Cobra MUD Client Protocol) lets a text game (a MUD, MUSH, MUX or any telnet game) describe **graphical and interactive screens** to a client, without giving up the text game.

- The game keeps working as plain text. The text pane and typed commands never go away. A client that does not speak CMCP never receives a CMCP message.
- The game sends **data** (numbers, lists, state) and says **what to show** (a screen made of widgets). The client turns that into real screens: consoles, gauges, radar, panels, sounds.
- A click is a command. Anything a player can click runs the same verb the player could type, and the game decides every request.
- One game, several clients. The game describes a screen once; a terminal client and a graphical client each draw it their own way.
- Everything runs inside **GMCP**, an existing telnet subnegotiation that most MU* clients already understand. CMCP adds no new telnet option.

Roles: the **game** (server), the **client** (gtf, SquatClient, others), and optionally a **squatter** (a bridge that owns the game connection and lets several clients attach, part 4.5).

Non-goals: CMCP does not run code from the game on the client, does not replace the game's text, and does not move files between players (that is an optional extension, part 13).

---

## 2. The carrier: telnet and GMCP

### 2.1 Layers

| Layer | What | CMCP's relation |
|---|---|---|
| 0 | TCP, optionally TLS | unchanged |
| 1 | telnet option negotiation (`IAC WILL/DO/WONT/DONT`) | CMCP adds no option; GMCP (201) is a standard one |
| 2 | terminal identity: the TTYPE cycle, MTTS | unchanged; CMCP does not read it |
| 3 | GMCP frames: `IAC SB 201 ... IAC SE` carrying `Package.Name {json}` | the carrier |
| 4 | CMCP messages: `Cobra.*`, game packages, `Sound.*` | this specification |

CMCP needs no change to layers 0 to 2. A client that never reaches layer 4 plays the game as text.

### 2.2 Turning GMCP on

GMCP is an ordinary telnet option, negotiated like NAWS or TTYPE:

```
Server -> IAC WILL GMCP     ff fb c9     "I can send GMCP. Do you want it?"
Client -> IAC DO   GMCP     ff fd c9     "Yes."   GMCP is ON
      or  IAC DONT GMCP     ff fe c9     "No."    GMCP is OFF
```

- "GMCP is on" means exactly: the server has seen `IAC DO 201` after its `IAC WILL 201` and has not since seen `IAC DONT 201` or `IAC WONT 201`.
- If the client never answers, GMCP is off. A server SHOULD stop waiting after 10 seconds.
- A client that implements GMCP MUST answer `IAC DO 201` to `IAC WILL 201`, and SHOULD then send `Core.Hello` and `Core.Supports.Set` (part 3).
- Either side MAY negotiate in any order relative to TTYPE, NAWS and CHARSET.
- A later `WONT 201` or `DONT 201` ends CMCP for the connection and drops all CMCP state.

### 2.3 The frame

```
IAC SB 201  <body>  IAC SE            bytes: ff fa c9 ... ff f0
body  = package-name [ SP json-text ]
```

1. **Package name.** ASCII, matching `^[A-Z][a-z0-9]*(\.[A-Z][a-z0-9]*)*$`, at most 64 bytes. Each segment is one capitalised lower-case word (`Cobra.Server`, `Space.Ship.Status`). Names with underscores, inner capitals (`PackGet`) or a single segment are invalid.
2. After the name there is either nothing, or one space followed by JSON. A body that ends after trailing spaces has no payload.
3. The JSON is one RFC 8259 value encoded as UTF-8. Objects are the norm; arrays and scalars are legal (`Core.Supports.Set` carries an array).
4. **IAC doubling.** Every `0xFF` inside the body is sent as `ff ff`; a receiver collapses `ff ff` to `ff` before parsing. Valid UTF-8 never contains `0xFF`, so a decoder that sees one after collapsing rejects the message as `bad_utf8`.
5. **Terminator.** The body ends at the first `IAC SE` pair (`ff f0`). A lone `0xF0` is data (it is the lead byte of 4-byte UTF-8 sequences such as emoji); a decoder that scans for a bare `0xF0` is wrong. `IAC` followed by anything other than `IAC` or `SE` inside a subnegotiation is a protocol error: drop the frame.
6. Senders SHOULD produce compact JSON (no spaces, UTF-8 not escaped to `\uXXXX`). Receivers MUST accept any valid JSON.

Worked example, bytes of `Core.Supports.Set ["Cobra 2"]`:

```
ff fa c9  43 6f 72 65 2e 53 75 70 70 6f 72 74 73 2e 53 65 74  20  5b 22 43 6f 62 72 61 20 32 22 5d  ff f0
IAC SB GMCP   "Core.Supports.Set"                              SP  ["Cobra 2"]                       IAC SE
```

### 2.4 Size limits, compression, ordering

- Each side announces the largest body it accepts: the server in `Cobra.Server.max`, the client in `Cobra.Hello.max`. Range 4096 to 1 048 576; default 16 384 when absent. The limit counts the body after IAC collapsing.
- A sender MUST NOT exceed the other side's limit. A receiver that gets an oversize body discards it (reading on to `IAC SE` without buffering more than its limit) and keeps the connection.
- Bulk content (packs, definitions, files) travels in chunks or over HTTPS (part 10).
- MCCP2 (option 86) is transparent to CMCP. TCP keeps frames in order; data streams are also numbered (part 7) so a squatter or proxy that drops or reorders is survivable.

### 2.5 Frame-level errors

A frame that cannot be decoded (bad UTF-8, bad JSON, bad name, oversize, truncated) is dropped. No reply is sent, because no request id can be trusted. The receiver SHOULD log it at debug level. CMCP state does not change. More than 20 such frames in 10 seconds MAY be treated as `protocol_error` (send `Cobra.Bye {reason:"protocol_error"}`).

A frame that decodes but has the wrong shape is handled by its message's own rules: a request gets `Cobra.Reply` or `Cobra.Error` with `bad_request` or `bad_args`; a data message is dropped and causes a `Cobra.Resync` for that package. Unknown optional fields are ignored (part 12.1).

### 2.6 What stays standard GMCP

CMCP uses only these standard packages, exactly as GMCP defines them: `Core.Hello`, `Core.Supports.Set`, `Core.Supports.Add`, `Core.Supports.Remove`, `Core.Ping`. Other GMCP packages a game sends (`Char.*`, `Room.*`, `Comm.*`) are untouched and unaffected by CMCP.

---

## 3. Negotiation

### 3.1 The gate: no CMCP before the client asks

A server MUST NOT send any `Cobra.*`, game-data or `Sound.*` package to a connection that has not declared CMCP. A client declares it with the standard message `Core.Supports.Set` (or `Core.Supports.Add`) containing an entry whose first word is `Cobra`, followed by the version:

```
Client -> Core.Hello          {"client":"SquatClient","version":"0.1.1"}        informational
Client -> Core.Supports.Set   ["Cobra 2"]                                        the gate
```

(The number is `2` on the wire in this release line; see part 12.4 for the planned change to `0.2`.)

1. A server MUST ignore, with no reply of any kind, any `Cobra.*` message from a connection that has not declared CMCP, and MUST NOT reveal that CMCP exists. A stock client is unaffected.
2. The announced number selects the protocol version served **for the whole connection**. A connection never changes version. A server that speaks several editions keeps one protocol state per connection, chosen at this moment.
3. A client that announces several versions (a bridging client) gets the highest the server speaks, stated in `Cobra.Server.proto`.
4. After the declaration the server sends `Cobra.Server` (the offer). A client MUST NOT send `Cobra.Hello` before it has received `Cobra.Server`.
5. `Core.Supports.Remove` with an entry whose first word is `Cobra` ends CMCP (state `off`); a later `Core.Supports.Set` offers again.

### 3.2 Every pairing ends in a working text game

| client | server | result |
|---|---|---|
| speaks this edition | speaks this edition | CMCP runs |
| speaks this edition | speaks none (no CMCP at all) | the server is silent; after `cmcp_wait` (default 3 s) the client stays a plain MUD client and shows **one visible notice** ("this game does not speak CMCP: text mode") |
| speaks this edition | speaks another edition only | the client stays a plain MUD client and shows one notice naming the mismatch. If the server answered `Cobra.Server` with no common version, the client sends `Cobra.Bye {no_common_version}` so the server stops |
| speaks another edition only | speaks this edition | the server serves only what that client announced, or, if it does not speak the announced edition, sends **no CMCP** and, optionally, one line of ordinary text (the **upgrade line**, below) |

A mismatch is **never an error screen and never a disconnect**. The player always has the text game.

**A late answer is honoured.** When `cmcp_wait` expires with no `Cobra.Server`, the client stays a text client, shows its notice and keeps CMCP in `declared`. If a `Cobra.Server` with a common version arrives afterwards, the client proceeds and withdraws the notice. The wait decides only when to tell the player, never whether to listen.

**The upgrade line.** A server that sees a client announcing only an edition it does not serve MAY print one line of plain text per connection, the text of the game's choice. Default: `This game's graphical console needs a newer client: <release url>`. No CMCP message is sent.

### 3.3 Connection state machine

Server, per connection:

| State | Meaning | Event -> next state, action |
|---|---|---|
| `off` | GMCP off or CMCP not declared | `DO 201`: GMCP on. `Core.Supports.*` declaring Cobra (GMCP on) -> `offered`, send `Cobra.Server`. Any `Cobra.*`: ignore |
| `offered` | offer sent, waiting for Hello | `Cobra.Hello` with a common version -> `ready`, send `Cobra.Welcome`. No common version -> `closed`, send `Cobra.Bye {no_common_version}`. Other `Cobra.*` requests -> `Cobra.Error {not_ready}`. 10 s without Hello -> `off` |
| `ready` | CMCP running | `Cobra.Hello` again -> send a fresh `Cobra.Welcome`, stay `ready`. `Cobra.Bye` -> `closed`. `Core.Supports.Remove Cobra` or `DONT 201` -> `off` |
| `closed` | ended | everything ignored until reconnect |

Client:

| State | Event -> next state, action |
|---|---|
| `off` | `WILL 201`: send `DO 201`; send `Core.Hello`, `Core.Supports.Set ["Cobra 2"]` -> `declared` |
| `declared` | `Cobra.Server` with a common version: send `Cobra.Hello` -> `hello_sent`. None in common: send `Cobra.Bye {no_common_version}` -> `closed` |
| `hello_sent` | `Cobra.Welcome` -> `ready` |
| `ready` | capability change: send `Cobra.Hello` again. `Cobra.Bye` -> `closed` |

### 3.4 The complete sequence

A full session from connect to a live screen:

```
(telnet) Server -> IAC WILL GMCP
(telnet) Client -> IAC DO GMCP

Client -> Core.Hello          {"client":"SquatClient","version":"0.1.1"}
Client -> Core.Supports.Set   ["Cobra 2"]

Server -> Cobra.Server        {"proto":[2],"server":"Evennia","game":"Frontier Space","build":"poc-0.2","max":65536,
                               "def":{"id":"fspace","version":"2.0.0","sha256":"9f1c...","size":9120}}
Client -> Cobra.Hello         {"proto":2,"client":{"name":"SquatClient","version":"0.1.1","kind":"gui"},"max":262144,
                               "render":{"kind":"gpu","fps":60,"surfaces":["screen","panel","dock","float"]},
                               "widgets":{"joystick":1},"audio":{"play":true,"formats":["ogg","wav"]},
                               "packs":{"formats":[1],"https":true,"cache":[]},"defs":[]}
Server -> Cobra.Welcome       {"proto":2,"session":"s-7f3a91","commands":[...],"limits":{"max_subs":24,"cmd_rate_per_s":10},
                               "assets":{"origin":"https://game.example:4443","base":"/cmcp/v1"},"packs":[...],"def":{...}}

Client -> Cobra.Defs.Get      {"id":"fspace","version":"2.0.0","sha256":"9f1c..."}
Server -> Cobra.Defs.Ref      {"id":"fspace","version":"2.0.0","sha256":"9f1c...","size":9120,
                               "url":"https://game.example:4443/cmcp/v1/blob/9f1c..."}
          (client fetches over HTTPS, checks the sha256, applies the definition)
Client -> Cobra.Defs.Have     {"id":"fspace","version":"2.0.0","sha256":"9f1c..."}

Server -> Cobra.Scope         {"rev":1,"scope":"ship","owner":{"id":"acs-resolute","epoch":1,"name":"ACS Resolute"}}
Server -> Cobra.Context       {"rev":2,"op":"push","reason":"manned",
                               "context":{"key":"console","ctx":1,"type":"ship.console","id":"helm","priority":100,
                                          "subscribe":[{"pkg":"Space.Nav","rate_ms":500}],"commands":["helm.heading","helm.speed"]}}
Server -> Space.Nav           {"seq":1,"owner":"acs-resolute","epoch":1,"full":true,"d":{...}}
Server -> Space.Nav           {"seq":2,"owner":"acs-resolute","epoch":1,"full":false,"d":{"heading":{"az":91}}}
Client -> Cobra.Cmd           {"id":1,"cmd":"helm.heading","args":{"az":120},"epoch":1}
Server -> Cobra.Reply         {"id":1,"ok":true}
```

A client that already holds the definition (listed in `Hello.defs` with that exact hash) skips the `Defs.Get` / `Defs.Have` exchange and the stream starts straight after `Welcome`.

### 3.5 `Cobra.Server`

| Field | Req | Meaning |
|---|---|---|
| `proto` | yes | array of versions the server speaks **for this connection** (the one the client named) |
| `server` | yes | software name: `CobraMUSH`, `Evennia`, ... |
| `game`, `build` | no | human-readable |
| `max` | yes | largest GMCP body in bytes the server accepts |
| `def` | no | the definition reference `{id, version, sha256, size}` (part 5) |

### 3.6 `Cobra.Hello`

The client picks `proto` = the highest version in both lists. With none in common it sends `Cobra.Bye {no_common_version}` instead. A server that receives a `proto` it does not speak does the same.

| Field | Req | Meaning |
|---|---|---|
| `proto` | yes | chosen version |
| `client` | yes | `{name, version, kind}`; `kind` is `gui`, `tty`, `squatter` or `headless` |
| `max` | no | largest body the client accepts (default 16 384) |
| `render` | no | `{kind: cell or gpu, fps, surfaces[]}`. `cell` is a terminal of 24-bit UTF-8 cells; `gpu` is a WebGL surface. `surfaces` lists where the client can present contexts (part 11); absent means `["screen"]`. No `render` means no renderer |
| `input` | no | `{mouse, keyboard, gamepad, touch, drag_drop}` booleans. `mouse` is true only when the client has enabled pointer reporting and verified events arrive. The server uses this **only for presentation hints** and MUST NOT assume a pointer exists |
| `widgets` | no | optional widgets implemented, name to version (`{"joystick":1}`). Core widgets are implied (part 9.3) |
| `themes`, `theme` | no | theme names the client has, and the player's current choice |
| `audio` | no | `{play, formats[ogg or wav], recipes, voices}`; absent or `play:false` means the server MUST NOT expect sound |
| `packs` | no | `{formats[1], inline, https, cache[{id,version,sha256}]}`: pack mechanisms supported and packs already held |
| `defs` | no | definitions already cached: `[{id, version, sha256}]` |
| `peers` | no | squatter only (part 4.5) |

The server treats every absent capability as "not supported": no optional widgets means they are not drawn; no `audio` means no `Sound.*`.

### 3.7 `Cobra.Welcome`

| Field | Req | Meaning |
|---|---|---|
| `proto`, `session` | yes | chosen version; an opaque connection-scoped id |
| `commands` | yes | the command catalogue (part 8). If too large for one body it is part 1 and `commands_parts` says how many `Cobra.Commands` messages complete it |
| `def` | no | the definition reference again (it may have changed) |
| `limits` | no | `max_subs`, `cmd_rate_per_s`, `max_msg`, `max_resync_per_s` |
| `assets` | no | `{origin, base, routes}`: where packs, sounds and the definition are served (part 10) |
| `packs` | no | pack entries (part 10.1) |
| `features` | no | free-form flags, such as `sound.recipes` or `deprecated:<item>@<date>` |

`Welcome` is the point where CMCP is READY. A client MUST build its buttons from `commands` and MUST NOT hard-code verbs. It MUST NOT offer a command before the catalogue is complete (all parts arrived).

### 3.8 Re-Hello, ending, reconnecting

- A client sends `Cobra.Hello` again whenever its capabilities change in a way the server should know (a peer attaches, the player changes theme or turns audio on, a pack finished downloading). The server answers with a new `Cobra.Welcome`. Subscriptions and contexts persist unless the answer invalidates them. A re-Hello never restarts sequence numbers.
- `Cobra.Bye {reason, text?}` ends CMCP in either direction. Reasons: `no_common_version`, `client_request`, `server_shutdown`, `protocol_error`, `disabled`.
- A new TCP connection is a new handshake from `off`. There is no session resume; `session` is informational. After `Welcome` the server sends the current scopes and context stack (`Cobra.Context op:"set"`, reason `resume`) followed by full snapshots (seq 1) of the subscribed packages.

### 3.9 A minimal client

A client without a renderer (a script) MAY still declare CMCP to receive game data for scripting and `Cobra.Event`. It sends `Hello` with no `render`, no `widgets`, no `audio`, and the server sends it no screens. A client that wants no CMCP never sends `Core.Supports.Set` with `Cobra`.

---

## 4. The session

### 4.1 Three planes

CMCP traffic belongs to exactly one of three planes. Keeping them apart is the central design rule.

| Plane | What | Changes how often | Where it lives |
|---|---|---|---|
| a. Content | definitions, screens (layouts), art, themes, sounds | per release of the game's interface | packs and definitions: cached by hash, fetched once (part 10) |
| b. Control | which scopes have owners, which contexts are on the stack, what to subscribe to, which verbs are offered | when the player boards, moves, mans a console | pushed by the server: `Cobra.Scope`, `Cobra.Context`, `Cobra.Layout` |
| c. Live data | the numbers: damage, power, contacts, inventory | continuously, while a screen needs it | subscribed streams: snapshot then deltas |

Rules that keep them apart:

1. A pack MUST NOT contain live values. It contains **bindings**: names of data paths (`@Space.Damage.Stat:hull.cur`) and action templates.
2. A data message MUST NOT contain layout, art or file names. `Sound.Play` names an event or a sound id, never a URL.
3. A control message names a layout and an implicit subscription set; it carries no layout body and no numbers.
4. A client renders from (layout from a pack or built in) + (theme chosen locally) + (current data). Any of the three changing re-renders; none needs the other two re-sent.

### 4.2 Three versions of state

For one connection the client holds: the **definition** (what kinds of things exist), the **control state** (scopes, contexts), and the **data state** (package documents). They have separate lifetimes: the definition lasts the connection (or until changed, 5.4), control state changes with the player's situation, data state follows subscriptions.

### 4.3 The shared revision counter

`Cobra.Scope`, `Cobra.Context` and `Cobra.Layout` carry one shared integer `rev`, +1 for each such message the server sends on this connection. A client applies them in `rev` order and ignores a `rev` not greater than the last applied (`ignore_old_rev`). Announcing something already true changes nothing (idempotent).

### 4.4 Events

`Cobra.Event {type, level?, text?, data?, t?}` reports one-off happenings for visuals and notifications (`alert`, `hit`, `fire`, `destroyed`, `docked`, `comm`, `notice`, `denied`). It carries no `seq`. An `alert` event carries `level`. A `hit` event's `data` is `{cid, shield?, facing, strength?, damage?}`; only a hit on the player's own ship (`cid:"self"`) shakes the display. Event types are defined by the game; clients ignore ones they do not know.

### 4.5 The squatter

A **squatter** (a **host**: wpmu with `squatter=on`, `wpmu --headless`, formerly gtf and SquatClient's squatter, or `squatterd`) owns the telnet connection to the game and lets several UI clients (**peers**, which WaypointMU calls **displays**) attach. To the game it is one client; to its peers it is the server.

There are two ways to serve the peers, and this part covers both:

- **The host presents (as built in WaypointMU).** The host keeps the whole CMCP client (handshake, state, subscriptions, commands, packs) *and* the game's presentation (packs, and in 0.3 script packages). Its displays never speak CMCP: they receive the resulting screens as widget trees over the host's own display link (WaypointMU's SWP `ext.head`), and each draws them, or degrades them, by its own capabilities and the levels of part 11.4. Only the handshake rules below touch the game.
- **The peers present (designed, not built).** The host relays CMCP itself to peers that run their own CMCP client (the `cmcp` squatter-wire feature at the end of this part).

**Handshake (both ways; built in WaypointMU's CMCP core).** The squatter performs the whole negotiation with the game on behalf of its peers.

| Hello field | A squatter announces |
|---|---|
| `client.kind` | `squatter` (whenever it serves peers or is configured to: a headless host, or `squatter=on`) |
| `render` | the **richest** class present: `gpu` over `cell`; absent only when no peer has a renderer. `render.surfaces` is the union of the peers' surfaces |
| `widgets` | the **union** of the peers' optional widgets (the highest version of each) |
| `audio` | `play:true` when any peer plays sound; `formats` the union |
| `themes` | the union of the peers' themes; `theme` the host player's choice |
| `input` | the union (`mouse` only when some peer's pointer is live) |
| `peers` | one entry per display, the host's own screen included when it has one: `{id, kind, role, widgets}`. `id` is opaque and stable while the peer stays attached; `kind` is that peer's own `gui`, `tty` or `headless`; `role` is `viewer`, `operator` or `admin` (the host's own screen is `admin`) |

- **Re-Hello.** The squatter sends a new `Cobra.Hello` (3.8) whenever a peer attaches, detaches or changes what it can show, and only when the announcement actually changed. An attach or a detach always changes `peers`, so it always re-Hellos; a peer that re-sends the same capabilities does not. The server answers each with a `Cobra.Welcome` as usual; contexts, subscriptions and `seq` carry on.
- **No peer attached.** A squatter that is configured to present for displays but has none attached announces the **display class it expects** (WaypointMU: `%headless_display`, default `gui`: render `gpu`, the GUI's widgets and audio), with `peers:[]`, so the game sends its full content and the first display to attach finds the screens already built. A host whose expected class is `headless` announces no `render`, no `widgets` and `audio.play:false`, as a script-only client (3.9). The server MUST NOT treat `peers:[]` as an error.
- **What a game may do with it.** Everything announced is the union, so content can arrive that one peer cannot draw: that peer degrades it (11.4: `fallback` widgets, levels, a cell renderer for a GPU screen). A game that wants to send something only when some peer can show it reads `render` and `widgets` as usual; the 0.3 proposals in V2-ALIGNMENT part 6 add per-peer detail so it can tell *which* peer.

**State.** Per connection the squatter keeps the definition, `Welcome`, scopes, the context stack, the latest full state and `seq` of each package, and the set of packs.

**Peers that present for themselves (the `cmcp` squatter-wire feature). Status: designed, not yet built.**

- **Fan-out.** Each game-to-client CMCP message goes to every CMCP peer, filtered by that peer's interest: data only to peers subscribed to the package; control messages, events and `Cobra.Welcome` to every CMCP peer; `Sound.*` only to peers with audio. A late peer gets the cached state and a full snapshot of what it subscribes to (synthesised from the cache, no round trip).
- **Subscriptions upstream.** The union of the peers' sets; unsubscribe when no peer needs a package.
- **Commands upstream.** A peer's `Cobra.Cmd` is forwarded with a squatter-assigned `id`; the reply is routed back with the peer's id restored, so two peers can never collide.
- **Permissions.** The peer's role gates CMCP exactly as it gates typing (viewer: no commands; operator and admin: allowed). The squatter forwards only catalogue verbs, applies the verb's `rate_per_s` per peer, and refuses commands while the game says `readonly`.
- **Packs and sounds.** Each peer fetches and verifies its own; the squatter MAY relay verified bytes to a peer that cannot reach the origin. Sound is played by peers, never by the squatter. (When the host presents, it relays each `Sound.*` cue to the displays that play sound and to no other.)
- **Carrying CMCP to peers.** The squatter wire gets a feature named `cmcp` (negotiated like other squatter features) carrying CMCP messages **unchanged** in a `pkg`/`payload` pair, so a peer's CMCP code is the same as a direct client's. Its messages: `cmcp.caps` (peer to squatter: its capabilities), `cmcp.attach` (squatter to peer: the replay a late peer needs: `proto`, `def`, `scopes`, `stack`, `data`, `packs`, `rev`), `cmcp.frame` (one CMCP message in either direction), `cmcp.error` (a refusal: viewer role, not a catalogue verb, rate). The peer never sends `Cobra.Hello`; the squatter owns it. A change of scope owner clears the squatter's caches for that scope and peers clear theirs.

---

## 5. The definition document

A game describes itself **once**, in a JSON document: the scopes it uses, the data packages, the kinds of contexts (screens and places) and their defaults, the verbs, and the layout packs it needs. The document is identified like a pack (id, semver `version`, `sha256`), transferred by the same machinery as packs (part 10), and cached by the client per game id and version.

### 5.1 Shape

```json
{
 "format": 1,
 "id": "fspace",
 "version": "2.0.0",
 "title": "Frontier Space",
 "scopes": {
   "ship":  {"owner": {"id": "id", "epoch": true}, "title": "aboard a ship"},
   "world": {"owner": {"fixed": "cobramush"},      "title": "in the world"}
 },
 "packages": {
   "Space.Ship.Status": {"scope": "ship", "always": true, "schema": "space.ship.status.json"},
   "Space.Power":       {"scope": "ship", "schema": "space.power.json"},
   "World.Menu":        {"scope": "world", "schema": "world.menu.json"}
 },
 "context_types": {
   "ship.console":  {"scope": "ship", "priority": 100, "layout": "by:console", "readonly": true, "titled": true, "ambient": true},
   "ship.room":     {"scope": "ship", "priority": 50,  "layout": "by:room", "ambient": true},
   "ship.shiproom": {"scope": "ship", "priority": 35,  "layout": "fspace/shiproom", "ambient": true},
   "ship.away":     {"scope": "ship", "priority": 60,  "layout": "fspace/away", "ambient": false},
   "world.place":   {"scope": "world", "priority": 20, "layout": "fspace/place", "ambient": false, "level": 1}
 },
 "verbs": "commands.catalogue.json",
 "layouts": [{"id": "fspace-federation", "version": "1.4.0", "sha256": "..."}],
 "extends": []
}
```

| Field | Meaning |
|---|---|
| `format` | integer; a client refuses a higher `format` than it knows (stays a text client, says so) |
| `id`, `version`, `sha256` | identity, semver, hash of the document bytes |
| `scopes` | the **owners of lifetimes** (part 6). Name to `{owner, title}`. `owner: {"id":"id","epoch":true}` means the server announces the owner with `Cobra.Scope`. `owner: {"fixed":"<id>"}` means the owner never changes: the client gives the scope that owner (epoch 1) when it loads the definition, so its contexts are accepted with no `Cobra.Scope` |
| `packages` | the data packages the game uses. `scope` says whose lifetime they belong to; `always` marks packages implicitly subscribed while the scope has an owner; `schema` names a schema file hosted with the definition |
| `context_types` | the game's kinds of context: `scope`, default `priority`, default `layout`, `readonly`, `ambient`, `ttl_s`, `theme`, `level`, `layouts`, `presentation`, `dock`, `size`, `title`, `fallback`. A layout value `by:<field>` (`by:id`, `by:console`, `by:room`) means "the screen named by that field of the context": the client looks for a screen of that name in the layout packs the definition lists (first match wins) and falls back to a built-in screen of that name |
| `verbs` | the command catalogue (part 8), chunked as needed |
| `layouts` | the layout packs the game uses; the client fetches those it lacks (consent, part 10.6) |
| `extends` | other definitions this one builds on (5.6) |

`ambient` absent means **false**. A definition states it explicitly where wanted.

### 5.2 Announcing and fetching: on request

The server **announces** the definition; it never pushes the document. The client **asks** when it does not already hold exactly that hash.

1. `Cobra.Server.def` and `Cobra.Welcome.def` carry only `{id, version, sha256, size}`.
2. `Cobra.Hello.defs` lists definitions the client has cached. If one has exactly that `sha256`, nothing more happens.
3. Otherwise the client sends `Cobra.Defs.Get {id, version, sha256}`. The normal answer is `Cobra.Defs.Ref {id, version, sha256, size, url}`: where it is, on the game's asset host (part 10.3). A server with no web host answers `Cobra.Defs.Data` (the document chunked over CMCP, as pack data). `Cobra.Defs.Fail {reason}` answers a request the server cannot serve.
4. The client **verifies the sha256** before using anything, rejects a mismatch, and when it has verified and applied the definition sends `Cobra.Defs.Have {id, version, sha256}`. That acknowledgement starts the stream.
5. Until the definition is held, the client has no contexts to show; the game's text is unaffected. The server MUST NOT send `Cobra.Scope` or `Cobra.Context` before the client holds the definition. A client that does not fetch and acknowledge within `defs_wait` (default 10 s) stays a text client; a late `Defs.Have` still starts the stream.
6. A client that cannot use the definition (format too new, hash fails, schema invalid) behaves as a text client, shows one notice, and keeps the connection.

### 5.3 Consent

Definitions only describe; they carry no code. Layouts, sounds and art they reference follow normal pack consent (part 10.6): a new layout pack asks the player once (or is accepted under the default policy), a changed definition that only moves a priority does not.

### 5.4 Changing the definition while connected

```json
Server -> Cobra.Defs  {"def":{"id":"fspace","version":"2.1.0","sha256":"...","size":9120},"diff":"minor"}
```

The client asks for the new document with `Cobra.Defs.Get`; the semver decides how it applies:

| change | `diff` | client |
|---|---|---|
| a new context type, package, verb or layout; a changed default; a new optional field | `minor` / `patch` | **applied live.** Open contexts keep running; a changed default layout applies at the next push or `Cobra.Layout` |
| a type removed or re-scoped; a package whose shape changed incompatibly; a scope removed | `major` | the client **drops the contexts and subscriptions of the affected types and scopes**, takes the new document, and the server sends a `Cobra.Context op:"set"` of the current stack |

An incompatible package shape gets a **new package name** rather than a major bump where possible. After a reconnect the same check runs from `Hello.defs`.

### 5.5 Unknown or broken definitions

| situation | client |
|---|---|
| `format` higher than known | text client + notice "this game needs a newer client" |
| hash mismatch or invalid JSON | reject, text client, one diagnostic line in `/cmcp status` |
| a context arrives whose `type` is not in the definition | **ignored** (never guessed), logged once |
| a layout is missing and cannot be fetched | the type's `fallback` (default: a frame with a status strip and the text pane), then text |

### 5.6 Shared core and `extends`

Types every game wants (a generic place, a menu, a basic frame layout) live in a shared definition `cobra-core` that a game **extends**. The client ships `cobra-core` built in, so a brand-new game with no layout pack of its own still gets a usable frame. **Status: the built-in screens exist; the shared definition and `extends` are not yet implemented.**

---

## 6. Scopes

A **scope** is a named owner of lifetimes. Contexts, packages and subscriptions belong to a scope. A scope has at most one **owner** at a time, an `id`, and optionally an `epoch` that the server increases whenever the owner changes. A game declares the scopes it needs in its definition; there is **no required scope** (a game with no ships declares none).

```json
Server -> Cobra.Scope  {"rev":7,"scope":"ship","owner":{"id":"ss-booty-king","epoch":3,"name":"SS Booty King","theme":"ops"}}   boarded
Server -> Cobra.Scope  {"rev":9,"scope":"ship","owner":null}                                                                     left every ship
Server -> Cobra.Scope  {"rev":2,"scope":"world","owner":{"id":"cobramush"}}
```

Rules:

1. When a scope's owner changes (different `id` or `epoch`) or becomes `null`, the client **clears every context of that scope, every package whose definition says that scope, and the subscriptions of both**, then applies the new owner. This is one atomic action. A late message naming a retired owner (same `id` with lower or equal `epoch`) is ignored.
2. Another scope is **never** touched by a change in one: boarding a ship, leaving it or being destroyed does not close a world place.
3. `owner: null` is how a game says "this scope has nobody".
4. A message that names a scope the definition does not declare is ignored (`ignore_unknown_scope`).
5. `Cobra.Scope` is the **only** message that changes ownership.
6. A client MUST NEVER infer ownership from retained data. A scope has an owner only when the most recent `Cobra.Scope` for it says so (or the definition fixes it).

---

## 7. Live data

### 7.1 The envelope

Every data package message is an object:

```json
{"seq":12,"owner":"ss-booty-king","epoch":1,"full":false,"d":{...merge patch...},"t":1794674002000,"tick":4413}
```

| Field | Meaning |
|---|---|
| `seq` | per package, per connection: starts at 1 with a snapshot, +1 for every message of that package |
| `owner`, `epoch` | the owner of the package's scope and its epoch. The client applies the message only if they equal the scope's **current** owner and epoch; a retired or older owner is ignored (`ignore_stale_owner`), a scope with no owner is ignored (`ignore_no_owner`) |
| `full` | `true`: `d` is the entire state document; `false`: `d` is a **JSON Merge Patch (RFC 7386)** |
| `d` | the state or the patch |
| `t`, `tick` | optional server time (ms) and simulation tick |

A package nobody holds (no context lists it, no explicit subscription, not `always`) is ignored (`ignore_unheld`).

Merge-patch rules: objects merge recursively, `null` deletes the key, arrays and scalars replace. State documents are therefore designed with **keyed maps instead of arrays** so single entries can be patched or deleted.

### 7.2 Sequence rules (client)

| Message | Condition | Action |
|---|---|---|
| `full:true` | any | replace the document, `last = seq`, clear `desync` |
| `full:false` | `desync` set | drop silently |
| `full:false` | no snapshot yet | drop, set `desync`, send `Cobra.Resync` |
| `full:false` | `seq == last+1` | apply, `last = seq` |
| `full:false` | `seq <= last` | ignore (duplicate or old) |
| `full:false` | `seq > last+1` (gap) | drop, set `desync`, send `Cobra.Resync {pkg, have:last}` |

At most one `Resync` per package per second while desynchronised, and again if no full arrives within 3 s.

### 7.3 Sequence rules (server)

- A subscription or a `Resync` is answered with a **full** snapshot whose `seq` is the next number in that package's stream. Numbering is continuous. A new epoch restarts every package of that scope at 1.
- Deltas are sent only when something changed; the server MAY coalesce changes up to the subscription's `rate_ms`. It MAY send a spontaneous full snapshot at any time.
- A server MUST answer `Resync` for a package it is pushing (rate-limited by `limits.max_resync_per_s`); for a package the client is not subscribed to it answers `Cobra.Error {not_subscribable}`.
- Messages of one package are never reordered. The control message that introduces a package is sent **before** its first data.

### 7.4 Subscriptions

Three ways a package becomes active:

1. **Implicit**: listed in a context's `subscribe`.
2. **Explicit**: `Cobra.Subscribe {subs:[{pkg, rate_ms?, args?}]}`, within `limits.max_subs` and only for packages the definition lets the client subscribe to.
3. **Always on**: a package the definition marks `always` is sent while its scope has an owner (a ship's status line, for example).

The server answers every `Subscribe` or `Unsubscribe` with `Cobra.Subscribed {subs:[...]}`: the **complete** active set with `source` (`context` or `client`) and a failure entry (`ok:false`, `err`) for each rejected request (`not_subscribable`, `too_many_subs`, `no_such_package`). `Cobra.Unsubscribe {pkgs:[...]}` stops packages; the client discards their state. `args` is an object whose meaning belongs to the package; unknown args are ignored. Default minimum interval between deltas is 1000 ms; `rate_ms` may be 100 to 60 000; `Subscribed` reports the interval actually granted.

**Reference counting.** Each package has a count of holders: every context on the stack that lists it, plus 1 if the client subscribed explicitly. A package is live while its count is above zero; its state is discarded, and the server stops pushing it, when the count reaches zero. The effective `rate_ms` is the smallest among holders. Leaving one context never drops data another still needs.

---

## 8. Contexts, layouts and commands

### 8.1 Contexts

A **context** is "where the player is, which data it streams, which verbs it offers". The client keeps a **stack** of contexts for the connection, across all scopes.

```json
{"rev":12,"op":"push","reason":"entered",
 "context":{"key":"room:transporter","ctx":3,"type":"ship.room","scope":"ship","id":"transporter","name":"Transporter Room",
            "layout":"fspace/transporter","priority":50,
            "subscribe":[{"pkg":"Space.Transporter","rate_ms":500}],"commands":["transporter.select"]}}
{"rev":4,"op":"push","reason":"entered",
 "context":{"key":"place:concourse","ctx":2,"type":"world.place","scope":"world","id":"concourse","name":"Spacedock Concourse",
            "commands":["board","home","about","guide"],"data":{"title":"Spacedock Concourse"}}}
{"rev":14,"op":"pop","reason":"left","key":"room:transporter","ctx":3}
{"rev":16,"op":"set","reason":"resume","stack":[ ... ]}
{"rev":17,"op":"clear","reason":"reset","scope":"ship"}
```

| Field | Meaning |
|---|---|
| `key` | identity within the stack (`console`, `room:<id>`, `place:<id>`, ...) |
| `ctx` | **instance serial**, increasing with every push on the connection. A `pop` names the serial it removes |
| `type` | (required) a key of the definition's `context_types`. `scope` is implied by the type; if given it must match |
| `id`, `name`, `title` | descriptive |
| `layout` | optional: overrides the type's default layout |
| `layouts` | optional: the layouts the player may switch **this context** to (a local view change; the context, its data and its verbs do not change). Absent both here and on the type, the context has only its own layout. Getting a *different console* is never a layout switch; it is the game pushing another context |
| `data` | optional small document handed to the layout as `$ctx.data` (a title, a list of buttons). Static screens need no package for it |
| `priority` | 0..200; the type supplies the default |
| `subscribe`, `commands` | packages to stream while the context is on the stack; verbs the context offers |
| `readonly`, `ambient`, `ttl_s`, `theme`, `level` | as the type's defaults; see below |
| `reason` | informational: `entered`, `left`, `manned`, `unmanned`, `resume`, `event`, `expired`, `boarded`, `docked`, `away`, `ship_hop`, `reset`, `closed` |

A context belongs to the **current owner of its scope**; ownership comes from `Cobra.Scope`. A context for a scope with no owner is ignored (`ignore_no_owner`).

**Operations.** `push` adds or replaces the context with that `key`; `pop` removes it; `set` replaces the whole stack atomically (it is the resynchronisation message); `clear` empties the stack (an optional `scope` limits it to that scope).

**Client rules (normative).**

1. **The active context** is the one with the highest `priority`; ties are broken by the highest `ctx`. The client shows its layout. Every other context stays on the stack and **keeps its subscriptions live**, so a popped top context returns the previous screen at once with current data. (Presentation surfaces refine which contexts compete for the main screen; see part 11.)
2. **Commands** are offered from the active context's `commands` (and verbs usable anywhere). A `readonly` active context offers none.
3. **Idempotence and staleness.** Re-announcing a context with the same `key` and `ctx` changes nothing visible. A `push` whose `ctx` is *lower* than the one on the stack is ignored (`ignore_stale_push`). A `pop` whose `ctx` does not match the instance on the stack is ignored (`ignore_stale_pop`), so a late pop of a previous visit never removes the current one.
4. **Expiry.** A context with `ttl_s` is removed by the client when time is up, dropping its packages; the server SHOULD still send the `pop`.
5. **Disconnect and reconnect.** On disconnect the client discards everything. After `Welcome` the server sends the current stack with `op:"set"`.
6. **Transitions.** Visual transitions MAY be debounced (250 ms or less) so the screen does not flash while the player walks through rooms; state and data are applied immediately, only presentation is delayed.

**Server rules (normative).**

1. **Coalesce rapid changes.** A player passing through rooms must not make the screen flicker: the server SHOULD wait a settle time (default 400 ms) before pushing a room context, send nothing for a room left within it, and MAY send one `set` instead of a burst of pushes and pops.
2. Assign every push a new, increasing `ctx`; pop with the serial being removed.
3. Send a context **before** the data of the packages it introduces; stop pushing a package only when no context lists it (mirror the client's counts).
4. **Priorities** decide conflicts; two contexts that want different screens need no negotiation. A server that wants an urgent event to take over regardless of consoles uses a priority above 100 (up to 200).
5. The permission to use a verb is decided by the **server from the player's situation**, not from the client's stack; the context's `commands` list tells the client what to *offer*.

**A console is a context of a particular type.** Manning a helm is a push of `{type:"ship.console", key:"console", id:"helm", priority:100}`; unmanning is its pop. A read-only view (AI crew, console held by someone else) sets `readonly:true`.

### 8.2 Closing a context: `Cobra.Context.Close`

When the player closes the screen they are on, the client **tells the game, and the game decides what that means**.

```json
Client -> {"id":41,"key":"console","ctx":4,"reason":"user"}          Cobra.Context.Close
Server -> {"id":41,"ok":true}                                        Cobra.Reply, then the context update (a pop)
Server -> {"id":42,"ok":false,"err":"not_permitted","hint":"Hold position: boarders are on deck 4."}   refused: the context stays
```

- `key`, `ctx`: the **active** context and the serial the client holds. `reason`: `user` (the close control or key) or `client` (the client closed on its own while the connection stays).
- Sent when the player closes the screen or the client's window closes. **Not** sent when the screen is merely replaced (menu switch, higher-priority context), the game popped or cleared it, a `ttl_s` expiry, a disconnect, a scope change, or "screen off" (a local hide).
- The game MAY refuse (`not_permitted` with a `hint`) or answer `not_found` for a stale context. What a close does is the game's choice per type: a manned console is unmanned; a place is hidden for this visit; an away team screen is dismissed but the player stays on the team.
- The client does **not** hide the screen itself. It sends and waits for the update. `ok:false` leaves the context and shows the hint as a notice. 5 s without a reply counts as refused. At most 2 requests per second.

### 8.3 Layouts

A **layout** is a screen: a tree of widgets with bindings and actions, shipped in a layout pack (part 9). It says **what to draw**. A context says **where the player is**. They meet in two places: the context names its `layout` (or the type's default applies), and a running context can change its layout without being re-pushed:

```json
Server -> Cobra.Layout  {"rev":9,"key":"console","ctx":4,"layout":"fspace/helm-compact"}
```

`Cobra.Layout` names a context already on the stack. The same fallback chain applies (5.5). The player's local screen menu still chooses among the layouts the context allows; a server change wins until the player picks.

### 8.4 Commands: `Cobra.Cmd` and `Cobra.Reply`

A command is a click turned into a request. It is **not** a way to type arbitrary text: the client may only send verbs the server listed in `Welcome.commands`, with arguments matching the listed specs.

```json
Client -> {"id":17,"cmd":"dmg.assign","args":{"team":3,"system":"Port_Nacelle"},"epoch":1}
Server -> {"id":17,"ok":true}
Server -> {"id":21,"ok":false,"err":"not_available","hint":"That function is not available from this console.","hint_cmd":"man opera"}
```

| Field | Meaning |
|---|---|
| `id` | integer 1..4 294 967 295 chosen by the client, unique among its outstanding and recent commands |
| `cmd` | verb name, `^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$` |
| `args` | object; keys and types as in the verb's spec |
| `text` | optional, `auto` (default) or `none`: for a read-only verb with a `result_doc` (below) `none` asks for the result as a data document without printing the typed text; ignored otherwise |
| `epoch` | the owner epoch the client believes it is on; the server answers `stale_ship` (a stale-owner error) on mismatch |
| reply `ok`, `err`, `hint`, `hint_cmd`, `result`, `text` | success flag; an error code (below); text for the player; a typed command that fixes it; small result facts; `printed` or `suppressed` |

**The catalogue** (`Welcome.commands`, from the definition's `verbs`) is a list of command specs:

| Field | Meaning |
|---|---|
| `name`, `consoles` | the verb, and **who may use it**: console ids, `*` (any manned console), contexts (`room:<id>`, `away:<id>`, `event:<id>`, `dock:<id>`, `place:<id>`), or `[]` (anywhere) |
| `mutating` | changes game state; clients MUST show the player what is sent (echo) |
| `class` | `action` (default) or `continuous` (a streaming control, at most `rate_per_s`, only while changing, plus one final message on release; never confirmed) |
| `text`, `text_alt` | the equivalent typed command with `{arg}` placeholders (`dmg assign {team}={system}`) |
| `args` | name to `{type, min, max, maxlen, values, pattern, items, maxitems, required}`. Types: `int`, `number`, `string`, `text`, `id`, `bool`, `enum`, `cid`, `pos`, `list` |
| `rate_per_s` | maximum sustained rate |
| `result_doc` | for a read-only verb whose result is a document: `{pkg, mode?, kind?, key?}` |
| `status` | `live-verified` or `designed` |

A catalogue too large for one body (about 100 verbs does not fit 16 KiB) is sent as `Welcome.commands` (part 1, with `commands_parts: n`) followed by `Cobra.Commands {part, parts, commands}`.

**Server processing order.** For each `Cobra.Cmd` the server MUST proceed in this order and answer with the first failure:

1. connection ready, else `Cobra.Error {not_ready}`;
2. well formed (`id`, `cmd`), else `Cobra.Error {bad_request}`;
3. `epoch` matches the owner's current epoch, else `stale_ship`;
4. verb known, else `unknown_cmd`;
5. the scope the verb belongs to has an owner (else `not_available` with the scope's own hint, such as "you are not aboard a ship") and is not under AI control (`ship_on_ai`, with `hint_cmd` when the player may take control);
6. the player **holds** a console or context that may use the verb, else `not_available` (hint is the game's own text; `console_taken` when read-only because someone else holds it);
7. the player is permitted, else `not_permitted`;
8. arguments valid, else `bad_args` (the hint names the first bad argument);
9. rate limit, else `rate_limited`;
10. **execute through the same code path as the typed command** (same permissions, effects and text output) and reply `ok:true` or the game's failure as `ok:false` with the closest code and the game's message in `hint`.

The server MUST reply to every `Cobra.Cmd` with exactly one `Cobra.Reply` (or `Cobra.Error` in steps 1 and 2) within 5 s; if execution is pending it replies `busy`. A client treats 10 s without a reply as failure. A repeated `id` within 60 s MUST NOT run the command twice (the server returns the original reply). A reply that is a refusal SHOULD carry a `hint` so the player is told why.

**Same path as typing.** The game's usual text output goes to the player's text stream exactly as if typed. Data pushes then update screens; a reply does not carry the new state.

**Results as data.** A read-only verb with a `result_doc` (a scan, a long-range sweep) may be sent with `text:"none"`: the server runs it through the same path but does not print the text; it sends the result document and replies with `text:"suppressed"`. A typed command is unaffected. A server that never implements `text:"none"` is still correct.

**What the player sees.** For every `mutating` command the client SHOULD echo the equivalent typed text to the output pane as a client-generated line, built from the verb's `text` template, **before** sending; it is visually distinct and never sent to the game as text. On an error with a `hint` the client shows the hint (a `hint_cmd` MAY be offered as a clickable suggestion).

**Error codes.**

| Code | Meaning |
|---|---|
| `bad_request` | message malformed |
| `unknown_cmd` | verb not in the catalogue |
| `not_available` | no held context permits it (or the scope has no owner) |
| `console_taken` | read-only because someone else holds it |
| `ship_on_ai` | the owner is under AI control |
| `stale_ship` | `epoch` does not match |
| `not_permitted` | the player lacks the right |
| `bad_args` | argument missing or invalid |
| `rate_limited` | too fast |
| `busy` | accepted, still executing |
| `conflict` | state changed under the command (target gone) |
| `not_ready` | handshake not complete |
| `too_large` | message over the limit |
| `no_such_package`, `not_subscribable`, `too_many_subs` | subscription errors |
| `not_found` | pack, definition or context not found |
| `unsupported_version` | no common version |
| `internal` | server fault; never exposes details |

---

## 9. Screens: layout packs, widgets, art and themes

This part summarises what the content formats are. The complete grammars (every widget's properties, the expression language, the sprite format, the theme format) are in the reference chapters listed in part 14; they remain in force.

### 9.1 Layout packs

A layout pack is **data**: JSON, no code. It describes screens as trees of widgets, binds widget properties to data by name, and maps clicks to commands.

```json
{"format":1,"id":"fspace-std","version":"1.0.0","title":"...",
 "needs":{"proto":2,"widgets":{"textport":1,"bar":1}},
 "tokens":{"color.accent":"#ff9900"},
 "screens":{"operations":{...},"power":{...}},
 "sprites":{...},"scenes":{...},"theme":{"id":"tng"},"sound_pack":{"id":"fspace-sounds","version":"1.0.0"}}
```

- `format` is `1`; a client refuses a higher `format`. `needs.proto` is "the lowest edition this pack works with", read as *at least*.
- Each screen has exactly one `textport` node: the player's real text pane is a widget the client places and never covers.
- A node: `widget`, `props`, `bind` (property to expression over data paths, such as `@Space.Damage.Stat:hull.cur`), `on` (event to action, using only verbs the server listed), `layout` (`dir`, `gap`, `pad`, `weight`, `size`, grid positions, and per-class hints for `cell` and `gpu`), `children`, `fallback` (widget names to try when the client lacks one), `show_if`.
- Actions are data: set a local value, send a verb with arguments, switch screen. A pack cannot send raw text, cannot run client commands, and cannot reach squatter functions.
- Expressions are a small total language (no loops, no side effects), parsed at load and limited in depth, length and evaluation budget.

### 9.2 Context and layout meet

The layout reads `$ctx` (the context's `name`, `id`, `data`) and bound data. A layout meant for a context type works wherever that type is shown, on any surface (part 11).

### 9.3 Widgets

A **core widget set** every client with a renderer MUST implement: `textport`, `label`, `bar`, `bar-list`, `list`, `table`, `gauge`, `graph`, `button` (with `hold_ms`), `toggle`, `slider`, `helm-controls`, `radar`, `schematic`, `viewscreen`, `contact-picker`, `team-assigner`, `group-picker`, `sector-map`, `portrait`, `log`, `pad-diagram`. **Optional widgets** are announced in `Hello.widgets` with a version (`joystick`, `scope`, `lights`, `file-drop`, `file-list`); a node that needs a missing one names a `fallback`.

### 9.4 Art and themes

- **Sprites** are one vector format drawn by two renderer classes: `cell` (terminal cells, gtf) and `gpu` (WebGL, SquatClient).
- **Theme packs** carry a complete look (palette, fonts, frame shapes, widget skins, motion, effects, a character-cell rendition) as plain JSON with no code. A theme is announced once and delivered as renditions per renderer class; the client fetches only its own.
- The player picks the theme locally; a game may only *suggest* one. The textport and the real input bar are inviolable: no widget, sprite or animation may cover or imitate them.

### 9.5 Required client behaviours

The text comes first: the textport has a minimum share of the screen, a prominent toggle exists to expand it, and "screen off" hides every CMCP screen locally. A notice line shows downloads, mismatches and errors. The ship-wide **alert** (or any scope-wide state the type marks `ambient`) is shown as a recolour and a glowing border; a **hit** nudges or flashes the display. Each of these is a presentation the client owns; what is required is that they exist and never hide the text.

### 9.6 Audio

The server never sends audio and never names a file. It sends **semantic events**; the client decides what they sound like.

```json
Server -> Sound.Play  {"key":"alert","event":"red_alert","loop":true,"volume":0.8,"priority":8}
Server -> Sound.Play  {"event":"hull_hit","params":{"damage":0.35},"pan":-0.4}
Server -> Sound.Stop  {"key":"alert","fade_ms":300}
```

- Event ids are lower-case (`^[a-z][a-z0-9_]{0,31}$`). A **sound pack** maps events to sounds (files by hash, or **recipes**: synthesis described as data). Games add events freely; a client plays only events some map names; unknown events are silent.
- `key` is a handle: `Sound.Play` with a key already playing replaces it (how an alert escalates). `Sound.Stop {key|event|all}` stops with an optional fade.
- At most 16 simultaneous voices per client; the lowest priority is dropped. A client MUST ignore `Sound.Play` when the player has audio off, and MUST drop sounds when their scope's owner changes. More than 20 `Sound.Play` per second may be dropped.
- A scope-wide sound (a ship alert) is sent to **every** client in that scope, in every context, not only at a console.
- The player controls volume, categories, mute, and may supply local sounds that are never uploaded.

---

## 10. Delivering content

A **pack** is any content-addressed bundle the server tells the client about: a layout pack, a theme, a sound pack manifest, the audio files it names, and the **definition**.

### 10.1 Announcing

`Cobra.Welcome.packs` lists pack entries:

```json
{"id":"fspace-std","kind":"layout","version":"1.0.0","sha256":"fa25...3d98","size":11634,"inline":true,
 "url":"https://game.example:4443/cmcp/v1/blob/fa25...3d98","sig":{"alg":"ed25519","key":"<b64>","sig":"<b64>"},"needs":{"proto":2}}
```

- **Identity** is `(id, version, sha256)`. A different hash is a different pack, whatever the version says.
- `kind`: `layout`, `sounds`, `art`, `theme`, `definition`.
- Per-file caps: layout 1 MiB (inline up to 64 KiB); sound manifest 256 KiB, sound file 2 MiB, whole sound pack 16 MiB; theme per rendition 256 KiB (gpu) or 64 KiB (cell).
- A client compares each entry with its cache by `sha256`. If it has the exact hash it does nothing; otherwise it fetches **when it needs it** (lazy: only the packs of its current scope and screen, deferring the rest). `Hello.packs.cache` tells the server what it holds.

### 10.2 Which mechanism

| Size | Mechanism |
|---|---|
| up to 128 KiB (should be 64 KiB or less) | **inline chunks** over CMCP: no web server needed |
| larger packs, all sound files | **static content-addressed HTTPS files** |
| per-player entitlements, signed expiring URLs | an optional **dynamic service** honouring the same contract |

A game with only small packs needs no web server at all.

**Inline transfer.**

```
Client -> Cobra.Pack.Get   {"id":"fspace-std","version":"1.0.0","sha256":"fa25..."}
Server -> Cobra.Pack.Data  {"id":...,"sha256":...,"part":1,"parts":3,"data":"<base64>"}     x parts
(Cobra.Pack.Cancel from the client; Cobra.Pack.Fail {err} from the server)
```

Each chunk carries at most 12 288 raw bytes; `parts` is at most 64; the server paces at one chunk per 50 ms and runs one transfer per connection at a time. The client verifies the SHA-256 and size at the end; a missing part for 30 s or a conflicting duplicate ends the transfer. Definitions use `Cobra.Defs.Data` the same way.

### 10.3 Static content-addressed HTTPS

Given an origin `O` and base path `B` (default `/cmcp/v1`, announced as `Welcome.assets.{origin,base}`):

| URL | Content | Headers |
|---|---|---|
| `O B/blob/<sha256>` | the exact bytes whose SHA-256 is `<sha256>` | `Content-Type` per kind, `Content-Length`, `ETag: "sha256-<hash>"`, `Cache-Control: public, max-age=31536000, immutable` |
| `O B/index.json` | optional listing | `no-cache` |

The URL contains the hash, so content never changes. `Welcome.packs` carries the same information as the index, so the index is optional.

**Where things are served: ask, then be told.** The client asks (`Cobra.Defs.Get`, `Cobra.Pack.Get`); the server answers with a `Ref` carrying the `url`, which may differ per request (another port, a mirror, a signed expiring URL). `Welcome.assets.routes` may carry per-kind routes (`definition`, `sounds`, ...). A `Ref` url MUST be `<route origin><route base>/blob/<sha256>` for a route announced in **this connection's** `Welcome`; a client MUST NOT follow a url on any other origin. A game with no web host serves the definition and small packs inline.

### 10.4 Fetching rules (client)

1. Only the client's **native side** makes the request, never a web view.
2. **Origin rule:** `https://`, and the host equals the host the player connected to, or is an origin the player allowed for this game. A different port on the same host needs no extra permission; a different host is asked once and remembered per game. Redirects: only same-origin, at most 2.
3. **Local games.** When the game host the player connected to is itself loopback (127.0.0.1, ::1, localhost), a client MAY accept an `http://` asset origin that is loopback and exactly the one announced in this connection's `Welcome`. A remote game can never trigger it. A developer flag `dev_allow_loopback_http` (off by default, never in release builds) covers the remaining development cases, and `dev_trust_loopback_selfsigned` a self-signed certificate on loopback only. Non-loopback `http://` is always refused.
4. **Limits:** 10 s without a byte, 60 s total per pack, 120 s per sound file; response size at most the announced `size`; at most 4 concurrent fetches; 2 retries on 5xx (2 s, 8 s back-off); no retry on 404.
5. TLS validates normally.
6. **Verify before use:** SHA-256 over the bytes equals `sha256`, then parse and validate against the schema; only then store and hand over. A failure at any step discards the bytes, keeps any previously cached good version active, and lets the session continue (built-in screens until a good pack exists). The location is trusted only for transport, never for content.

### 10.5 The cache

Key `(game host, sha256)` to verified bytes plus `(id, version, kind, fetched)`. Different games never share entries. 256 MiB cap, least-recently-used eviction of packs not currently referenced. `Hello.packs.cache` reports the 16 most recent. A client shows every transfer in the notice line: "Downloading <name> pack...", then "Downloaded" or "Could not download <name>: <reason>, using built-in".

### 10.6 Consent, signatures and updates

- **`pack_consent`: `always` (default), `ask` or `never`.** `always`: a pack from the game's own origin is accepted automatically; the pack is still origin-pinned, hash-verified, size-capped, schema-validated, data-only and cached per host. A major version bump or a changed signing key is applied but prints one notice line. `ask`: the player is asked once per game, pack and version. `never`: every announced pack is refused and built-ins are used.
- **Signatures are optional.** `sig {alg:"ed25519", key, sig}` over the 32 raw bytes of the pack's SHA-256. A valid signature from a key pinned in the client skips the prompt; other signers are trusted on first use (a changed key prompts). A signature only ever reduces prompts; it never replaces the hash check.
- **Auto-update:** a new entry with the same id, key, major version and satisfied `needs` installs silently once verified.
- **Rollback:** the client keeps the previous version and reverts if the new one fails validation or the screen raises 3 evaluation errors in a minute.
- **Offline or failed fetch:** the cached version if any, else the built-in screens; the session works either way.

### 10.7 Hosting

A game needs no dynamic server. The reference game serves blobs from a sidecar web server next to the game; a game with no HTTP server can serve everything inline, or put static files behind any web server. The development tool `cmcp-host` serves the same URL contract (static or FastCGI), with deliberate fault injection for testing clients.

---

## 11. Presentation: surfaces, the common contract and levels

The game describes **intent**; each client maps it to what it can do.

### 11.1 Surfaces

A context type may carry a **presentation**: an ordered preference list of surfaces; the client uses the **first one it supports**.

```json
"world.inventory": {"scope":"world","layout":"game/inventory","presentation":["dock","panel","screen"],
                    "dock":"right","resizable":true,"size":{"w":320,"h":480,"min_w":240,"min_h":200},"title":"Inventory"}
```

Surfaces: `screen` (the main CMCP screen: every client), `panel` (a collapsible pane beside the text pane), `dock` (a pane attached to a window edge, resizable), `float` (a movable, closable pane over the main window). `window` (a separate OS window) is **reserved**: no client announces it, and a game that lists it falls through to the next entry. `dock`, `size`, `resizable` and `title` are **hints**.

**Every list ends in `screen`.** A type whose list omits it is treated as if `screen` were appended, so every context is reachable on every client.

`Cobra.Hello.render.surfaces` lists what the client can present. SquatClient announces `["screen","panel","dock","float"]`; gtf announces `["screen","panel"]`. Absent means `["screen"]`.

### 11.2 The minimal common contract (normative)

Two clients may present the same context very differently and both conform. Every client **must** do only this:

1. Choose the surface as above: the first supported entry; `screen` is the last resort; a remembered player choice may override it.
2. **The main screen is chosen only among contexts presented as `screen`.** The active-context rule (highest priority, ties by `ctx`) applies to those and only those. A context on any other surface does **not** take the main screen; it is shown *in addition* while on the stack. A client that falls back to `screen` for a context lets it compete by priority like any other.
3. **`textport` is the main text pane.** It exists once. A client that presents a layout off-screen omits the node rather than drawing a second pane.
4. **Reachability.** Every context stays reachable on every client.

### 11.3 What is deliberately not defined

How a pane is opened, closed, moved, resized, animated or themed; whether a panel is an in-app pane, a window, a tab or a menu entry; geometry; keyboard and mouse handling; where remembered arrangements are stored. Two clients doing the same thing differently is the intended outcome. A new surface a client invents is not in the protocol until it is added here as an announced name with a defined fallback.

**One command language.** A click, a key or a typed `/command` sends the same verb on every client, and the typed form is echoed. Nothing in the protocol names a window position or a pixel; no message opens or closes a window. **The player decides:** the game says where a context prefers to appear, the client lets the player move, dock, pop out or close it (a close sends `Cobra.Context.Close`), and remembers the arrangement per game and per type.

### 11.4 Levels: how far the game lets a client go

The server says how far a client may take a screen. Levels are numbered 1 to 3:

| level | name | what a client may draw |
|---|---|---|
| 1 | text | the game's text only (and the context's plain description): no widgets |
| 2 | widgets | ordinary widgets drawn plainly |
| 3 | full | the complete look: themed frame, viewscreen, radar, the whole layout |

A context, or its type, may carry `level` (1 to 3): the **most** a client may draw. Absent means 3. The client or player may cap lower; the **effective level is the lower of the two**. Below its effective level a client draws the nearest lower thing it has; the game's text is always there. The level is a cap, not a layout choice.

### 11.5 Ambient state

A type with `ambient: true` shows the **scope-wide state** (for a ship, the alert: a recolour and a glowing border; a hit: a nudge or flash). The data comes from the scope's `always` packages. A client MAY draw no room screens at all (a player setting, off by default) and still show the alert as a coloured edge around the output.

---

## 12. Safety, evolution and versioning

### 12.1 Security rules

1. **Gating.** No CMCP traffic before the client declared it.
2. **No remote code.** Packs, sprites, recipes, themes and expressions are data in total languages. No script, shader or plugin is ever downloaded or executed.
3. **Validate before use; reject whole.** SHA-256, then schema, then every expression, path and limit, before any part is used.
4. **Origin pinning.** Fetches go only to the origin announced in this connection's `Welcome` (part 10.4). Nothing in a pack, sprite, recipe or message causes the client to contact any other host.
5. **Hashes, not trust.** Signatures only reduce prompts.
6. **The real text pane and input bar are inviolable.** No widget may cover, clip or imitate them, read keystrokes or the clipboard, take focus from the input bar, navigate, open windows or links, or make network requests.
7. **Commands are verbs, not text.** The client validates, the server re-validates.
8. **Stale data is dropped.** Owner and epoch checks make a click or message from a previous owner harmless.
9. **Failure is quiet.** On any failed download, bad pack, bad message or resource limit the client drops the item, logs it, keeps the session as plain text (or with built-in screens), and alarms the player only when a prompt is the only way to proceed.

Hostile-content limits (JSON depth 32, strings 64 KiB, 256 package names tracked, 4096 keys per document, control characters stripped from every server string shown, expression depth 16 and length 512, layouts 512 nodes and depth 32, sounds 16 voices and 2 MiB, subscriptions 24, cache 256 MiB, more than 20 malformed frames in 10 s may end the session) apply as in the reference chapter 10.

A squatter MUST rewrite command ids, apply each peer's role, refuse commands while `readonly`, forward only catalogue verbs, keep one cache per game connection, and never expose one peer's traffic to another beyond what the game sent to all.

**Privacy.** The client contacts only the game host and its announced origin. `Hello` reveals the client name and version, render kind, widgets, themes, audio ability and a pack cache of at most 16 entries; it reveals nothing about the local file system or other games. No telemetry is part of CMCP.

### 12.2 Additive-only within an edition

Within CMCP 0.2:

1. **Fields are only ever added.** No field changes meaning or type, is removed, or becomes required.
2. **Unknown keys are ignored** by every receiver; unknown enum values are shown as raw strings; a server answers `bad_args` or `bad_request` only for fields it requires.
3. **Unknown packages, events, commands, widgets, screens and sound events** are ignored or omitted without error.
4. New packages and commands appear in the definition and `Welcome`; clients use what they understand.
5. New message types within `Cobra.*` are allowed only as optional notifications.

### 12.3 Independent version numbers

| Thing | Version | Bumps when |
|---|---|---|
| CMCP edition | `0.<n>` | the protocol changes in a way an older peer would misread (12.4) |
| definition | `format` (int) and semver `version` | `format`: incompatible schema; semver: content (major resets affected scopes live) |
| layout pack, sprite, recipe, sound pack, era map | `format` (int) | the schema changes incompatibly; clients refuse a higher `format` |
| a widget | `widgets` map value (int) | its props or events change incompatibly |
| a pack's content | semver `version` | content changes; major prompts the player again under `ask` |
| a package's data shape | none; additive only | an incompatible shape needs a new package name |

### 12.4 The edition number, and what changes on the wire

CMCP is **0.2**. It becomes **1.0** only when the design has stopped moving; until then expect changes between 0.x editions. A 0.x edition that changes meaning is announced in the change log below, in `Welcome.features` as `deprecated:<item>@<date>`, and by schema `deprecated: true`. A deprecated item keeps working for at least two editions or six months, whichever is longer, and is never reused with a different meaning.

**Planned wire change (not yet released).** The wire currently carries the integer `2` (`Core.Supports.Set ["Cobra 2"]`, `Cobra.Server.proto [2]`, `Cobra.Hello.proto 2`, `needs.proto 2`). The plan is to carry the edition `0.2` instead. Open points to settle before the coordinated gtf and SquatClient release:

- GMCP convention is an integer version in `Core.Supports.Set`. The simplest compliant spelling is a decimal string token, `["Cobra 0.2"]`, matched by first word and read as an edition string; `proto` becomes an array of edition strings (`["0.2"]`). A server MUST then compare editions as strings, not integers.
- The Evennia test game and both clients must change together, and the test game should keep answering the old `Cobra 2` for one release so installed builds are not stranded.
- A server that receives an unknown edition applies part 3.2 (silence plus the upgrade line), so a mismatch still ends in a working text game.

Until that release ships, **`Cobra 2` on the wire means exactly this edition (0.2).**

### 12.5 Reserved names

| Prefix | Owner |
|---|---|
| `Core.*` | the GMCP standard (CMCP uses it only as GMCP defines) |
| `Cobra.*` | CMCP control plane: handshake, definitions, scopes, contexts, layouts, subscriptions, commands, events, packs |
| `Sound.*` | CMCP audio |
| `CobraFiles.*` | the optional file-sharing extension (part 13) |
| `Voice.*` | **reserved** for voice signalling; unused |
| `Client.*`, `Char.*`, `Room.*`, `Comm.*`, `Group.*` | other GMCP standards; CMCP does not use them |
| `Xp.*` | experimental, any implementer, no stability promise |
| `Game.<Name>.*` | a game's own additions, outside CMCP |
| any package a **definition declares** (`Space.*`, `World.*`, ...) | the game, through its definition |

Event ids, command names and widget names are lower-case; a game-specific one SHOULD carry a prefix (`fs_`, `fs.`) to avoid clashes with future names.

### 12.6 Reserved extension: scripted themes

Anything a data theme cannot express is reserved for a future **jailed remote Lua** tier: a sandboxed script bound to the scene and widget API, delivered, hashed and consented separately, as its own pack kind. It is not part of this edition; a data theme keeps working unchanged when it arrives.

### 12.7 Change log

- **0.2, 2026-12-03 (additive).** Part 4.5 describes the squatter handshake as built (WaypointMU's CMCP core): `kind:"squatter"`, the union, `peers` with the host's own screen, a re-Hello only on change, and the no-peer announcement of the expected display class. The peer-presents path (`cmcp` squatter-wire feature) stays designed, not built.
- **0.2 (2026-11-16).** First master specification. Describes the edition previously called "CMCP 2" (scopes, typed contexts, negotiated definition, layouts, levels, surfaces). The wire still says `Cobra 2` until the coordinated release (12.4).

---

## 13. Optional extension: file sharing (`CobraFiles`)

File sharing is **not part of CMCP**. It is a separate optional extension with its own GMCP package, `CobraFiles`, negotiated separately. Many games and clients will never implement it; neither is a gap. If either side does not, no `CobraFiles.*` message is ever sent and nothing in parts 1 to 12 depends on it.

**Status: designed, not implemented.** Principles: the server decides everything (size, types, targets, retention, transport); bytes never go client to client; every file action has a typed form that works in a plain terminal client; safe by default (allow-listed types, size caps, hash verification, a sandbox folder, nothing ever executed); reuse part 10 (location told on request, origin rule, hash verification, native side only).

### 13.1 Gate

```
Client -> Core.Supports.Set   ["Cobra 2", "CobraFiles 1"]
Server -> CobraFiles.Server   {"proto":[1],"methods":["http","inline"],"max_size":8388608,
                               "types":["image/png","image/jpeg","image/webp","image/gif","text/plain","application/pdf"],
                               "quota_bytes":52428800,"retention_s":604800,"targets":["room","player"],"scan":false,"moderated":false}
Client -> CobraFiles.Hello    {"proto":1,"send":true,"receive":true,"methods":["inline","http","s3"],"max_inline":262144}
```

The server sends `CobraFiles.Server` only to a connection that announced `CobraFiles`. The method used is the first of the server's list that the client also lists; no common method means no file sharing. The extension does not itself require CMCP.

### 13.2 What is allowed right now: `CobraFiles.State`

Sharing can be switched per room, per player, per target or at any moment. The server says what is currently allowed:

```
Server -> CobraFiles.State  {"send":false,"receive":true,"reason":"disabled_here","hint":"No file sharing in the Brig.","until":null}
```

`reason` is `disabled_here`, `restricted`, `disabled`, `maintenance` or `quota`; `targets`, `types`, `max_size` may narrow the offer. The server sends it once after `CobraFiles.Hello` and again whenever the answer changes. **The server is authoritative:** it checks the real answer on every offer, upload and delivery and refuses with `CobraFiles.Deny` whatever the client believed. A client reflects `State` at once (disabling drop targets and printing the hint); a share already visible stays visible. The server does not queue shares for later.

### 13.3 Methods and flow

| method | where the bytes go |
|---|---|
| `inline` | chunked over CMCP, capped by `max_inline` (default 256 KiB): the fallback |
| `http` | the game's own file service (the process that serves packs can accept uploads and serve downloads): one `PUT` to a one-time upload url, one `GET` per read url |
| `s3` | an S3-compatible bucket: a write-only presigned url for the sender, a read-only presigned url for recipients; credentials never leave the server |

```
sender  CobraFiles.Offer {id,name,size,mime,sha256,to,caption}      -> server checks permission, quota, size, type, rate
        <- CobraFiles.Slot {id,file,method,upload{url,method,headers,expires,max_size}}   or CobraFiles.Deny {id,err,hint}
        upload by PUT (http, s3) or CobraFiles.Chunk (inline)
        CobraFiles.Done {id,file,size,sha256}                       -> server verifies size, hash, sniffed type, scan
        <- CobraFiles.Ok {id,file}                                  -> CobraFiles.Share {file,from,name,size,mime,sha256,thumb?,caption,read{url,expires}|inline} to recipients
recipient  CobraFiles.Get -> CobraFiles.Link or CobraFiles.Data     (a fresh read link, or inline data)
server     CobraFiles.Revoke                                        (moderation or expiry: the client forgets the share and deletes its copy)
```

`Deny` reasons: `too_large`, `type_not_allowed`, `quota`, `rate_limited`, `not_permitted`, `unavailable`, `disabled_here`, `restricted`, `disabled`, `recipient_unavailable`.

**Server checks.** Before the slot: sharing is enabled here and now, the player may send, quota and rate, size and type against the offer, the target exists and is reachable. After the upload: stored size equals announced and is within the cap; the sha256 equals the announced one; the type is **sniffed from the bytes** and matches `mime` and the allow-list (never the extension); the optional scan passes. The write url is single use, short lived (default 300 s), size-limited and content-type pinned; the read url is read-only, unguessable and expiring.

**Client rules.** Only the native side makes requests, over HTTPS, to an origin announced in this connection's routes. It verifies sha256 and size before showing or saving, decides how to show from the sniffed type, decodes images with a pixel cap, **saves other types rather than opening them**, writes only to its own sandbox folder with sanitised names that never overwrite, asks consent on the first file from a player or game (an image up to a player-chosen size may auto-load), and never executes or opens a received file with another program.

### 13.4 Typed commands

| typed | does |
|---|---|
| `file send <target> <path> [caption]` | offer and upload (`<target>` is `room`, a player name, or a channel) |
| `file list` | the shares this client holds |
| `file save <id> [name]` | download and save a share |
| `file show <id>` | show an image share (a panel in SquatClient, a half-block preview in gtf, otherwise "saved to ...") |
| `file drop <id>` | forget a share and delete the cached copy |

These are client commands, not server verbs; the server sees only `CobraFiles.*` messages. Optional widgets `file-drop` and `file-list` appear in layouts when the extension is on.

**Open questions:** whether channels are a first-edition target; which scanner an operator uses (an operator choice, not protocol); how to tell the player their remaining quota; whether small images may be shown inline in the text output.

---

## 14. Where the detailed reference lives

This document is the master description. These files hold exhaustive detail and remain in force until they are folded in; where they appear to disagree with this document, this document wins and the discrepancy is a bug to fix.

| Topic | Reference |
|---|---|
| Layout pack grammar, every widget's properties, the expression language, actions, interaction model of the cell renderer, the screen menu, alert control, notice line | `06-layout-packs.md` |
| Sprites, tiers, schematic zones, viewscreen scenes, authoring | `07-art.md` |
| Sound events table, staging, recipes, eras, fallbacks | `09-audio.md` |
| Theme pack format and the reference themes | `19-theme-packs.md` |
| Package catalogue (state document shapes) | `05-package-catalogue.md`, `schemas/v2/` |
| The role-based crew game (verbs, roles) | `18-role-based-game.md` |
| The full design of the definition, scopes and presentation, with the migration and impact analysis | `20-protocol-v2.md` |
| File sharing, full draft | `21-file-sharing.md` |
| Conformance vectors | `conformance/` and `conformance/v2/` |
| Machine-readable schemas | `schemas/` and `schemas/v2/` |

Chapters 1 to 4, 8 to 11, 16 and the migration parts of 20 describe the earlier generation and its migration. Their still-valid content is incorporated above; the rest is history.
