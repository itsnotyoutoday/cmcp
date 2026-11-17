# 20. CMCP 2: scopes, context types, layouts and a negotiated definition

> **ALPHA, IN ACTIVE DEVELOPMENT.** CMCP 2 is not frozen: the user tests it against real clients and the design follows what works and what reads well (for example the level cap in 20.14.9 and the rules in 20.14.1a came from that). Nothing here is a finished standard; expect changes. Nothing is deployed to a public game other than the dual-serving testgame on nexus, where released v1 clients keep working unchanged.


**Status: design for review. Nothing in this chapter is implemented. It supersedes the idea of stretching v1 (a ship-less `Cobra.Context`
would change a required field, which chapter 11.2 says is a version bump).** Chapters 1 to 19 describe v1 and stay valid for v1 peers.

## 20.1 Why, and what stays

v1 grew out of one game (a starship simulator), and it shows: `Cobra.Console` and `Cobra.Context` both require a `ship`, "no ship" means "no
screens", and the clean-up rules list the packages by name (`Space.*`, `Ship.*`, `Crew.*`...). A lobby, a town square, a shop or a character
screen cannot have a screen, and a game that is not about ships has to pretend.

The mechanics underneath are already general: layout packs, widgets, bindings, packages with subscriptions, verbs, themes, sounds, a
context stack with priorities and reference-counted subscriptions. v2 keeps all of that and removes the one thing that is not general:

| v1 | v2 |
|---|---|
| a **ship** is the foundation; `Cobra.Console` and `Cobra.Context` are ship-bound | a **scope** owns the lifetime of contexts; the ship is **one scope** a game may declare |
| contexts have five fixed kinds | contexts have a **type** the game defines (`ship.room`, `world.place`, `shop.counter`...) |
| `Cobra.Console` is a special message | a console is a context of type `ship.console`; there is no `Cobra.Console` |
| "no ship" sentinel (`ship.id = none`) | `Cobra.Scope` with `owner: null` for any scope |
| the client has `std.*` screens and the game picks one | a **layout** (what to draw) is separate from a **context** (where you are, which data, which verbs) |
| the set of packages, verbs and screens is fixed by the spec and `Cobra.Welcome` | a **definition document** the game sends once, versioned and hash-identified |
| version = `proto` list in `Cobra.Server` | the same, plus the **GMCP gate names the version** (20.2) so old and new builds never see each other's messages |

What does **not** change: GMCP framing (chapter 1), packages and the `Cobra.Subscribe` family (3.2), the command catalogue and `Cobra.Cmd` /
`Cobra.Reply` (chapter 4), layout packs, widgets, themes, sprites (chapters 6, 7, 19), sound (9), the pack transfer machinery (8), notices (6.16),
the evolution rules (11.1) and the security chapter (10).

## 20.2 Negotiation: two builds that must never break each other

**Constraint (decided).** CobraMUSH, when it gets CMCP, speaks **only v2**. Clients built after this change speak **only v2**. Builds already
released speak **only v1** and keep working against v1 servers. A server that is being tested now (the Evennia testgame) speaks **both**.
Nobody is asked to translate; nobody sees a message they do not understand.

### 20.2.1 The gate names the version

v1 already has the gate: the client announces what it supports with the standard GMCP message `Core.Supports.Set` (1.5):

```
v1 client → Core.Supports.Set   ["Cobra 1"]
v2 client → Core.Supports.Set   ["Cobra 2"]
```

GMCP is meant to work this way: a server sends packages the client announced, at the version announced. **Caution (measured):** the v1 reference
server and the v1 client code only match the package **prefix** `Cobra` and ignore the number (`sdks/go/session/server.go:158`), so an existing v1
server that sees `Cobra 2` may still answer with `Cobra.Server {"proto":[1]}`. The rules below are therefore written so that **both** outcomes
(silence or a v1 answer) end in a working text session, and the `proto` list in `Cobra.Server` is the binding check, with the gate as the first filter.

- A **v2 client** sends `["Cobra 2"]` only. It never announces `Cobra 1`.
- A **v1 client** sends `["Cobra 1"]` and is unchanged.
- A **server** looks at the announced `Cobra <n>` and serves **that** version for the whole connection. A server that speaks several versions
  keeps one protocol state per connection, chosen at this moment. A connection never changes version.
- If a client announced several (a future bridging client), the server picks the highest it speaks and says so in `Cobra.Server.proto`.

`Cobra.Server` and `Cobra.Hello` keep their `proto` fields (2.2, 2.3) as a **confirmation**, not as the gate:

```
Server → Cobra.Server  {"proto":[2], "server":"CobraMUSH", "game":"...", "def":{"id":"cobramush","version":"2.1.0","sha256":"..."}, ...}
Client → Cobra.Hello   {"proto":2, "client":{...}, "defs":[{"id":"cobramush","version":"2.0.0","sha256":"..."}], "render":{...}, ...}
```

### 20.2.2 What every pairing does

| client | server | result |
|---|---|---|
| v1 build | v1-only server | as today |
| v1 build | v1+v2 server (testgame) | the server serves **v1**, byte-for-byte what it serves today |
| v1 build | **v2-only server (CobraMUSH)** | no `Cobra 1` support: the server sends **no CMCP** (not even `Cobra.Server`, which a v1 client would answer with a silent `Bye`). The player gets the **normal text game**, plus one plain-text line (20.2.3) |
| v2 build | v1-only server | either the server sends nothing (the client waits `cmcp_wait`, default 3 s) or it answers `Cobra.Server {proto:[1]}`. Both ways the client **stays a plain MUD client** and shows **one visible notice**: "this game speaks CMCP 1 only: text mode" (v1 today hides this unless `cmcp_debug` is on: that must change). If it answered, the client sends `Cobra.Bye{no_common_version}` so the server stops |
| v2 build | v1+v2 server | v2 |
| v2 build | v2-only server | v2 |

**A mismatch is never an error screen and never a disconnect.** The player always has the text game. Nothing here ends the telnet connection.

**A late answer is honoured.** When `cmcp_wait` expires with no `Cobra.Server`, the client stays a text client, shows its notice and keeps CMCP in the `declared` state. If a
`Cobra.Server` with a common version arrives afterwards (a slow server, a lagging link), the client **proceeds normally** and withdraws the notice; the wait only decides when to tell the
player, never whether to listen.

### 20.2.3 The upgrade line

A v2-only server that sees a client announcing only `Cobra 1` (or a telnet client announcing GMCP with `Core.Hello` of an old CMCP build) sends
**one line of ordinary text** at login, the text of the game's choice, default:

```
This game's graphical console needs a newer client: https://github.com/itsnotyoutoday/squatclient/releases
```

The server learns the client is a v1 build from `Core.Supports.Set` containing `Cobra 1` and no `Cobra 2`. The line is printed once per connection.
No CMCP message is sent, so an old client does not need to understand anything.

### 20.2.4 Telnet-level behaviour is untouched

GMCP stays option 201; `WILL`/`DO` are unchanged. `Cobra` as a package name stays. Only the number after it carries the version.

### 20.2.5 End of support for v1

General rule (11.2): a game announces `deprecated:1@<date>` in `Cobra.Welcome.features` at least six months before it stops serving v1.

**The testgame (decided):** it keeps serving v1 for **one week** after v2 is deployed, because a few people still use the old clients. It announces the date in
`features` and, to every v1 connection, prints the upgrade line of 20.2.3 with the date at login ("this test game stops supporting your client on <date>"). After the date it behaves
as a v2-only server. CobraMUSH never serves v1.

## 20.3 The definition document

A game describes itself once. The document is a JSON file, identified exactly like a layout pack (id, semver `version`, `sha256`), transferred
by the **same machinery** as packs (8: chunked transfer or static hosting by hash, requested with `Cobra.Defs.Get`, 20.3.1), cached by the
client per game id and version.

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
   "ship.console":  {"scope": "ship", "priority": 100, "layout": "by:console", "readonly": true, "titled": true},
   "ship.room":     {"scope": "ship", "priority": 50,  "layout": "by:room"},
   "ship.shiproom": {"scope": "ship", "priority": 35,  "layout": "fspace/shiproom", "ambient": true},
   "ship.away":     {"scope": "ship", "priority": 60,  "layout": "fspace/away", "ambient": false},
   "ship.dock":     {"scope": "ship", "priority": 40,  "layout": "fspace/dock"},
   "ship.event":    {"scope": "ship", "priority": 80,  "layout": "fspace/event"},
   "world.place":   {"scope": "world", "priority": 20, "layout": "fspace/place", "ambient": false}
 },
 "verbs": "commands.catalogue.json",
 "layouts": [{"id": "fspace-federation", "version": "1.4.0", "sha256": "..."}],
 "extends": []
}
```

| Field | Meaning |
|---|---|
| `format` | integer; a client refuses a higher `format` than it knows (it stays a text client and says so, 20.3.4) |
| `id`, `version`, `sha256` | identity, semver, hash of the document bytes |
| `scopes` | the **owners of lifetimes** (20.4.1). Name to `{owner, title}`. A game declares the scopes it needs. `owner: {"id":"id","epoch":true}` means the server announces the owner with `Cobra.Scope`; **`owner: {"fixed":"<id>"}` means the owner never changes**: the client gives the scope that owner (epoch 1) when it loads the definition, so its contexts are accepted with no `Cobra.Scope` at all (the `world` scope of a single game) |
| `packages` | data packages the game uses. `scope` says whose lifetime they belong to (so "drop every `Space.*` when the ship goes" is data, not spec text); `always` marks packages that are implicitly subscribed while the scope has an owner; `schema` names a schema file (hosted with the definition) |
| `context_types` | the game's context types: scope, default `priority`, default `layout`, `readonly`, `ambient`, `ttl_s`, `theme`. A layout value `by:<field>` (`by:id` or `by:console`) means "the screen named by that field of the context": the client takes the context's `id` (for `by:console` and `by:room` the part of the key after the colon, else the `id`), looks for a screen of that name in the layout packs the definition lists (first match wins) and falls back to `std.<name>` (the v1 way: console `helm` shows the pack's `helm` screen). A context that carries an explicit `layout` never needs it |
| `verbs` | the command catalogue (chapter 4), chunked as today |
| `layouts` | the layout packs the game uses; the client fetches those it lacks (8.8 consent applies) |
| `extends` | other definitions this one builds on (for a shared `cobra-core` definition of common types, 20.3.5) |

### 20.3.1 Announcing and fetching: **on request**

The server **announces** the definition; it never pushes the document. The client **asks** for it when it does not already hold exactly that hash.

1. `Cobra.Server.def` (and `Cobra.Welcome.def`) carries only the reference `{id, version, sha256, size}`.
2. `Cobra.Hello.defs` lists the definitions the client has cached (any number of games, any versions). If one of them has exactly that `sha256`, nothing more happens.
3. Otherwise the client sends **`Cobra.Defs.Get {id, version, sha256}`**. The normal answer is **`Cobra.Defs.Ref {id, version, sha256, size, url}`**: *where it is*, on the game's asset
   host (20.3.7), fetched over HTTPS as a pack is (8.4). A server with no web host answers **`Cobra.Defs.Data`** instead (the document chunked over CMCP, as `Cobra.Pack.Data`, 8.5).
   `Cobra.Defs.Fail {reason}` answers a request the server cannot serve.
4. The client **verifies the sha256** before it uses anything and rejects a document that does not match (8.9). When it has verified and applied the definition it sends
   **`Cobra.Defs.Have {id, version, sha256}`**: the acknowledgement that starts the stream (rule 5). A client that already held the hash (rule 2) needs no acknowledgement.
5. Until the definition is held, the client has **no contexts to show**: the game's text is unaffected. The server MUST NOT send `Cobra.Scope` or `Cobra.Context` to a
   connection before the client has the definition: it waits for `Cobra.Defs.Get` and the transfer (or for `Hello.defs` showing the hash), then starts the stream. A client that
   does not fetch and acknowledge within `defs_wait` (default 10 s) gets nothing and stays a text client; a late `Cobra.Defs.Have` still starts the stream.
6. A client that cannot use the definition (format too new, hash fails, schema invalid) behaves as a **text client**, shows one notice, and keeps the connection (20.3.4).

### 20.3.2 Changing the definition while connected

A game reloads, or a builder adds a context type. The server sends:

```json
Server → Cobra.Defs  {"def":{"id":"fspace","version":"2.1.0","sha256":"...","size":9120}, "diff":"minor"}      // an announcement, no document
```

The client asks for the new document with `Cobra.Defs.Get` (20.3.1), then the semver of the definition decides how it applies it:

| change | `diff` | client |
|---|---|---|
| a new context type, package, verb or layout; a changed default; a new optional field | `minor` / `patch` | **applied live.** Open contexts keep running, a changed default layout applies at the next push or on `Cobra.Layout` |
| a type removed or re-scoped; a package whose shape changed incompatibly; a scope removed | `major` | the client **drops the contexts and subscriptions of the affected types and scopes**, takes the new document, and the server sends a `Cobra.Context op:set` of the current stack |

An incompatible package shape gets a **new package name** (11.3) rather than a major bump where possible. After a reconnect the same check runs
from `Cobra.Hello.defs`, so a reboot needs no special handling.

### 20.3.3 Consent

Definitions only describe; they carry no code. Layouts, sounds and art they reference follow the normal pack consent (8.8): a new layout pack
asks the player once, a changed definition that only moves a priority does not.

### 20.3.4 Unknown or broken definitions

| situation | client |
|---|---|
| `format` higher than the client knows | text client + notice "this game needs a newer client" |
| hash mismatch / invalid JSON | reject, text client, one diagnostic line in `/cmcp status` |
| a context arrives whose `type` is not in the definition | **ignored** (never guessed), logged once |
| a layout is missing and cannot be fetched | the type's `fallback` (default `std.frame`: status strip + textport), then text |

### 20.3.5 Shared core and `extends`

Types every game wants (`world.place`, `world.menu`, a generic `std.frame` layout) live in a shared definition `cobra-core` that a game
**extends**. The client ships `cobra-core` built in at its release version (the built-in `std.*` of v1 becomes `cobra-core` layouts), so a
brand-new game with no layout pack of its own still gets a usable frame.

### 20.3.6 Layout packs and v2

The pack format itself is **not** replaced, but v2 does change what packs may contain, so the rules are explicit:

1. **`format` stays `1` while the change is additive** (11.3: only an incompatible pack schema bumps it). v2 adds optional things only: a layout may read `$ctx.data` (20.4.2), refer to
   scopes in bindings, and use context types of the definition. A v1 client that meets such a layout ignores what it does not know (11.1 rule 2).
2. **`needs.proto` becomes "the lowest protocol this pack works with"** and is read as *at least*: a pack with `needs.proto: 1` loads in a v1 **and** a v2 client; a pack with
   `needs.proto: 2` loads only in a v2 client. A v2 client MUST accept `needs.proto` 1 and 2; today a pack with `needs.proto: 1` would be read as incompatible with a client that speaks only 2.
3. **Packs shared by both versions stay v1-compatible.** The existing fspace packs keep `needs.proto: 1` and exactly their v1 content, so the testgame serves **the same files** to v1 and v2 clients.
4. **Anything that only v2 understands goes in a pack with `needs.proto: 2`**, for example the concourse layout (`fspace-concourse`). The testgame **announces such packs only to v2 connections**, so a v1
   client never sees them.
5. **The definition's `layouts` list** names the packs a v2 client needs; a pack it cannot load (`needs.proto` above 2, `format` above what it knows) is skipped with the `fallback` of 20.3.4.
6. **If a future change is incompatible** (a field changes meaning), the pack gets `format: 2`, as 11.3 already says; v1 clients refuse it (6.2) and v2 clients keep the old one working until the game moves.

### 20.3.7 Where things are served: ask, then be told

Definitions, layout packs, themes and sounds are **content-addressed files** (8.4): their URL ends in `/blob/<sha256>` and never changes. v2 makes the *location* part of the
conversation instead of a fixed assumption, so a game can serve them from another port or address (as the testgame already does for audio) and change that without a client release.

1. **A client asks, the server says where.** `Cobra.Defs.Get` (and `Cobra.Pack.Get`, which gains the same `Ref` answer in v2) is answered with a **`Ref`** carrying the `url`. The server
   may answer differently per request (another port, another host, a nearer mirror, a signed expiring URL per 8.5).
2. **Routes.** `Welcome.assets` may carry per-kind routes in addition to `{origin, base}`:
   `"assets":{"origin":"https://game.example:4443","base":"/cmcp/v1","routes":{"definition":"https://game.example:8443/cmcp/v1","sounds":"https://cdn.example/cmcp/v1"}}`.
   A `Ref` url MUST be `<route origin><route base>/blob/<sha256>` for a route announced **in this connection's Welcome**. A client MUST NOT follow a `url` on any other origin.
3. **Local games (client convenience, decided by the gtf work):** the 8.4 rule that an `http://` origin needs the developer flag is relaxed for one case: when the **game host the player connected to is itself loopback** (127.0.0.1, ::1, localhost) a client MAY accept an `http://` asset origin that is loopback and exactly the one announced in this connection's `Welcome`. A remote game can never trigger it. Without it a client talking to a game on the same machine cannot fetch the definition and shows no screens at all. Otherwise the rule below is unchanged.
3b. **Origin rule is unchanged (8.4):** `https://`, and the host is the host the player connected to, **or** an origin the player has allowed for this game. A **different port on
   the same host needs no extra permission**; a **different host** is asked once ("this game serves its sounds from cdn.example") and remembered per game.
4. **Verification is unchanged:** hash before use, schema after, failure keeps the previous good copy and the session continues. The location is never trusted for content, only for transport.
5. **Same blob store.** The testgame serves definitions from the directory that already holds packs (`web/static/cmcp/v1/blob/<sha256>`); the asset origin
   (`CMCP_ASSET_ORIGIN`) may be another port or the existing audio host. Nothing about hosting changes for the game operator except one more file.
6. **No static host.** A game without one serves the definition inline (`Cobra.Defs.Data`) and small packs inline (8.3), as v1 does.

## 20.4 Scopes and contexts

### 20.4.1 Scopes

A **scope** is a named owner of lifetimes. Contexts, packages and subscriptions belong to a scope. A scope has at most one **owner** at a time,
an `id` (and optionally an `epoch`, which the server increases whenever the owner changes).

```json
Server → Cobra.Scope  {"rev":7,"scope":"ship","owner":{"id":"ss-booty-king","epoch":3,"name":"SS Booty King","theme":"ops"}}   // boarded
Server → Cobra.Scope  {"rev":9,"scope":"ship","owner":null}                                                                     // left every ship
Server → Cobra.Scope  {"rev":2,"scope":"world","owner":{"id":"cobramush"}}
```

`Cobra.Scope` **replaces** the ship fields of `Cobra.Console` and the no-ship sentinel (3.1.1). Rules:

1. When a scope's owner changes (different `id` or `epoch`) or becomes `null`, the client **clears every context of that scope**, **every
   package whose definition says `scope: <that scope>`**, and the subscriptions of both, then applies the new owner. A late message that names
   an old owner (`id`, `epoch` lower or equal for the retired one) is ignored (the v1 rule `ignore_retired_ship`, generalised).
2. Another scope is **never** touched by a change in one: boarding a ship, leaving it or being destroyed does not close a `world.place`.
3. `owner: null` is how a game says "this scope has nobody": **the old sentinel is a `Cobra.Scope` with `owner: null` for the scope `ship`.**
4. There is **no required scope.** A game with no ships declares none. A client works with any set of scopes the definition declares.
5. A message that names a scope the definition does not declare is ignored (`ignore_unknown_scope`).
6. **Data envelope.** A package message of a package whose definition says `scope: S` carries **`owner`** (the owner id) and **`epoch`** in place of v1's `ship` and `epoch`. The client applies
   it only if they equal the scope's **current** owner and epoch; a message of a retired or older owner is ignored (`ignore_stale_owner`), and one for a scope with no owner is ignored
   (`ignore_no_owner`). A package nobody holds (no context lists it, no explicit subscription, not `always`) is ignored (`ignore_unheld`).
7. `Cobra.Scope` carries the shared `rev` (3.1) and obeys the same rule: a `rev` not greater than the last applied one is ignored (`ignore_old_rev`). Announcing the owner a scope already has
   changes nothing.

### 20.4.2 `Cobra.Context`

```json
{"rev":12,"op":"push","reason":"entered",
 "context":{"key":"room:transporter","ctx":3,"type":"ship.room","scope":"ship","id":"transporter","name":"Transporter Room",
            "layout":"fspace/transporter","priority":50,"subscribe":[{"pkg":"Space.Transporter","rate_ms":500}],"commands":["transporter.select"]}}
{"rev":4,"op":"push","reason":"entered",
 "context":{"key":"place:concourse","ctx":2,"type":"world.place","scope":"world","id":"concourse","name":"Spacedock Concourse",
            "commands":["board","home","about","guide"],"data":{"title":"Spacedock Concourse"}}}
```

- `type` (required): a key of the definition's `context_types`. `scope` is implied by the type and may be omitted; if given it must match.
- `layout` (optional): overrides the type's default layout. If absent the client uses the definition's default (resolved with `by:` rules).
- `layouts` (optional): the layouts the player may switch **this context** to. This is a **local view change** (the context, its data and its verbs do not change), the v2 form of v1's screen menu (6.14): the context's own screen, its alternates, then the screens the game lets the player look at. It overrides the type's `layouts`; absent both, the context has only its own layout. A client may present the set as tabs, a menu, or not at all; getting a *different console* is never a layout switch, it is the game pushing another context (verb `console.man`).
- `data` (optional): a small document handed to the layout as `$ctx.data` (a title, a list of buttons, flags). Static screens need no package for it.
- `priority`, `subscribe`, `commands`, `readonly`, `ambient`, `ttl_s`, `theme`, `name`, `title`: as in v1 (3.3.1); the type supplies defaults.
- `ship` is gone from the message. The context belongs to the **current owner of its scope**; `Cobra.Scope` carries ownership. A `Cobra.Context` for a scope that currently has no owner is ignored (`ignore_no_owner`). A scope that never changes hands (the `world` scope of one game) is
  declared in the definition with a fixed owner, so its contexts are always accepted.
- Ops `push`, `pop`, `set`, `clear` (an optional `scope` limits a `clear` to that scope's contexts; without it every context goes), the `rev` counter, the `ctx` serials, priorities, idempotence, `ttl_s` and the reference-counted subscriptions
  are exactly 3.3.2 and 3.3.3, with "ship" read as "scope owner". The stack of one connection holds contexts of **all** scopes.
- **There is no `Cobra.Console`.** Manning the helm is a push of `{type:"ship.console", key:"console", id:"helm", priority:100, ...}`; unmanning
  is its pop. A read-only view (AI crew, console held by someone else) sets `readonly: true`.

### 20.4.3 The active context

Unchanged from 3.3.2 rule 1: the highest `priority` across the whole stack, ties broken by the highest `ctx`. A world place has priority 20,
so aboard a ship the ship's contexts win and when the ship scope has no owner the place shows.

### 20.4.4 Closing

`Cobra.Context.Close` (3.3.4) names a context by `key` and `ctx`, regardless of scope or type. The game decides what it means for that type:
a console is unmanned, a place is hidden for this visit.

### 20.4.5 Commands

With no owner for a context's scope, verbs that scope's contexts need fail with `not_available` and the hint of the **scope's title** ("you are not
aboard a ship" is the `ship` scope's `not_available` hint in the definition). A world context's `commands` are what the client offers; the server
still decides every request from the player's situation (4.3).

## 20.5 Layouts

A **layout** is a screen: a tree of widgets with bindings and actions (chapter 6), shipped in a layout pack. It says **what to draw**. A context
says **where the player is**, which data it streams and which verbs it offers. They meet in two places:

1. The context names its layout (`layout`), or the type's default applies.
2. A running context can **change its layout without being re-pushed** (the message carries the shared `rev`; the context's type may list the `layouts` it allows):

```json
Server → Cobra.Layout  {"rev":9,"key":"console","ctx":4,"layout":"fspace/helm-compact"}
```

`Cobra.Layout` names a context already on the stack and the layout to show; the same fallback chain applies (20.3.4). The player's local screen
menu (6.14) still chooses among the layouts the context's type allows (`layouts: [...]` in the type), and a change from the server wins only
until the player picks. A layout that needs a package the context does not list adds it to its needs as in v1 (the layout's `needs` field, 8.7).

**A console is "a layout bound to a context type"**: `ship.console` with `by:console` resolves `helm` to the pack's `helm` screen. Nothing else about
a console is special.

The built-in `std.*` screens become the layouts of the built-in `cobra-core` definition (20.3.5).

## 20.6 The space game as one definition

`fspace` is the first definition. v1's behaviour maps one to one, which is what lets the testgame serve both:

| v1 | v2 |
|---|---|
| `Cobra.Console {ship:{id,epoch}, console:{id}}` | `Cobra.Scope {scope:ship, owner:{id,epoch}}` + `Cobra.Context push {type:ship.console, id}` |
| `Cobra.Console {console:null}` (unmanned) | `Cobra.Context pop key=console` |
| the sentinel `ship.id = none` | `Cobra.Scope {scope:ship, owner:null}` |
| `Cobra.Context room:*`, `away:*`, `dock:*`, `event:*` | the types `ship.room`, `ship.away`, `ship.dock`, `ship.event` |
| `room:shiproom` | `ship.shiproom` |
| "drop `Space.*`, `Ship.*`, `Crew.*`, `Comms.*`, `Mission.*`" | the packages carry `scope: ship` in the definition |
| `ClientModel.aboard` | `scope ship has an owner` |
| alert hue, pulse, shake, ambience (6.17, 6.18) | apply to contexts whose type says `ambient: true`; **an absent `ambient` means false**, so a definition states it explicitly (the fspace definition sets it on `ship.console`, `ship.room`, `ship.shiproom`, `ship.dock`, `ship.event` and leaves it false on `ship.away` and `world.place`); their data comes from the scope's `always` packages |
| `Cobra.Context.Close` | unchanged |

## 20.7 What it fixes: a screen where there is no ship

The concourse is `{type:"world.place", id:"concourse"}`. It needs no ship and no console and survives boarding and leaving. Its screen is a pack
layout of the core widgets only (`label`, `button`, `table`, `list`): a title, the welcome text, one button per ship (`board <ship>`), and buttons
for `home`, `about`, `guide`. A button click sends a verb the definition lists, and the client echoes the typed form (6.12 rule 4). New place
types, shops, menus, a character sheet and non-ship games are added by editing the definition and a layout pack, not the protocol.

## 20.8 Impact on the game server (the Evennia testgame, which must serve both)

**Facts (measured).** The v1 implementation is `world/cmcp/session.py` (1065 lines: handshake at :140-186, `Cobra.Server` with `PROTOS` at :153, the
ship/epoch state and the no-ship sentinel at :304, :436, :473 and :621, the context stack at :337-526, close policy at :962), `host.py` (the Evennia
adapter: `current_ship`, `current_console`, `room_role`), `assets.py` (pack announcing and hosting; `pack_for(ship)`, `screen_for(ship, ...)`),
`catalogue.py` and `packages.py` (verbs and documents) and 93 tests in `tests_cmcp.py`. The gate today matches only `n.split(" ")[0] == "Cobra"`.

**Implementation (built, local).** The testgame implements v2 as an **adapter** over the unchanged v1 state machine (`world/cmcp/session_v2.py`): a connection is a v1 `Session` until
`Core.Supports.Set` names `Cobra 2`, then it becomes a `SessionV2` for good. The v1 logic keeps deciding what the player is aboard, which console, which rooms; the adapter translates what it
sends (the sentinel becomes `Cobra.Scope {owner:null}`, `Cobra.Context` loses `ship` and gains `type` and `layout`, data envelopes carry `scope`/`owner`/`epoch`) and adds what only v2 has
(the definition, the world scope, world verbs, closing a world context). v1 connections never run v2 code, so their output cannot change: the 93 v1 tests pass unchanged and 36 v2 tests
and a live script (`space/tools/cmcp2_live_test.py`) cover v2. The schemas are in `schemas/v2/` (generated by `tools/build_schemas_v2.py`; every message the testgame sends is validated against them in its tests), and `Cobra.Layout` is sent
(`SessionV2.set_layout`, reachable by the verb `world.view` and the typed command `view compact|normal`). Still missing: the shared Go core, gtf and SquatClient (in progress), and the
squatter-wire carry.

**Original design: one neutral state, two encoders** (kept for CobraMUSH, which has no v1 to preserve):

1. The game keeps a **neutral model** per connection: the scopes with their owners (`ship` from `host.current_ship()`, `world` fixed), the desired
   contexts (what `_desired_contexts` computes today, each tagged with its type and scope), and the data packages it streams.
2. The **v1 encoder** is the **existing code, moved, not rewritten**: it turns the neutral model into `Cobra.Console`/`Cobra.Context` exactly as
   today. The 93 existing tests are the gate: they must pass unchanged. World-scoped contexts are **not encoded** for v1 (a v1 client sees the text game).
3. The **v2 encoder** turns the same model into `Cobra.Scope`, `Cobra.Context`, `Cobra.Layout` and `Cobra.Defs`. It is new code with new tests.
4. The version is chosen **once per connection** from `Core.Supports.Set` (`Cobra 1` or `Cobra 2`, parsed as a number: today's prefix test is replaced),
   and never changes. A connection that announces both gets 2. A connection that announces neither is not offered CMCP.
5. The testgame hosts **one definition** `fspace` (generated from the same catalogue and package data the v1 path already uses, so the two cannot disagree)
   and the layout packs it already hosts, adding the `concourse` layout. The definition is static-hosted next to the packs (`web/static/cmcp/v1`).

| Area | Change | Risk |
|---|---|---|
| `Core.Supports` parsing | read the number; keep v1 default for `Cobra` with no number | low |
| `session.py` | split into model / `encode_v1` / `encode_v2`; the existing logic moves to `encode_v1` unchanged | **medium**: the code is dense; mitigated by the 93 tests and by a **differential test** that replays every scenario of the suite through the new split and asserts the v1 output is byte-identical to a recording of today's |
| `host.py` | add `world_place()` (the concourse, later shops) and a `scopes()` view | low |
| `assets.py` | host the definition document like a pack; `kind: definition`; `pack_for(ship)` stays for v1 | low |
| catalogue / packages | emit the definition's `packages` and `verbs` from them | low |
| concourse | a `world.place` context for the room with role `concourse`, `data` with the ship list and text; layout `fspace/concourse` | low |
| ship hop / no ship | v2: `Cobra.Scope {ship, owner:null}`; the world place stays. v1: the sentinel as today | low |
| tests | all 93 unchanged; ~40 new for v2 (negotiation matrix, scopes, `world.place`, `Cobra.Defs` minor and major, a v1 and a v2 client on the same game at once) | n/a |

**Both versions at the same time** is a test of its own: two simulated clients, one `Cobra 1` and one `Cobra 2`, in the same room, must each get
a correct and independent stream while a ship is boarded, left, and a console is manned.

**CobraMUSH** (C) implements only v2: it needs the definition document, `Cobra.Scope`, `Cobra.Context`, `Cobra.Layout` and the pack/defs transfer. It
never implements `Cobra.Console`.

## 20.9 Impact on the shared Go core and gtf (v2-only after the change)

**Facts (measured, paths under `cmcp/go` unless noted).**

- **Ship-ness is structural, not cosmetic.** `msg/validate.go:95-96,125,222` and `msg/msg.go:359,429,514,524,599-607` make ship id and epoch required on `Console`, `Context` and
  every data envelope. `msg.go:536` hard-codes `DataNamespaces = Space.|Ship.|Crew.|Comms.|Mission.`, which `session/client.go:322,350` use to route data.
  `session/model.go` holds the retired-ship map, `resetShip` (:209-224), `NoShipID` and `Aboard()` (:226-231), the sentinel branch of `OnConsole` (:266-292) and the
  ship reset in `OnContext` (:332-348); `data/store.go:45-59,121-124` keys the whole store by one ship and epoch. `Aboard()` also gates the alert pill, hue, pulse,
  ambience and shake (`session/pulse.go:41`, `fx.go:66,96,130,175`, `ambient/ambient.go`), commands (`client.go:953-955`, `authorize.go:51-74`) and the server mirror (`server.go:32-426`).
- **The negotiation already exists and is a good base.** `client.go:85-90,400` and `server.go:96-97,248-255` negotiate `proto` lists with `Bye{no_common_version}`; the gate is
  `Core.Supports.Set ["Cobra 1"]` (`client.go:232-238`) and the server matches only the prefix `Cobra` (`server.go:158`). gtf builds the config in `client/cmcp.go:39-72`
  (no `Protos` set, so the default `[1]`).
- **Context to layout is one hard-coded spot:** `Model.BuiltinScreenFor` (`model.go:571`) and `ResolveScreen` (:479), plus `DefaultScreenMapping`/`AvailableScreens`
  (`screenmenu.go:20-34`) and the pack `needs` derivation (`pack/needs.go:45-71`). `ContextEntry.Kind` is a closed enum validated in `validate.go`.
- **Pack machinery is reusable:** `fetch/cache.go` (content-addressed, per host and sha256, 256 MiB LRU, re-verified), `fetch/https.go`, `fetch/inline.go`, `fetch/consent.go`;
  gtf's store is `client/cmcppacks.go` (`~/.gtf/cmcp/packs`, `consent.json` with consent and the TOFU keyring).
- **Tests that encode v1:** `internal/conform` runs every `conformance/*.json` (a vector file with no runner fails the run); `handshake.json`, `contexts.json`, `close.json`,
  `scenarios.json`, `seq.json`, `screens.json`, `alert*.json`, `hit-shake.json`, `results.json`, `roster.json`, `commands.json`, `orders.json`, `focus.json`, `signatures.json`
  (exact stale-check: regenerate with `go run ./cmd/cmcp-conform -gen-signatures`); Go tests `session/noship_test.go`, `close_test.go`, `session_test.go`, `notices_test.go`,
  `e2e_test.go` and gtf's `client/cmcp_test.go`, `cmcp_e2e_test.go`, `cmcp_screen_test.go`, `cmcppacks_test.go`, `cmcpui/crew_test.go`.
- **gtf has no CMCP code in its squatter wire.** The only squatter CMCP is `session.Attach`/`PeerCaps` (`session/attach.go:20-28`) which bakes `Rev`, `Ship` and `Stack` into the
  `cmcp.attach` replay (2.7.1).

**What changes (core).**

| Piece | v2 |
|---|---|
| `msg` | add `Scope`, `Defs`, `Layout`; `Context` loses `ship`, gains `type`, `layout`, `data`; remove `Console`; open the `Kind` enum into a `Type` string checked against the definition; `DataNamespaces` becomes "packages the definition declares" |
| `session.Model` | replace the single ship/epoch/`retired` with a **scope table** (`scope -> owner{id,epoch}`, `retired[scope]`); `resetShip` becomes `resetScope(scope)` which clears that scope's contexts, packages and subscriptions only; `Aboard()` becomes `HasOwner("ship")` and is used only where a type says `ambient` |
| `data.Store` | key by (scope, owner id, epoch) instead of one ship; stale data from a retired owner is rejected as today, per scope |
| `defs` (new package) | parse, verify (sha256), cache and apply the definition; `minor` applies live, `major` resets affected scopes and re-syncs; a definition lookup replaces `BuiltinScreenFor`/`DefaultScreenMapping` (the old table becomes the built-in `cobra-core` definition) |
| `fetch` | new cache and transfer `kind: definition`; **no consent prompt** for a definition (data, not code); a definition is **requested by the client (`Cobra.Defs.Get`, 20.3.1) and held before the first context is sent**, never lazily |
| `Config.Protos` | default `[2]`; `Core.Supports.Set ["Cobra 2"]` only; `no_common_version` and a v1-only server produce a **visible** notice (today `NoteBye` is only visible under `cmcp_debug`, `cmcp.go:151`) |
| `server.go` (the reference server and `cmcp-host`) | speak v2; keep a v1 mode **behind a flag** only for the conformance suite, so the v1 vectors stay as the regression record |
| conformance | v1 vectors are **kept** and run against a frozen v1 runner (the released builds still speak v1); new `v2-*.json` vectors for negotiation, scopes, contexts, layouts, definitions (20.11) |

**gtf specifics.** The terminal client draws from `client/cmcpscreen.go` (`cmcpScreenFor` :150-290, `cmcpDropStale(u.Ship.ID)` :286, `consoleScreens` :162-169, fallback
views :780-862 reading `Space.*`), `cmcppacks.go:94,354` (packs tied to the ship) and `cmcpui/frame.go:128`, `cellframe.go:260` (`env.Ship`). A `world.place` context with
no ship draws a **frame** (title, the layout's widgets, the textport), not the ambient-alert-only branch used today for a room context without a screen.
`%cmcp` and `cmcp_debug` keep their meaning and names, so saved settings in `~/.gtf/config.json` are unaffected. The pack cache `~/.gtf/cmcp/packs` and `consent.json`
stay as they are; definitions use their own `kind` so they never collide with pack ids. gtf's restart handoff (`restart_state.go`) persists interpreter variables only; the
CMCP session is **not** resumed across a restart, so a binary upgrade never inherits a v1 state.

**The riskiest part.** The ship/epoch idea is also the mechanism for **rejecting stale data and for atomic reset** (reset + show none + retire happen in one step in `OnConsole`).
Scope-owned lifetimes must keep exactly that guarantee. The design therefore makes `Cobra.Scope` the *only* message that changes ownership, defines the clear as one atomic
action per scope (20.4.1 rule 1), and ports the `noship_test.go` and `contexts.json` scenarios to v2 vectors **before** the model is rewritten.

## 20.10 Impact on SquatClient (v2-only after the change)

**Facts (measured).** The TypeScript controller is a thin renderer; the protocol, the context stack, the ship model and the alert logic live in the shared Go core, which gtf,
SquatClient, the daemon and `cmcp-host` all link. Most v2 work therefore lands in the core once and reaches every consumer.

| Where | v1 shape | v2 |
|---|---|---|
| `squatClientDaemon/pkg/engine/cmcp.go:75-77,591-599,867-880` | DTO has `Ship`, `Console`, `ConsoleRev`; the `none` check; `aboardChanged` stops every sound when the ship goes | DTO carries `scopes`, the active context and its layout; sound stops when the **scope that owns the sound's context** loses its owner |
| `cmcp_screen.go:196-198,204-255,297-320` | `ui.Console.ID` becomes `std.<id>`; theme is sticky per ship id and epoch; "no console and no room means no screen"; `std.shiproom` fallback | screen = the **active context's layout** from the definition; theme sticky per **scope owner**; a world place is a normal screen |
| `cmcp_pulse.go:141-150` | alert/ambience/shake gated on `Aboard()` + stack + Console, with a `userClosed` exception | gated on "the active context's type is `ambient` and its scope has an owner". The `userClosed` exception is re-derived from `Cobra.Context.Close` (20.4.4) |
| `controller.ts:523,532,627`, `AlertAmbientOverlay.tsx`, `app.css:1721` | read alert/pulse from `Space.Ship.Status` | read from the `always` package of the **ambient context's scope** (the definition names it), not a hard-coded status document |
| `controller.ts:540-543,577`, `skinframe.ts:78-90` | special-cases `screenName === 'shiproom'|'room'` and `ship.id === 'none'` / `'No ship'` | keyed on the context `type` and `ambient`; no `none` sentinel exists |
| `controller.ts:186-221,445,188,196-205,672` | close flow talks about `Cobra.Console null`; `manned_by`; `spec.consoles`; strips `std.` | close flow generic (20.4.4); `manned_by` read from the context; consoles come from the definition's types; no prefix stripping |
| `internal/app/cmcp.go:20-31`, `Hello.Context` | builds `Hello` with `Packs.Formats:[1]`; `Hello.Context=false` means "no stack, Console only" | `Hello.proto=2`, announces `defs`; the whole no-context fallback is **deleted** |
| WebGL/gpu skins (`skins/*`, `skinlayout.ts`) | key on short screen names | key on the **layout id**; skins for the old names become layouts of the built-in `cobra-core` / `fspace` definitions, so existing art keeps working |
| settings (`internal/config/types.go:130-147`, `store.go:17`) | `Cmcp`, `ConsoleTheme`, `ConsoleThemeMode`, `CmcpAlert*`, `CmcpHitShake`, `CmcpRoomScreens`, ... | **keys and their meanings are unchanged** (they are about the player's choices, not the wire). The store refuses to overwrite a file with a higher version; v2 adds keys with defaults only and does not bump the file version. Comment text moves from "ship" to "scope" |
| tests | `squatClientDaemon/pkg/engine/cmcp_test.go` (ship themes, `noContext`, aboard), `cmcp_live_test.go` (`TestCmcpLiveShiproom/Leave/Room/Evennia` with real `Cobra.Context` JSON), ~15 `frontend/tests/cmcp.*.test.ts*` (`cmcp.room`, `cmcp.alert`, `alert.ambient.overlay`, `cmcp.settings`, `cmcp.notice`), `diaglog_test.go` | ported to v2; v1 originals kept as the frozen record. The **diagnostics log format** (`ctx` lines, `diaglog.go:225-232`) is extended, not changed, so existing parsers keep working |

**Visible, not silent.** Today a version mismatch gives no explanation: the engine emits a `bye` note (`cmcp.go:564`) and the frontend never consumes it (`types.ts:95`). v2 shows a
**notice** (6.16) for every negotiation outcome of the matrix in 20.2.2 and a line in `/cmcp status`. This is also what keeps the people on old builds from blaming the new game.

**Two naming traps to avoid in the code and the UI.** "Layout" also means the Lua **window layouts** (`app_layouts.go`, `internal/layouts`) and "Console" is also the client's own
**home tab** (`TabBar.tsx`, `ConsoleView.tsx`). v2 code uses `Cobra*` or `cmcp` prefixes for the protocol meanings; user-facing strings say "screen" for a CMCP layout.

**Cache and old binaries.** The pack cache and `consent.json` are shared between builds. v2 stores definitions as `Meta.kind = "definition"` (a new kind). An old build reads an
unknown kind as a plain entry and ignores it, which has to be **confirmed by a test** before shipping (`loadCached` and the theme code were not exercised with unknown kinds). A
definition has a semver `version` so that `Recent()` (which requires valid semver) lists it in `Hello.packs.cache`; consent is skipped for the `definition` kind.

## 20.11 The squatter and SWP: nothing crosses today, so design it once

**Fact (measured).** `cmcp.caps`, `cmcp.attach`, `cmcp.frame` and `cmcp.error` exist only in spec 2.7.1 and in two helpers (`Client.Attach`, `CombineCaps`, `sdks/go/session/attach.go`).
Nothing calls them: gtf's squatter, `squatClientDaemon/pkg/wire` and the daemon have no `cmcp.*` messages, and the engine returns no CMCP for a remote session
(`pkg/engine/cmcp.go:244-247`). A SquatClient attached to a gtf squatter relays raw `gmcp` entries and a `gmcpLatest` snapshot, and runs **no** CMCP.

**Consequence.** There is no v1 on that path to break. v2 over SWP is new work done once, with versioning in from the start:

1. The SWP extension is negotiated with the existing `hello.offer` / `welcome.negotiated` mechanism: `cmcp` with an integer version, **v2 only**. A peer that offers `cmcp` and a squatter that does not
   have it simply runs no CMCP, as today.
2. `cmcp.attach` carries `proto`, `def` (id, version, sha256), the `scopes` with their owners, the context `stack` (as a v2 `Cobra.Context op:set`), the layout choices, and the data snapshot. It no
   longer carries `ship`.
3. The squatter holds the **definition** and the connection's v2 state exactly as a client would, and relays definition changes (`Cobra.Defs`) to attached peers.
4. The two copies of `wire` (gtf's and the daemon's) change together, in one commit each, with the same vectors.
5. An older squatter that is v1-only and a newer SquatClient: no `cmcp` negotiated, text relay as today.

## 20.12 Acceptance: old keeps working, new works, the gap is closed

The change is accepted when all of these hold (each is a conformance vector or an automated test):

**Old behaviour is untouched**
1. The 93 testgame CMCP tests and the v1 conformance vectors pass unchanged against the v1 encoder.
2. A **released v1 build** (current gtf and SquatClient) connected to the testgame behaves as before: consoles, rooms, away, docking, alerts, close.
3. A v1 build connected to a **v2-only** game gets the normal text game and the one upgrade line (20.2.3), never an error screen, never a dropped connection.
4. A v2 build connected to a **v1-only** game stays a text client, shows one visible notice, and the game is fully playable.
5. A v1 and a v2 client in the same room of the testgame each get a correct, independent stream (boarding, manning, leaving, alerts).
6. Saved settings, pack caches and `consent.json` of a v1 install work after the v2 binary replaces it, and after it is replaced back.

**New behaviour works**
7. The concourse is a `world.place` context. It shows its screen with **no ship**, keeps it while boarding and leaving, and its buttons (`board <ship>`, `home`, `about`, `guide`)
   send real verbs that the client echoes. The screen uses only widgets gtf draws.
8. A game with **no ship scope at all** (a test definition with only `world`) works end to end.
9. A **new context type** added to the definition live (`Cobra.Defs` minor) is usable without a client release; a **major** change resets only the affected scopes and re-syncs.
10. A hash mismatch, a too-new `format`, an unknown type and a missing layout each end in the documented fallback (20.3.4) and a visible line, never a crash.

## 20.13 Order of work and open items

1. **This chapter, reviewed** (decisions below).
2. **Vectors and schemas first**: `conformance/v2/*.json` (negotiation, definitions, scopes, contexts and layouts, presentation: 43 scenarios) and `schemas/v2/` are written; they pass against the Python reference model `tools/cmcp_ref2.py` and validate (`python3 tools/gen_conformance_v2.py && python3 tools/build_schemas_v2.py && python3 tools/validate_v2.py`: 230 checks). Still to do: a Go runner for them in `internal/conform`, vectors for the v1 coexistence cases of the testgame (two connections, one `Cobra 1` and one `Cobra 2`), the SWP carry, and a port of `noship_test.go`.
3. **Core**: `msg`, `session.Model` (scope table), `data.Store`, new `defs` package, `fetch` kind `definition`, visible notices.
4. **Testgame** (dual): neutral model, `encode_v1` (moved), `encode_v2`, the `fspace` definition, the concourse place. Deploy only after the differential test shows v1 output is byte-identical.
5. **gtf and SquatClient**: switch to the v2 core, delete the no-context fallback, frontend changes of 20.10.
6. **SWP carry** of CMCP v2 (20.11).
7. **CobraMUSH** implements v2 from this chapter.

**Decisions (closed)**
- **Gate string: `Cobra 2`.** A v2 client announces `["Cobra 2"]` only; the `cmcp_wait` timeout covers silence (20.2.2).
- **Definition hosting: on request** (20.3.1), and the answer is **a location** (20.3.7): the server announces `{id, version, sha256, size}`; the client sends `Cobra.Defs.Get`; the server answers `Cobra.Defs.Ref` with the `url` on its asset host (another port or address is fine), or `Cobra.Defs.Data` when it has no web host. Nothing is inlined in `Welcome`.
- **Layout packs: a controlled change, see 20.3.6.**
- **v1 on the testgame: one week** after v2 goes live (20.2.5), then v2 only.

## 20.14 Presentation: panels, docks, floating windows and the common command language

**Status (final for review).** Surfaces are matched to what the clients really have (measured). SquatClient's layout system (`frontend/src/layout`, `docs/LAYOUTS.md`) has `Dock` with
`side` left, right, top, bottom or `float`, `resizable`, `min`/`max` and a remembered size per dock; collapsible `Panel`s (`LuaPanels`, `squat.ui.panel{dock}`); and **in-app floating
windows** (`LuaWindows`, `squat.ui.window{...}`) dragged by the title bar and closed with ×, described by a spec `{id, title, kind, x, y, w, h, dock, body}` whose `body` is already a
small declarative node tree (tabs, buttons, tables, gauges). These are panes **inside the app window**, not separate operating-system windows. gtf has character-cell panels
(`/layout`, `/panel`). No client opens separate OS windows today.

**Principle.** The game describes **intent**; each client maps it to what it can do. This is the pattern the protocol already uses for widgets (`fallback`, 7.11) and for
renderer classes (`layout.cell` / `layout.gpu` with `hidden` and `order`, 6.13), applied to where a screen appears.

### 20.14.1 Declaring it

A context type (20.3) may carry:

```json
"world.inventory": {"scope":"world","layout":"game/inventory",
                    "presentation":["dock","panel","screen"], "dock":"right", "resizable":true,
                    "size":{"w":320,"h":480,"min_w":240,"min_h":200}, "title":"Inventory"}
```

| Field | Meaning |
|---|---|
| `presentation` | an **ordered preference list** of surfaces; the client uses the **first one it supports** |
| `dock` | `left`, `right`, `top`, `bottom` (a hint for `dock`) |
| `resizable`, `size` | hints in layout units (6.4); a cell client converts or ignores them |
| `title` | the window or panel title (falls back to `name`) |

**Surfaces:** `screen` (the main CMCP screen: every client), `panel` (a collapsible pane beside the textport inside the main window), `dock` (a pane attached to a window edge,
resizable), `float` (a movable, closable pane over the main window, SquatClient's floating window). **`window`** (a separate operating-system window) is **reserved**: no client
implements it yet, so a client does not announce it and a game that lists it falls through to the next entry.

**Rule: every list ends in `screen`.** A type whose list omits it is invalid: the client treats the list as if `screen` were appended. This is the floor that every client meets,
so any context is reachable everywhere.

### 20.14.1a The minimal common contract (normative)

Two clients may present the same context quite differently (SquatClient as a docked pane, gtf as an entry of its screen menu) and both conform. What every client **must** do is only this:

1. **Choose the surface** as in 20.14.1: the first entry of the context's list that the client supports; `screen` is always the last resort. A remembered player choice may override it.
2. **The main screen is chosen only among contexts presented as `screen`.** The active-context rule of 20.4.3 (highest priority, ties by `ctx`) applies to those and **only** to those. A context presented on any other surface does **not** take the main screen, whatever its priority; it is shown **in addition** for as long as it is on the stack, and popping it removes it. A client that falls back to `screen` for a context lets it compete by priority like any other, which is why contexts meant for a pane carry a low priority.
3. **`textport` is the main text pane.** The `textport` node of a layout denotes the player's main game-text pane, which exists once. A client that presents a layout off-screen does not draw a second copy of it: it omits the node. Whether the pane has any text area of its own is the client's choice. A layout meant only for off-screen surfaces may contain no `textport`; one meant for the `screen` surface needs one (6.11).
4. **Reachability.** Every context stays reachable on every client (20.14.1 rule: the list ends in `screen`).

Everything else about presenting a context is the client's to decide (20.14.8). The conformance vectors (`conformance/v2/contexts.json`, `presentation.json`) check these four rules and nothing about geometry, widgets or chrome.

### 20.14.2 Announcing capability

`Cobra.Hello.render.surfaces` lists what the client can present. SquatClient announces `["screen","panel","dock","float"]`; gtf announces `["screen","panel"]`. Absent means `["screen"]`.

### 20.14.3 Same content, same verbs

- **One layout for every surface.** The widget tree, bindings and actions of a layout do not depend on the surface; per-renderer tuning stays in the layout (`layout.gpu`, `layout.cell`).
- **One command language.** A click, a key or a `/command` sends the same verb (chapter 4) on every client, and the typed form is echoed (6.12 rule 4). Nothing in the protocol
  names a window position or a pixel; no message opens or closes a window.
- A game never writes two versions of a screen for two clients.

### 20.14.4 Fallbacks (normative)

| asked | gtf (`screen`, `panel`) | SquatClient |
|---|---|---|
| `panel` | cell panel area of gtf's layout engine | collapsible pane (`Panel`/`LuaPanels`) beside the textport |
| `dock` | `panel` if listed after it, otherwise `screen` | `Dock` on the named side, resizable, size remembered per dock |
| `float` | `panel` if listed after it, otherwise `screen` | in-app floating window: drag by the title bar, close with × |
| `window` (reserved) | skipped | skipped |
| sizes in pixels | ignored; the layout's `cell` hints apply | used |

A surface the client cannot present is **skipped, never an error**; the next entry applies. The gtf `screen` fallback is reachable from the screen menu (6.14) and by Tab/F2. The player can
always bring any context to `screen` through the screen menu.

### 20.14.5 The player decides

The game says where a context *prefers* to appear; the player has the last word. The client lets the player pop a panel out into a window, dock it, move or resize it, or close it
(close sends `Cobra.Context.Close`, 3.3.4; the game decides what that means), and **remembers the arrangement per game and per type** in the client's own files (SquatClient already
remembers dock sizes and saves layouts per world). Remembered choices apply the next time the same type appears. The game cannot force a window.

### 20.14.6 What this is not

A pack is still **data**. It cannot carry client code, and nothing in the protocol lets a game create arbitrary windows. The local layouts of SquatClient (user-authored TSX/`.layout`,
trusted local code) and gtf's `/panel` stay the place for the player's own free-form arrangements; the **same widget vocabulary** is what SquatClient's window `body` trees already use, so
rendering a CMCP layout in a dock or floating window reuses existing components; CMCP only says which of the game's screens want a surface of their own.

### 20.14.8 What this chapter deliberately does not define

The protocol describes **what the game wants** and the **minimum every client must honour**, never how a client builds its interface. Not defined, and free to differ between clients (or between releases of one client):

- geometry: `dock`, `size`, `resizable`, `title` are **hints**, and a client may ignore any of them (a character-cell client has no pixels);
- how a pane is opened, closed, moved, resized, collapsed, animated or themed, and what its chrome looks like;
- whether a `panel`, `dock` or `float` is an in-app pane, a separate window, a tab or a screen-menu entry; which of these surface names a client announces at all;
- how the player moves a context between surfaces and how it gets back; keyboard and mouse handling; drag and drop;
- how remembered arrangements are stored, per game or per type or not at all;
- whether an off-screen pane scrolls, has its own log, or shows only the layout.

Two clients doing the same thing in different fashions is the intended outcome. A new surface a client invents is not in the protocol until it is added to 20.14.1 as an announced name with a defined fallback.

### 20.14.7 Vectors

`v2-presentation-*` and the `surfaces` scenarios of `contexts.json`: the first supported surface wins; a context presented off-screen never takes the main screen and is listed as a pane (a screen-only client lets it compete by priority); an unknown surface is skipped; a list with no `screen` gets it appended; a `screen`-only client gets every context; the
player's remembered arrangement overrides the game's preference; closing a panel sends `Cobra.Context.Close` and the game's answer decides.

## 20.15 Further chapters

File sharing is **not part of CMCP**: it is an optional extension with its own GMCP package, `CobraFiles`, negotiated separately (`CobraFiles 1` in `Core.Supports.Set`), that many games and clients will never implement. It is drafted in `21-file-sharing.md`; chapter 20 neither mentions nor depends on it.

### 20.14.9 Levels: how far the game lets a client go (decided by the user)

The **server says how far a client may take a screen**; the client never draws richer than that. The levels are numbered 1 to 3:

| level | name | what a client may draw |
|---|---|---|
| 1 | text | the game's text only (and the context's plain description): no widgets |
| 2 | widgets | ordinary widgets (labels, lists, tables, buttons, bars) drawn plainly |
| 3 | full | the complete console look (themed frame, viewscreen, radar, the whole layout) |

- A context (and its type in the definition) may carry **`level`** (1, 2 or 3): the **most** a client may draw for it. Absent means 3 (no cap).
- The client (and the player) may cap lower, for example with a "Full console / Widgets / Text only" control. The **effective level is the lower of the two**: `min(context level, client cap)`. Neither side can force more than the other allows.
- Below its effective level a client draws the nearest lower thing it has: level 3 content at effective level 2 is drawn as plain widgets, at level 1 as text, and the game's text is always there.
- The level is a cap, not a layout choice: which layout a context shows is still `layout` (20.5), and where it is shown is still `presentation` (20.14.1).
- Which levels the testgame uses: consoles and ship rooms 3 (they keep the v1 look), the concourse screen 1 (text only: the user's choice), its guide pane 2.
