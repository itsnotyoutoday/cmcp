# 3. The three planes

CMCP traffic belongs to exactly one of three planes. Keeping them apart is the central design rule: a layout never carries live
numbers, a data message never carries art, and the console message is the only thing that connects them.

| Plane | What | Changes how often | Where it lives | Messages |
|---|---|---|---|---|
| **a. layout and art** | screens, widget trees, tokens, sprites, sound maps | per release of the game's UI | packs: cached by hash, fetched once (chapter 8) | `Cobra.Pack.*`, HTTPS blobs |
| **b. console control** | which ship/console/screen is active, what to subscribe to, which commands are allowed | when the player mans/unmans, boards, or the ship goes on AI | pushed by the server | `Cobra.Console` |
| **c. live data** | the numbers: damage, power, contacts, ... | continuously, while a screen needs it | subscribed streams, snapshot then deltas | `Space.*`, `Cobra.Event`, `Sound.*`, `Cobra.Subscribe` and friends |

The rules that keep them apart:

1. A pack MUST NOT contain live values. It contains *bindings*: names of data paths (`@Space.Damage.Stat:hull.cur`) and action templates. (A sprite's decorative default colours are not data.)
2. Data messages MUST NOT contain layout, art or file names. (`Sound.Play` names an event or a sound id, never a URL.)
3. `Cobra.Console` names a screen (`std.operations`, `fspace-std/operations`) and an implicit subscription set; it contains no layout and no numbers.
4. A client renders a screen from (screen definition from a pack or built in) + (theme chosen locally) + (current data). Any of the three changing re-renders; none of the three needs the other two to be re-sent.

## 3.1 Plane b: `Cobra.Console`

Schema `cobra.console.json`; examples `Cobra.Console--*.json`.

```json
{"rev": 3,
 "ship": {"id":"ss-booty-king","name":"SS Booty King","class":"Marauder","empire":"federation","epoch":1,"ai":false,
          "theme":"tng","pack":{"id":"fspace-std","version":"1.0.0","sha256":"fa25...3d98"}},
 "console": {"id":"operations","name":"Operations Console","manned_by":"Nveid"},
 "reason": "manned",
 "screen": "fspace-std/operations",
 "subscribe": [{"pkg":"Space.Power","rate_ms":1000}, {"pkg":"Space.Damage.Stat","rate_ms":1000}, ...],
 "commands": ["dmg.assign","power.set", ...]}
```

| Field | Meaning |
|---|---|
| `rev` | integer, +1 for each `Cobra.Console` **or `Cobra.Context`** (3.3) the server sends on this connection (one shared counter). The client applies them in rev order and ignores a lower or equal rev (vector `old-console-rev-ignored`). |
| `ship` | the ship the player is aboard (chapter 16): id, epoch, ai flag, suggested theme and layout pack. |
| `console` | the console the player mans, or `null` if none. `manned_by` is the player's name (or another player's, or `AI`). |
| `readonly` | `true`: show the screen but offer no commands (ship on AI, console manned by someone else). |
| `ambient` | optional, default `true`; `false`: do not show the ship-wide alert ambience (6.17.1) on this context's screen. |
| `reason` | why it was sent: `manned`, `unmanned`, `boarded`, `ai_on`, `ai_off`, `taken`, `resume`, `pack_changed`. Informational. |
| `screen` | which screen to show: `std.<name>` (built in) or `<packid>/<screenid>` (pack). Absent with `console:null` means "no console screen". |
| `title`, `theme` | optional title; `theme` is a suggestion for this console only. |
| `subscribe` | the **implicit subscription**: packages the server will push while this console is active, with optional `rate_ms` and `args`. The client does not send `Cobra.Subscribe` for them. |
| `commands` | verbs accepted while this console is active (a subset of `Welcome.commands`). |

Client behaviour (normative; vectors in `conformance/scenarios.json`, run by `ClientModel` in the reference tool):

1. If `ship.id` or `ship.epoch` differs from the current ones: discard **all** CMCP state (every package document, sequence counters, subscriptions), then continue as a fresh start (chapter 16).
2. Replace the implicit subscription set. For every package that was in the old set and is not in the new one: discard its state (the server has stopped it).
3. Show the screen: if `console` is null and `readonly` is not set, show no console screen (the normal text UI). Otherwise show `screen`; if it is a pack screen whose pack is not available yet, show the built-in screen of the same console meanwhile (16.6) and fetch the pack.
4. `readonly` (or `ship.ai`) → the UI MUST NOT offer commands; the screen stays, data keeps updating.
5. A command not in `commands` MUST NOT be sent (the server would answer `not_available`).

Server behaviour: `Cobra.Console` MUST be sent (a) after `Welcome` **always**: with the ship the player is aboard (reason `resume` when already manning), or with the **no-ship sentinel** when the player is not aboard any ship (3.1.1), (b) on every `man`, `unman`, board, AI change, or when another player takes the console, (c) before any data of the new set. The server MUST NOT push packages outside the union of the implicit set, the client's explicit subscriptions, and `Space.Ship.Status`.

### 3.1.1 The "no ship" state (normative)

A player can stop being aboard any ship without any message from the client: a forced move (`@tel`), a transporter to a place that is not a ship, an evacuation or escape pod, the ship's destruction, an `unboard`. Nothing else tells the client to drop its ship, and a client that inferred "aboard" from a **retained** ship or `Space.Ship.Status` stayed stuck in a ship-room frame. The server therefore tells it explicitly with the **"no ship" state**:

```json
{"rev":23,"ship":{"id":"none","name":"No ship","epoch":2,"ai":false},"console":null,"reason":"unmanned","subscribe":[],"commands":[]}   // Cobra.Console
```

- **The sentinel.** `ship.id` is **`none`** (it is never the id of a real ship). `ship.epoch` is the **retired ship's epoch + 1** (1 on a fresh connection); the next ship the player boards has the epoch **after** that (the epoch increases by one at every change of ship, chapter 16). `console` is `null`, `subscribe` and `commands` are empty, there is no `screen`, `readonly` is not true, `ai` is false, `reason` is `unmanned`. (`schemas/cobra.console.json` enforces the shape.)
- **When the server MUST send it.** On **every way of leaving a ship** (forced move, transporter, evacuation, destruction, `unboard`, being moved to a room that belongs to no ship), **and after `Welcome` whenever the player is not aboard** (a login while not aboard gets it with epoch 1): the server never leaves a connection without either a real ship or `none`.
- **Order.** To a client that announced `Hello.context` the server first **pops every context** on the stack with reason **`left`** (the special rooms first, the generic `room:shiproom` last, each naming the **old ship's id and epoch**), then sends the sentinel. A **context-less** client gets the sentinel `Cobra.Console` alone (the server computes its stack, 3.3).
- **What the client MUST do** on the sentinel, **whether or not the pops came first**: drop the ship model, **every `Space.*`, `Ship.*`, `Crew.*`, `Comms.*` and `Mission.*` document**, all subscriptions (explicit ones too) and **all contexts**; show **no CMCP screen** (the normal text UI; the notice line and screen off keep working); stop offering commands. It remembers the retired ship id and epoch and **ignores any late message that names that ship at that epoch or lower** (`ignore_retired_ship`); data documents of the old ship are dropped as stale (`drop_stale`). A repeated sentinel changes nothing.
- **A client MUST NEVER treat a retained ship, ship id or `Space.Ship.Status` as proof of being aboard.** The player is aboard **only** when the most recent `Cobra.Console` or `Cobra.Context` of this connection names a real ship (id not `none`), and that is the only fact the ship-room frame, the alert ambience (6.17.1), the hit shake (6.18) and the alert sound depend on (`ClientModel.aboard`). `Space.Ship.Status` is "always on" only while aboard.
- **Commands.** With no ship, a verb that needs a console, a room or a team fails with `not_available` (hint: *You are not aboard a ship*); verbs usable anywhere (`board`, `ai`, `man` that boards...) still work (4.3). Boarding again sends the new ship's `Cobra.Console` as usual (16.3).
- Vectors: `contexts.json: no-ship-*` (the pops, the sentinel, late messages of the old ship, login not aboard, idempotence, a console cleared with the sentinel alone).

## 3.2 Plane c: live data

### 3.2.1 The envelope

Every `Space.*` data package is an object:

```json
{"seq": 12, "ship": "ss-booty-king", "epoch": 1, "full": false, "d": { ...merge patch... }, "t": 1794674002000, "tick": 4413}
```

| Field | Meaning |
|---|---|
| `seq` | per package, per connection: starts at 1 with a snapshot, +1 for every message of that package |
| `ship`, `epoch` | the ship and epoch the message belongs to; a client drops a message whose pair is not the current one (`drop_stale`) |
| `full` | `true`: `d` is the entire state document; `false`: `d` is a **JSON Merge Patch (RFC 7386)** to apply to the current document |
| `d` | the state (full) or the patch |
| `t`, `tick` | optional server time (ms since epoch) and simulation tick, for graphs and latency display |

The state document of each package is specified in chapter 5 and `schemas/states.json`. Merge-patch rules (vectors `merge-patch-null-deletes`, `snapshot-replaces-everything`): objects merge recursively, a `null` value deletes the key, arrays and scalars replace. State documents are therefore designed with **keyed maps instead of arrays** (contacts by CID, teams by number, systems by name) so that single entries can be patched or deleted.

### 3.2.2 Sequence rules (client)

Per package the client keeps `last` (the last applied seq) and a `desync` flag.

| Message | Condition | Action |
|---|---|---|
| `full:true` | any | replace the document, `last = seq`, clear `desync` |
| `full:false` | `desync` set | drop silently |
| `full:false` | no snapshot yet (`last` unset) | drop, set `desync`, send `Cobra.Resync` |
| `full:false` | `seq == last+1` | apply the patch, `last = seq` |
| `full:false` | `seq <= last` | ignore (duplicate/old), no resync |
| `full:false` | `seq > last+1` (gap) | drop, set `desync`, send `Cobra.Resync{pkg, have:last}` |

A client sends at most one `Resync` per package per second while desynchronised and again if no full arrives within 3 seconds. Vectors `gap-triggers-resync`, `duplicate-and-old`, `delta-before-full`.

### 3.2.3 Sequence rules (server)

- A subscription (or a `Resync`) is answered with a **full** snapshot whose `seq` is the next number in that package's stream (the first ever snapshot has `seq` 1). Numbering is continuous; a snapshot is not a restart. A new epoch restarts every package at 1.
- Deltas are sent only when something changed; the server MAY coalesce changes up to the subscription's `rate_ms` (default per package in chapter 5). It MAY send a spontaneous full snapshot at any time (for example every 60 seconds as a keyframe, or after a burst of changes larger than a snapshot).
- A server MUST answer `Resync` for a package it is pushing, rate-limited by `limits.max_resync_per_s`; for a package the client is not subscribed to it answers `Cobra.Error{not_subscribable}`.
- Messages of one package are never reordered. The server MUST send `Cobra.Console` before the first data of the set it introduces.

### 3.2.4 Subscriptions

Three ways a package becomes active:

1. **Implicit**: listed in `Cobra.Console.subscribe`.
2. **Explicit**: `Cobra.Subscribe {subs:[{pkg, rate_ms?, args?}]}`; allowed only for packages the current console may subscribe to (chapter 5.3) and within `limits.max_subs`.
3. **Always on**: `Space.Ship.Status` is sent to every CMCP client with a ship, even without a console, at 1 s granularity (it carries the alert state and hull for the status line).

The server answers every `Subscribe`/`Unsubscribe` with `Cobra.Subscribed {subs:[...]}`, the **complete** active set with `source` (`console` or `client`) and a failure entry (`ok:false`, `err`) for each request it rejected (`not_subscribable`, `too_many_subs`, `no_such_package`). Then it sends snapshots for the newly active packages. `Cobra.Unsubscribe {pkgs:[...]}` stops packages; the client discards their state. A package that is both implicit and explicit stays active when only one of them is removed.

`args` is an object whose meaning belongs to the package (for example `{"groups":[1,6]}` for `Space.Power.Group` to receive only those groups). Unknown args are ignored.

### 3.2.5 Events and scan reports (data without state)

`Cobra.Event {type, level?, text?, data?, t?}` reports one-off happenings (`alert`, `hit`, `fire`, `destroyed`, `docked`, `undocked`, `comm`, `notice`, `denied`) for visuals and notifications; it carries no `seq`. An `alert` event carries `level`. A **`hit`** event's `data` is `{cid: "self" | <contact id>, shield?: bool, facing: fore|aft|port|starboard|dorsal|ventral, strength?: 0..1, damage?: number}`: `cid` `self` is the player's own ship, `shield` true a shield hit (else a hull hit); only a hit on `self` shakes the display (6.18). `Space.Scan.Report` carries the result of a scan the player ran (the passive scan report) and has `ship`/`epoch` but no `seq`. Both are sent to CMCP clients regardless of subscriptions while a console of a kind allowed to see them is manned.

### 3.2.6 Rates

Default minimum interval between deltas of one package is 1000 ms unless chapter 5 says otherwise; `rate_ms` may be 100 to 60 000. A server MAY apply a floor (`limits`); `Cobra.Subscribed.subs[].rate_ms` reports the interval actually granted.

## 3.3 The context stack: screens triggered by more than manning a console

Screens are not only triggered by **manning a console**. They are triggered by **contexts**: entering a room that has a screen (the Transporter Room, sickbay, engineering, the brig, a cargo bay), being on an away team, docking, boarding, a mission event. The server drives a **context stack** on the client with `Cobra.Context`; `Cobra.Console` (3.1) remains and is defined as the context with the key `console`.

Schema `cobra.context.json`; examples `examples/messages/Cobra.Context--*.json`; vectors `conformance/contexts.json`. A client announces `Hello.context: true` (2.3) to receive it; for a client without the flag the server sends only `Cobra.Console`, mapping the top of its own stack to a console message.

### 3.3.1 Messages

```json
{"rev":13,"ship":{"id":"ss-booty-king","epoch":1},"op":"push","reason":"entered",
 "context":{"key":"room:transporter","ctx":3,"kind":"room","id":"transporter","name":"Transporter Room","screen":"fspace-crew/transporter",
            "priority":50,"subscribe":[{"pkg":"Space.Transporter","rate_ms":500},...],"commands":["transporter.select","transporter.energize",...]}}
{"rev":14,"ship":{...},"op":"pop","reason":"left","key":"room:transporter","ctx":3}
{"rev":16,"ship":{...},"op":"set","reason":"resume","stack":[ {console context}, {room context} ]}
{"rev":17,"ship":{...},"op":"clear","reason":"reset"}
```

| Field | Meaning |
|---|---|
| `rev` | the **same counter** as `Cobra.Console.rev` (3.1): +1 for every `Cobra.Console` or `Cobra.Context` the server sends on this connection; a client applies messages in `rev` order and ignores a lower or equal rev (`ignore_old_context`, `ignore_old_console`) |
| `ship` | `{id, epoch}`: a different ship or epoch resets the client first (16.3), then the message applies |
| `op` | `push` adds or replaces the context with that `key`; `pop` removes it; `set` replaces the **whole** stack; `clear` empties it |
| `context.key` | identity within the stack: `console`, `room:<id>`, `away:<team>`, `dock:<contact>`, `event:<id>` |
| `context.ctx` | the **instance serial**, increasing with every push on the connection. A `pop` names the serial it removes |
| `context.kind` | `console`, `room`, `away`, `dock`, `event` |
| `context.screen`, `title` | the screen to show (`std.<name>` or `<pack>/<screen>`) |
| `context.priority` | 0..200; defaults by kind: **console 100, event 80, away 60, room 50, dock 40** |
| `context.subscribe`, `commands` | the packages to stream while the context is on the stack, and the verbs the context offers |
| `context.readonly`, `manned_by`, `theme` | as in `Cobra.Console` |
| `context.ttl_s` | the client removes the context itself after this many seconds (an event that times out) |
| `reason` | informational: `entered`, `left`, `manned`, `unmanned`, `resume`, `event`, `expired`, `boarded`, `docked`, `away`, `ship_hop`, `reset` |

### 3.3.2 Rules (client; normative)

1. **The active context** is the one with the highest `priority`; equal priorities are broken by the **highest `ctx`** (the most recent push). The client shows the active context's screen. Every other context stays on the stack and **keeps its subscriptions live**, so when the top context is popped the previous screen returns at once with its data already current. By default a **manned console wins** over a room (100 against 50) and an urgent event (80) wins over a room but not over a console; a server may override priorities per context.
2. **Reference counting of subscriptions.** Each package has a count of **holders**: every context on the stack that lists it, plus 1 if the client subscribed to it explicitly (`Cobra.Subscribe`). A package is live while its count is above zero; its state is discarded, and the server stops pushing it, when the count reaches zero. Leaving one context never drops data another context (or the client) still needs (vectors `manned-console-on-top-then-unman-returns`, `explicit-subscription-is-a-reference`). The effective `rate_ms` of a package is the smallest among its holders.
3. **Commands** are offered from the **active context's** `commands` list (and verbs usable anywhere); an AI-controlled ship offers none (16.4); a `readonly` active context offers none (vector `commands-follow-the-active-context`).
4. **Idempotence and staleness.** Re-announcing a context with the same `key` and the same `ctx` changes nothing visible; a `push` whose `ctx` is *lower* than the one on the stack is ignored (`ignore_stale_push`); a `pop` whose `ctx` does not match the instance on the stack (or whose key is absent) is ignored (`ignore_stale_pop`), so a late pop of a previous visit never removes the current one (vector `stale-pop-ignored-after-reentry`).
5. **`set`** replaces the entire stack atomically and is the **resynchronisation** message: after `Welcome` on a connection where the player already has contexts (reason `resume`), after a burst of changes, or whenever the server is unsure what the client holds. Packages no longer listed are dropped.
6. **Expiry.** A context with `ttl_s` is removed by the client when the time is up (`expire`), dropping its packages (vector `ttl-expiry`); the server SHOULD still send the `pop`.
7. **Disconnect, reconnect, ship hop.** On disconnect the client discards **everything** (stack, subscriptions, data, counters); the server's counters restart on the new connection; after `Welcome` the server sends the current stack with `op: set` (or `Cobra.Console` for a context-less client). On a ship or epoch change the client clears the whole stack and all data **before** applying the message that announced the new ship (vectors `ship-hop-clears-everything`, `context-on-new-ship-resets-first`, `disconnect-clears-all-and-rev-restarts`).
8. **Visual transitions** may be debounced (≤ 250 ms) so the screen does not flash while the player walks through rooms; **state and data are applied immediately**, only the presentation is delayed.

### 3.3.3 Rules (server; normative)

1. **Coalesce rapid changes.** A player passing through rooms without stopping must not make the screen flicker: the server SHOULD wait a **settle time** (default 400 ms) before pushing a room context, send nothing for a room the player left within it, and may send one `op: set` instead of a burst of pushes and pops (vectors `rapid-room-changes-equal-one-set`, `rapid-changes-as-one-set`: the same final state).
2. Assign every push a new, increasing `ctx`; pop with the serial of the instance being removed; re-announce idempotently with the same key and serial.
3. Send the context **before** the data of the packages it introduces, exactly like `Cobra.Console` (3.1), and stop pushing a package only when no context lists it (mirror the client's reference counts).
4. **Priorities** decide conflicts: two contexts that want different screens do not need negotiation; the stack's rule 1 above decides. A server that wants an urgent event to take over regardless of consoles gives it a higher priority than 100 (up to 200).
5. A client that did not announce `context` gets only `Cobra.Console`, built from the highest-priority stack entry (the server computes the active context itself).
6. The permission to use a verb is decided by the **server from the player's situation** (consoles they man, rooms they are in, away teams they belong to; 4.3 step 6), not from the client's stack; the context's `commands` list tells the client what to *offer*.

### 3.3.4 Relation to `Cobra.Console`

A `Cobra.Console` message is processed exactly as: a **push** of the context `{key:"console", ctx: rev, kind:"console", priority: 100 (or the message's), screen, subscribe, commands, readonly}` when `console` is non-null (or the screen is read-only), or a **pop** of `console` when it is null; the ship/epoch rule, the `rev` rule and the actions are those of 3.1. The two messages can therefore be mixed on one connection (the reference model in `tools/cmcp_ref.py` handles both with the same stack).

### 3.3.3 The generic ship room: `room:shiproom` (normative)

Most rooms of a ship have no special screen (corridors, the bridge, quarters, the ready room), so a player walking around would see no CMCP screen and therefore no theme frame, alert pill, alert hue and pulse (6.17.1), hit shake (6.18) or notice row (6.16). The server therefore sends a **generic ship-room context for every ship room that has no special screen**:

| | |
|---|---|
| key / kind / id | **`room:shiproom`** / `room` / `shiproom` |
| `screen` | **`std.shiproom`** (the pack screen `<pack>/shiproom` where the ship's pack provides one) |
| `name` | the **room's name** (shown in the screen's status line as `$ctx.name`) |
| `priority` | **35**, set explicitly by the server: below a dock (40) and below every special room (50), console (100) |
| `subscribe` / `commands` | none beyond `Space.Ship.Status` (always on) / none (verbs usable anywhere only) |
| `ambient` | true (the ship-wide alert ambience, 6.17.1, applies) |

**Server rule.** While the player is **aboard a ship**, the server pushes `room:shiproom` on boarding and **re-pushes it (the same key, a higher `ctx`, the new `name`) each time the player enters an ordinary room**; special rooms (sickbay, transporter, engineering, cargo, brig) push their own contexts at priority 50, which cover it, and **a console (100) and a dock (40) cover it too**; it is not popped when they go, so the screen returns under them. It is **popped when the player leaves the ship** (unboard, a ship hop clears the whole stack, 16.9). It is sent only to clients that announced `Hello.context` (a context-less client gets `Cobra.Console` only and no screen). A push with the same key and a **lower** `ctx` is stale (3.3.2 rule 4). Vectors `contexts.json: shiproom-*`.
**Content (6.11).** Minimal: a **status strip** (ship name and class, the alert, hull and shields), the **room name**, and the **textport**; a small viewscreen is optional (a pack may add one, subscribing to what it needs). Its job is to carry the effects: the theme frame with the alert pill, the alert ambience and pulse, the hit shake and the notice row. **Consent and menu:** the built-in `std.shiproom` needs no consent (a pack screen follows `pack_consent`, 8.8); the screen menu of a player on the ship room lists just that screen (6.14) and the directory shows it as "shown in its own room".

### 3.3.4 Closing a screen: `Cobra.Context.Close` (client → server, normative)

When the player **closes the screen they are on** (the X button of SquatClient's window, the close key or `/cmcp close` in gtf) the client **tells the game, and the game decides what that means**. Schema `cobra.context.close.json`; examples `Cobra.Context.Close--*.json`; vectors `conformance/close.json`.

```json
→ {"id":41,"key":"console","ctx":4,"kind":"console","reason":"user"}        // Cobra.Context.Close
← {"id":41,"ok":true}                                                         // Cobra.Reply, then the context update:
← {"rev":22,"ship":{...},"console":null,"reason":"unmanned",...}              //   Cobra.Console (a console is unmanned) or
← {"rev":23,"ship":{...},"op":"pop","reason":"closed","key":"room:transporter","ctx":3}   // Cobra.Context pop
← {"id":42,"ok":false,"err":"not_permitted","hint":"Hold position: boarders are on deck 4."}  // the game refused: the context stays
```

| Field | Meaning |
|---|---|
| `id` | request id chosen by the client (as for `Cobra.Cmd`); the server answers with a `Cobra.Reply` carrying it |
| `key`, `ctx` | the context whose screen was closed (the **active** context: the screen shown, even when the player had switched the local view through the menu) and the instance serial the client holds |
| `kind` | optional: `console`, `room`, `away`, `dock`, `event` |
| `reason` | `user` (default): the player pressed the close control or key; `client`: the client closed the screen on its own (its window was closed, the renderer shut down) while the connection stays |

**When it is sent** (`close_sends`): the player closes the screen (close control, close key, `/cmcp close`) or the client's window is closed. **When it is NOT sent**: the screen is merely **replaced** (a menu switch, a higher-priority context taking over, a local view switch), the **game** popped, set or cleared the context (`Cobra.Console`, `Cobra.Context`), a `ttl_s` expiry, a disconnect or ship hop, **screen off** (6.13.1: F4 only hides the screen locally and sends nothing), or a notice was dismissed. It is sent only by a client that announced `Hello.context`; a context-less client closing its console sends `Cobra.Cmd console.unman` instead.

**What the server does** (reference, `close_policy`): the game decides and **may refuse**.
- **console** held by the player: **unman** it and pop it (`Cobra.Console` with `console: null`, reason `unmanned`; a context client also sees the `console` context popped). A **read-only** console view (held by someone else or the AI): just dismiss the view (pop), the console itself is untouched.
- **special room** (sickbay, transporter, engineering, cargo, brig) and the generic **`room:shiproom`**: **hide it for this visit**: pop it with reason `closed` and **do not re-push it until the player re-enters** the room (the ship room: until the next ordinary room); the player stays in the room.
- **dock**: pop; re-pushed at the next docking. **away**: pop the screen but the player **stays on the team**; re-pushed at the next away event. **event**: dismiss (pop).
- **Refusal**: `Cobra.Reply {ok:false, err:"not_permitted", hint}` (an urgent event, a duty that must stay on screen): the context stays. A stale or unknown `ctx` or key: `not_found`.
- The server answers every Close with exactly one `Cobra.Reply` (4.3 timing) and then the normal context update; the update for a manned console is the `Cobra.Console` of 3.1, otherwise a `Cobra.Context` `pop` with reason **`closed`**.

**What the client does** (`CloseTracker`): it **does not hide the screen itself**: it sends, then waits for the game's update. `ok` → the pop or the `Cobra.Console` null arrives and the next context (or none) shows; `ok:false` → **the context stays**, an **error notice** shows the hint (6.16, also logged), and nothing else changes; **5 s without a reply** → treated as refused (*no answer*), the context stays; `not_found` → ignored quietly (it was already gone). At most **2 requests per second**. A client whose window is closed by the OS while connected sends `reason: client` and, with no screen left to show, behaves as if screen off until a context update arrives.
