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
| `rev` | integer, +1 for each `Cobra.Console` the server sends on this connection. The client applies them in rev order and ignores a lower or equal rev (vector `old-console-rev-ignored`). |
| `ship` | the ship the player is aboard (chapter 16): id, epoch, ai flag, suggested theme and layout pack. |
| `console` | the console the player mans, or `null` if none. `manned_by` is the player's name (or another player's, or `AI`). |
| `readonly` | `true`: show the screen but offer no commands (ship on AI, console manned by someone else). |
| `reason` | why it was sent: `manned`, `unmanned`, `boarded`, `ai_on`, `ai_off`, `taken`, `resume`, `pack_changed`. Informational. |
| `screen` | which screen to show: `std.<name>` (built in) or `<packid>/<screenid>` (pack). Absent with `console:null` means "no console screen". |
| `title`, `theme` | optional title; `theme` is a suggestion for this console only. |
| `subscribe` | the **implicit subscription**: packages the server will push while this console is active, with optional `rate_ms` and `args`. The client does not send `Cobra.Subscribe` for them. |
| `commands` | verbs accepted while this console is active (a subset of `Welcome.commands`). |

Client behaviour (normative; vectors in `conformance/scenarios.json`, run by `ClientModel` in the reference tool):

1. If `ship.id` or `ship.epoch` differs from the current ones: discard **all** CMCP state (every package document, sequence counters, subscriptions), then continue as a fresh start (chapter 16).
2. Replace the implicit subscription set. For every package that was in the old set and is not in the new one: discard its state (the server has stopped it).
3. Show the screen: if `console` is null and `readonly` is not set, show no console screen (the normal text UI). Otherwise show `screen`; if it is a pack screen whose pack is not available yet, show the built-in screen of the same console meanwhile (16.5) and fetch the pack.
4. `readonly` (or `ship.ai`) → the UI MUST NOT offer commands; the screen stays, data keeps updating.
5. A command not in `commands` MUST NOT be sent (the server would answer `not_available`).

Server behaviour: `Cobra.Console` MUST be sent (a) after `Welcome` when the player is already manning (reason `resume`), (b) on every `man`, `unman`, board, AI change, or when another player takes the console, (c) before any data of the new set. The server MUST NOT push packages outside the union of the implicit set, the client's explicit subscriptions, and `Space.Ship.Status`.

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

`Cobra.Event {type, level?, text?, data?, t?}` reports one-off happenings (`alert`, `hit`, `fire`, `destroyed`, `docked`, `undocked`, `comm`, `notice`, `denied`) for visuals and notifications; it carries no `seq`. `Space.Scan.Report` carries the result of a scan the player ran (the passive scan report) and has `ship`/`epoch` but no `seq`. Both are sent to CMCP clients regardless of subscriptions while a console of a kind allowed to see them is manned.

### 3.2.6 Rates

Default minimum interval between deltas of one package is 1000 ms unless chapter 5 says otherwise; `rate_ms` may be 100 to 60 000. A server MAY apply a floor (`limits`); `Cobra.Subscribed.subs[].rate_ms` reports the interval actually granted.
