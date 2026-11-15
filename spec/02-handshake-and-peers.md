# 2. Handshake, capabilities and the squatter model

Schemas: `cobra.server.json`, `cobra.hello.json`, `cobra.welcome.json`, `cobra.bye.json`, `cobra.error.json`.
Examples: `examples/messages/Cobra.Server--*.json`, `Cobra.Hello--*.json`, `Cobra.Welcome--std.json`; transcript `examples/transcripts/01-full-session.txt`.

## 2.1 The sequence

```
(GMCP is on, chapter 1.3)
Client → Core.Hello            {"client":"SquatClient","version":"0.0.3"}          standard GMCP, informational
Client → Core.Supports.Set     ["Cobra 1"]                                         the gate (1.5)
Server → Cobra.Server          {"proto":[1],"server":"CobraMUSH","game":"...","build":"...","max":65536}
Client → Cobra.Hello           {"proto":1,"client":{...},"max":262144,"render":{...},"widgets":{...},...}
Server → Cobra.Welcome         {"proto":1,"session":"s-7f3a91","packages":[...],"commands":[...],"consoles":[...],"assets":{...},"packs":[...]}
Server → Cobra.Console         current console state, if the player is already manning one (reason "resume")
```

## 2.2 `Cobra.Server`

| Field | Req | Meaning |
|---|---|---|
| `proto` | yes | array of protocol versions the server speaks, e.g. `[1]` |
| `server` | yes | `"CobraMUSH"`, `"Evennia"`, ... |
| `game`, `build` | no | human-readable |
| `max` | yes | largest GMCP body (bytes) the server accepts from the client |

## 2.3 `Cobra.Hello`

The client picks `proto` = the highest version in both lists. If there is none it sends `Cobra.Bye{no_common_version}` instead (vector `no-common-version-client`).
A server that receives a `proto` it does not speak sends `Cobra.Bye{no_common_version}` and ends CMCP for the connection (vector `no-common-version-server`).

| Field | Req | Meaning |
|---|---|---|
| `proto` | yes | chosen version |
| `client` | yes | `{name, version, kind}`; `kind` is `gui`, `tty`, `squatter` or `headless` |
| `max` | no | largest body the client accepts from the server (default 16 384) |
| `render` | no | `{kind: cell|gpu, fps}`: the two renderer classes (`cell` = gtf, 24-bit UTF-8 cells; `gpu` = SquatClient, WebGL). Absent: no renderer |
| `widgets` | no | the **optional** widgets implemented, name → version (`{"scope":1,"lights":1}`); core widgets are implied (2.3.1) |
| `themes`, `theme` | no | theme names the client has, and the player's current choice (informational; the server may use it to pick `suggest_theme`) |
| `audio` | no | `{play, formats[ogg|wav], recipes, voices}`; absent or `play:false` means the server MUST NOT expect sound |
| `packs` | no | `{formats[1], inline, https, cache[{id,version,sha256}]}`: which pack mechanisms the client supports and which packs it already holds |
| `peers` | no | squatter only (2.7) |

The server MUST treat every absent capability as "not supported": no optional widgets means `scope`/`lights` are not drawn, no `audio` means no `Sound.*`.

### 2.3.1 Required, not negotiated

Because both clients are ours, what every client needs is **required** rather than negotiated. A client that speaks CMCP v1 **and has a renderer** (`render.kind` present) MUST implement:

- the **core widget set** (7.11: `textport`, `label`, `bar`, `bar-list`, `list`, `table`, `gauge`, `graph`, `button`, `toggle`, `slider`, `joystick`, `radar`, `schematic`, `viewscreen`, `contact-picker`, `team-assigner`, `group-picker`);
- the **core packages**: `Space.Ship.Status`, `Space.Damage.Stat`, `Space.Damage.Teams`, `Space.Power`, `Space.Power.Group`, `Space.Ops.Stat`, `Space.Tractor`, `Space.Contacts`, `Space.Nav`, `Space.Weapons`, `Space.Shields`, `Space.Scan.Report`, plus `Cobra.Event`;
- the **built-in `std.*` screens** (`std.sensors`, `std.power`, `std.tactical`, `std.damage`, `std.operations`, `std.helm`) — there is therefore no `screens` capability field.

What stays negotiated is only what is genuinely optional: **audio** (`Hello.audio`), the optional widgets `scope` and `lights` (`Hello.widgets`), the optional packages `Space.Fuel` and `Space.Comms` (a client that does not use them simply never subscribes), and the pack mechanisms (`Hello.packs`). A client without a renderer (a headless script client, a squatter without peers) omits `render`; the server then sends it no screens, no packs it cannot use, and no sound.

## 2.4 `Cobra.Welcome`

| Field | Req | Meaning |
|---|---|---|
| `proto`, `session` | yes | chosen version; an opaque connection-scoped id |
| `server`, `ship` | no | descriptive; the ship the player is aboard (details come in `Cobra.Console`) |
| `packages` | yes | the data/event packages this server can send (`Space.Power`, ...) |
| `commands` | yes | the command catalogue (chapter 4): name, consoles, mutating, equivalent text, args, rate |
| `consoles` | no | consoles that exist, with the screens usable on each |
| `limits` | no | `max_subs`, `cmd_rate_per_s`, `max_msg`, `max_resync_per_s` |
| `assets` | no | `{origin, base}` where packs and sounds are served (chapter 8) |
| `packs` | no | pack entries `{id, kind, version, sha256, size, inline?, url?, sig?, needs}` |
| `features` | no | free-form flags, e.g. `sound.recipes`, `ships`, `packs.inline` |

`Welcome` is the point where CMCP is READY. After it the server MAY send `Cobra.Console` and data; the client MAY send `Subscribe`, `Cmd`, `Resync`, `Pack.Get`.
Because the command list and package list come from the server, **a client MUST build its buttons from `commands` and MUST NOT hard-code verbs** (built-in `std.*` screens are written against the catalogue of chapter 4 and are disabled per command when the server does not list it).

## 2.5 Re-Hello: capabilities change

A client sends `Cobra.Hello` again whenever its capabilities change in a way the server should know: a squatter peer attaches or detaches, the player changes the theme or turns audio on or off, a pack finished downloading (`packs.cache`). The server answers with a new `Cobra.Welcome`. Subscriptions and console state persist across a re-Hello unless the server's answer invalidates them (it then sends `Cobra.Subscribed` with the corrections). A re-Hello never restarts sequence numbers.

## 2.6 Ending and reconnecting

- `Cobra.Bye {reason, text?}` ends CMCP for the connection in either direction. Reasons: `no_common_version`, `client_request`, `server_shutdown`, `protocol_error`, `disabled`.
- A new TCP connection is a new handshake from `off`. The client's `Hello.packs.cache` lets the server see which packs it already has. If the player is manning a console, the server sends `Cobra.Console` (reason `resume`) straight after `Welcome`, followed by full snapshots (seq 1) of the subscribed packages.
- There is no session resume across connections in v1; `session` is informational.

## 2.7 The squatter model

A squatter (the built-in squatter of gtf and SquatClient, or `squatterd`) owns the telnet connection to the game and lets several UI clients (peers) attach. To the game it is one client; to its peers it is the server.

**Handshake.** The squatter performs layers 1 to 4 with the game on behalf of its peers:

- `Cobra.Hello.client.kind = "squatter"`; `Hello.widgets` is the **union** of the optional widgets attached peers implement; `audio` likewise (`audio.play` is true if any peer can play); `render` is present if any peer has a renderer (the richest class, `gpu` over `cell`). `Hello.peers` lists `{id, kind, role, widgets}` per peer. The squatter sends a new `Hello` (2.5) whenever a peer attaches or detaches. With no peers attached it still declares CMCP and keeps its caches warm, but omits `render` and sets `audio.play:false`.
- The squatter MUST keep, per connection and per package, the latest full state and `seq` (the existing `state.get` snapshot of the squatter protocol already stores the latest GMCP value per package), and the current `Cobra.Console`, `Welcome`, and the set of packs.

**Fan-out downstream.** Every game→client CMCP message is delivered to every peer that has declared CMCP, filtered by that peer's own interest:
- data packages only to peers whose subscription set (below) includes the package;
- `Cobra.Console`, `Cobra.Event`, `Sound.*`, `Cobra.Welcome` to every CMCP peer; `Sound.*` only to peers with audio.
A peer that attaches late receives the cached `Welcome`, `Cobra.Console`, and a **full** state of each package it subscribes to (synthesised from the cache with the current `seq`; a peer's `Cobra.Resync` is answered from the cache without involving the game unless the cache is empty).

**Subscriptions upstream.** The squatter subscribes to the game for the union of its peers' sets (plus the console's implicit set) and unsubscribes when no peer needs a package. Per-peer rate limits are applied by the squatter.

**Commands upstream.** A peer's `Cobra.Cmd` is forwarded to the game with a squatter-assigned `id` (the squatter keeps a map `upstream id → (peer, peer id)`) and the reply is routed back with the peer's id restored. Two peers can therefore never collide on ids. `epoch` is passed through. Rate limits apply per peer and in total.

**Permissions.** The peer's role gates CMCP exactly as it gates typing (viewer: no `Cobra.Cmd`; operator and admin: allowed). `squatter_restrict` levels (`shell`, `file`, `world`) do not change CMCP behaviour because a CMCP command can only be a verb the server listed; but the squatter MUST NOT accept from a peer anything other than catalogue verbs, MUST apply the server's `rate_per_s`, and MUST refuse commands while the game says `readonly`.

**Packs and sounds.** Each peer fetches and verifies its own packs (chapter 8) from the origin the game announced; a squatter MAY cache and relay verified bytes to a peer that cannot reach the origin. Sound is played by peers, never by the squatter itself.

**Carrying CMCP to peers.** The squatter protocol (SWP) must be able to (a) deliver any game GMCP frame to a peer unchanged, tagged with the connection/session id, (b) accept a GMCP frame from a peer and map it as above, (c) carry a peer's capability announcement. The existing events (`gmcp` message with `Package`+`Data`, `state.get` with the per-package snapshot, `gmcp.send`) are sufficient for (a) and for sending, but not for id rewriting and per-peer subscriptions: a small SWP extension (feature name `cmcp`) is required. Its definition belongs in the squatter documents and is listed in chapter 14.

## 2.8 What a minimal client does

A client without a renderer (a script) MAY still declare CMCP to receive `Space.*` data for scripting (`gmcp_get` in gtf) and `Cobra.Event`; it sends `Hello` with no `render`, no `widgets` and no `audio`, and the server will not expect screens. A client that does not want CMCP at all simply never sends `Core.Supports.Set` with `Cobra`.
