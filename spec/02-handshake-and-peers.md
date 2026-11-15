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
| `input` | no | input devices: `{mouse, keyboard, gamepad, touch, drag_drop}` (booleans; `keyboard` is always `true`). `mouse` is `true` only when the client has **enabled pointer reporting and verified that events arrive** (6.12); a squatter sends the **union** of its peers. The server uses it **only for presentation hints** (offering pointer-only widgets, stick-rate streaming) and MUST NOT assume a pointer exists |
| `context` | no | `true`: the client implements the context stack (`Cobra.Context`, 3.3). Without it the server sends only `Cobra.Console`. Clients with a renderer SHOULD always send it |
| `widgets` | no | the **optional** widgets implemented, name → version (`{"joystick":1,"scope":1,"lights":1}`); core widgets are implied (2.3.1). Only optional widgets are listed: `joystick` (SquatClient, `gpu`), `scope`, `lights` |
| `themes`, `theme` | no | theme names the client has, and the player's current choice (informational; the server may use it to pick `suggest_theme`) |
| `audio` | no | `{play, formats[ogg|wav], recipes, voices}`; absent or `play:false` means the server MUST NOT expect sound |
| `packs` | no | `{formats[1], inline, https, cache[{id,version,sha256}]}`: which pack mechanisms the client supports and which packs it already holds |
| `peers` | no | squatter only (2.7) |

The server MUST treat every absent capability as "not supported": no optional widgets means `scope`/`lights` are not drawn, no `audio` means no `Sound.*`.

### 2.3.1 Required, not negotiated

Because both clients are ours, what every client needs is **required** rather than negotiated. A client that speaks CMCP v1 **and has a renderer** (`render.kind` present) MUST implement:

- the **core widget set** (7.11: `textport`, `label`, `bar`, `bar-list`, `list`, `table`, `gauge`, `graph`, `button` (with `hold_ms`), `toggle`, `slider`, `helm-controls`, `radar`, `schematic`, `viewscreen`, `contact-picker`, `team-assigner`, `group-picker`, `sector-map`, `portrait`, `log`, `pad-diagram`);
- the **core packages**: `Space.Ship.Status`, `Space.Damage.Stat`, `Space.Damage.Teams`, `Space.Power`, `Space.Power.Group`, `Space.Ops.Stat`, `Space.Tractor`, `Space.Contacts`, `Space.Nav`, `Space.Weapons`, `Space.Shields`, `Space.Scan.Report`, plus `Cobra.Event`;
- the **built-in `std.*` screens**: `std.operations`, `std.power`, `std.damage`, `std.sensors`, `std.tactical`, `std.helm`, `std.shiproom`, `std.command`, `std.engineering`, `std.communications`, `std.medical`, `std.security`, `std.transporter`, `std.cargo`, `std.away` (18.2.1 maps them to consoles and rooms) — there is therefore no `screens` capability field;
- the **context stack** (3.3) and the **chunked command catalogue** (`Cobra.Commands`, 4.8).

What stays negotiated is only what is genuinely optional: **audio** (`Hello.audio`), the optional widgets `scope` and `lights` (`Hello.widgets`), the optional packages `Space.Fuel` and `Space.Comms` (a client that does not use them simply never subscribes), and the pack mechanisms (`Hello.packs`). A client without a renderer (a headless script client, a squatter without peers) omits `render`; the server then sends it no screens, no packs it cannot use, and no sound.

## 2.4 `Cobra.Welcome`

| Field | Req | Meaning |
|---|---|---|
| `proto`, `session` | yes | chosen version; an opaque connection-scoped id |
| `server`, `ship` | no | descriptive; the ship the player is aboard (details come in `Cobra.Console`) |
| `packages` | yes | the data/event packages this server can send (`Space.Power`, ...) |
| `commands` | yes | the command catalogue (chapter 4): name, who may use it, mutating, equivalent text, args, rate; if the catalogue is too large for one body, this is part 1 and `commands_parts` says how many `Cobra.Commands` messages complete it (4.8) |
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

**Carrying CMCP to peers.** The squatter protocol (SWP) needs a small extension, feature name **`cmcp`**, defined in 2.7.1 so that workstream W (chapter 14) can start.

### 2.7.1 The SWP extension `cmcp`

The squatter and a peer negotiate the feature like the existing SWP features (the squatter's `ext.gtf` mechanism of `docs/SWP-GTF.md`); the messages below are SWP messages (the squatter protocol's own JSON envelope; the field `t` is the message type). They carry CMCP messages **unchanged** inside a `pkg`/`payload` pair, so a peer's CMCP code is the same as a direct client's.

| Message | Direction | Fields | Meaning |
|---|---|---|---|
| `cmcp.caps` | peer → squatter | `render`, `widgets`, `context`, `audio`, `themes`, `packs` (the content of a `Cobra.Hello` without `proto`/`client`) | the peer's capabilities, sent on attach and whenever they change; the squatter recomputes the upstream `Hello` (2.7) and sends it when the combined capabilities changed |
| `cmcp.attach` | squatter → peer | `welcome` (the cached `Cobra.Welcome`), `commands` (all parts), `rev`, `ship`, `stack` (the contexts, as in `Cobra.Context op set`), `data` (`{package: {seq, d}}` full states of the packages that peer will subscribe to), `packs` | the **replay** a late peer needs; after it the peer is in sync and receives live frames. The squatter synthesises it from its cache; it does not ask the game |
| `cmcp.frame` | squatter → peer | `session`, `pkg`, `payload` | one game→client CMCP message, filtered for this peer (data only for packages in the peer's subscription set; `Cobra.Context`/`Console`/`Event`/`Sound.*` to every CMCP peer; `Sound.*` only to peers with audio) |
| `cmcp.frame` | peer → squatter | `pkg`, `payload` | a client→game CMCP message: only `Cobra.Cmd`, `Cobra.Context.Close`, `Cobra.Subscribe`, `Cobra.Unsubscribe`, `Cobra.Resync`, `Cobra.Pack.Get/Cancel`. The peer never sends `Cobra.Hello` (the squatter owns it) |
| `cmcp.error` | squatter → peer | `ref`, `code`, `text` | the squatter refused (viewer role, not catalogue verb, rate) |

Rules:
1. **Ids.** A peer's `Cobra.Cmd` keeps the peer's own `id` on the peer side. The squatter maps it to an upstream-unique id (a counter), remembers `upstream id → (peer, peer id)` for 60 s, forwards the command, and when `Cobra.Reply` returns, restores the peer's id and delivers it as `cmcp.frame` to that peer only.
2. **Subscriptions.** The squatter keeps, per peer, the explicit set and the implicit set derived from the context stack the game announced; the package reference counts of 3.3.2 are kept **per peer and in total**. It subscribes upstream for the union and unsubscribes when the total reaches zero. A peer's `Cobra.Resync` is answered from the squatter's cache with a synthesised full message at the cached `seq` (no round trip to the game) unless the cache is empty.
3. **Late attach.** `cmcp.attach` always ends with `rev` equal to the game's latest `rev`; a peer's `rev` counter starts from it. A peer that falls behind a bounded queue is dropped and re-attached with a fresh `cmcp.attach`.
4. **Roles.** `viewer` peers may not send `Cobra.Cmd` (`cmcp.error` `not_permitted`); `operator` and `admin` may. `squatter_restrict` is unchanged. The squatter forwards only verbs in the game's catalogue and applies the verb's `rate_per_s` per peer.
5. **Packs and sounds** are fetched by each peer itself (8.4); the squatter may offer its verified cache over `cmcp.frame` (`Cobra.Pack.Data` chunks) to a peer without network access.
6. **Ship and epoch.** A ship or epoch change in a game message clears the squatter's caches for that connection, exactly like a client's state (16.3); peers receive the message and clear theirs.

## 2.8 What a minimal client does

A client without a renderer (a script) MAY still declare CMCP to receive `Space.*` data for scripting (`gmcp_get` in gtf) and `Cobra.Event`; it sends `Hello` with no `render`, no `widgets` and no `audio`, and the server will not expect screens. A client that does not want CMCP at all simply never sends `Core.Supports.Set` with `Cobra`.
