# 4. Commands: `Cobra.Cmd` and `Cobra.Reply`

Schemas `cobra.cmd.json`, `cobra.reply.json`; examples `Cobra.Cmd--*.json`, `Cobra.Reply--*.json`; machine-readable catalogue `examples/commands.catalogue.json`.

A command is a click turned into a request. It is **not** a way to type arbitrary text: the client may only send verbs the server listed in `Cobra.Welcome.commands`, with arguments that match the listed argument specs.

## 4.1 Messages

```json
→ {"id":17,"cmd":"dmg.assign","args":{"team":3,"system":"Port_Nacelle"},"epoch":1}
← {"id":17,"ok":true}
← {"id":21,"ok":false,"err":"not_available","hint":"That function is not available from this console.","hint_cmd":"man opera"}
```

| Field | Meaning |
|---|---|
| `id` | integer 1..4 294 967 295 chosen by the client, unique among its outstanding and recent commands (a counter is fine) |
| `cmd` | verb name, `^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$` (`dmg.assign`) |
| `args` | object; keys and types as in the verb's spec |
| `text` | optional, `auto` (default) or `none`: for a **read-only verb with a `result_doc`** (4.3.1) `none` asks the server to deliver the result as a data document **without** printing the typed text; ignored for every other verb |
| `epoch` | the ship epoch the client believes it is on; the server answers `stale_ship` on mismatch (so a click racing a boarding never acts on the wrong ship) |
| reply `ok` | `true` if the server accepted and ran it; `false` otherwise, with `err` (a code from 4.4), optional `hint` (text for the player) and `hint_cmd` (a typed command that fixes it, e.g. `man opera`, `ai off`), optional `result` object, optional `text` (`printed` or `suppressed`: what the server did with the verb's typed text output, 4.3.1) |

## 4.2 The catalogue advertised in Welcome

`Welcome.commands` is a list of command specs (`schemas/common.json#/$defs/commandspec`):

| Field | Meaning |
|---|---|
| `name`, `consoles` | verb and **who may use it**: console ids (`operations`), `*` (any manned console), contexts `room:<id>`, `away:<id|*>`, `event:<id>`, `dock:<id>` (3.3), or `[]` (anywhere, even with no console: `console.man`, `ship.board`, `ship.ai`) |
| `mutating` | the command changes game state; clients MUST show the player what is sent (4.5) and SHOULD ask for confirmation for commands marked `confirm` by a pack |
| `class` | `action` (default) or `continuous` (4.6) |
| `text`, `text_alt` | the equivalent typed command with `{arg}` placeholders: `dmg assign {team}={system}`; `text_alt` lists other typed forms of the same verb (`repair.priority`: `priority {systems}`) |
| `args` | map name → `{type, min, max, maxlen, values, pattern, items, maxitems, required (default true)}`; types `int`, `number`, `string`, `text` (free text without control characters, default ≤ 160), `id` (`[A-Za-z0-9_.-]{1,64}`), `bool`, `enum`, `cid` (a contact id the server knows, present in `Space.Contacts`), `pos` (`[x,y,z]` metres, finite, \|v\| ≤ 10¹³), `list` (of `items`, ≤ `maxitems`) |
| `rate_per_s` | maximum sustained rate for this verb |
| `status` | `live-verified` (typed form confirmed on the real game) or `designed` (chapter 18) |

The server re-validates everything; client-side validation exists to avoid pointless sends and to disable buttons.

## 4.3 Server processing order

For each `Cobra.Cmd` the server MUST proceed in this order and answer with the first failure (error codes in 4.4):

1. connection READY, else `Cobra.Error{not_ready}` (no id is trusted before Welcome);
2. well-formed (`id`, `cmd` present), else `Cobra.Error{bad_request}`;
3. `epoch` matches the player's current ship epoch (when given), else `stale_ship`;
4. verb known, else `unknown_cmd`;
5. the player is aboard a ship (the **no-ship** state of 3.1.1 answers `not_available`, hint *You are not aboard a ship*, for every verb whose `consoles` list is not empty) that is not on AI, else `ship_on_ai` (with `hint_cmd:"ai off"` when the player may take control);
6. the player **holds** a console or context that may use the verb (the console they man, a room they are in, an away team they belong to; `*` accepts any manned console), else `not_available` (hint: the game's own text, e.g. "That function is not available from this console.", and `hint_cmd` such as `man opera`); if the console is read-only because someone else took it, `console_taken`;
7. the player is permitted (flags, roles), else `not_permitted`;
8. arguments valid per the spec, else `bad_args` (`hint` names the first bad argument);
9. rate limit not exceeded, else `rate_limited`;
10. **execute through the same code path as the typed command** (same permission checks, same side effects, same text output to the player, except as 4.3.1 says for `text: none`), then reply `ok:true` or the game's failure as `ok:false` with the closest code and the game's message in `hint`.

The server MUST reply to every `Cobra.Cmd` with exactly one `Cobra.Reply` (or `Cobra.Error` in steps 1 and 2) within 5 seconds; if execution is still pending it replies `busy`. A client treats 10 seconds without a reply as failure and shows "no answer".

**Same path as typing.** The game's usual text output of the command (for example the lines `dmg assign` prints) goes to the player's text stream exactly as if typed. CMCP data then updates the screens through the normal data pushes; a reply does not carry the new state (a `result` object MAY carry small facts such as an assigned team id).

### 4.3.1 Results as data: `text` and `result_doc`

A CMCP screen should not make the player read a scan out of the game text. Every **read-only** verb whose result is a document names it in the catalogue as **`result_doc`** (`{pkg, mode?, kind?, key?}`):

| Verb | `result_doc` | Typed form |
|---|---|---|
| `scan.srs` | `Space.Contacts` (`mode: srs`; `range_m`) | `srs` |
| `scan.lrs` | `Space.Longrange` (`mode: lrs`, a keyed long-range contact map, 5.4) | `lrs` |
| `scan.passive` | `Space.Scan.Report` (`kind: passive`, `key: cid`) | `passive <cid>` |
| `scan.internal` | `Space.Scan.Report` (`kind: internal`, `key: cid`) | `internal <cid>` |
| `scan.dock` | `Space.Scan.Report` (`kind: dock`, `key: cid`) | `dockscan <cid>` |
| `scan.transporter` | `Space.Scan.Report` (`kind: transporter`, `key: cid`) | `tscan <cid>` |

Rules (vectors `conformance/results.json`):

1. **`text: none`** on a verb that is read-only **and** has a `result_doc`: the server runs the verb through the same code path but **does not print** its typed text output; it sends the result **document** (a `full` snapshot of the package, or the `Space.Scan.Report` event) and the `Cobra.Reply` with `text: "suppressed"`. The document is sent whether or not the client is subscribed to the package where the package is an event (`Space.Scan.Report`); a state package (`Space.Contacts`, `Space.Longrange`) reaches the client that subscribed to it (the screen that shows it subscribes, 6.14).
2. **`text: auto`** (the default) and every other verb: the typed text is printed exactly as before; a mutating verb always keeps its text and its client-side echo (4.5). `text: none` on such a verb is **ignored** (`text: "printed"`).
3. A **typed** command (the player typing `srs`) is unaffected: it prints text as ever; a server MAY also push the document.
4. A server that never implements `text: none` is still correct: the document is sent and the text is printed too.

A `cmd` action in a pack carries the same field (`{"cmd":"scan.lrs","text":"none"}`, 6.9).

`Cobra.Context.Close` (3.3.4) is answered by the same `Cobra.Reply` (`ok`, or `not_permitted` with a `hint` when the game keeps the context, `not_found` for a stale context); it is a control message, not a verb: it has no catalogue entry and no `text`.

## 4.4 Error codes

| Code | Meaning | Typical hint |
|---|---|---|
| `bad_request` | message malformed | |
| `unknown_cmd` | verb not in the catalogue | |
| `not_available` | no manned console permits it | game text; `hint_cmd` `man <console>` |
| `console_taken` | console is read-only (manned by someone else) | name of the other player |
| `ship_on_ai` | the ship is under AI control | `ai off` |
| `stale_ship` | `epoch` does not match | |
| `not_permitted` | player lacks the right | |
| `bad_args` | argument missing/invalid | which one |
| `rate_limited` | too fast | |
| `busy` | accepted, still executing | |
| `conflict` | state changed under the command (target gone) | |
| `not_ready` | handshake not complete | |
| `too_large` | message over the limit | |
| `no_such_package`, `not_subscribable`, `too_many_subs` | subscription errors | |
| `not_found` | pack not found | |
| `unsupported_version` | | |
| `internal` | server fault; never exposes details | |

## 4.5 What the player sees

For every `mutating` command the client SHOULD echo the equivalent typed text to the output pane as a client-generated line (SquatClient and gtf use the form `lcars> dmg assign 3=Port_Nacelle`), built from the verb's `text` template with the arguments substituted, **before** sending. It is visually distinct from game output and never sent to the game as text. When the reply is an error with a `hint`, the client shows the hint (a `hint_cmd` MAY be offered as a clickable suggestion). The game's own output of the command arrives as normal text.

## 4.6 Continuous commands

Controls that stream values (the optional joystick: `helm.stick {yaw, pitch, throttle}`; clients without one steer with the ordinary verbs `helm.heading`, `helm.speed`, `helm.warp`, `helm.stop`, `nav.plot_to`, `nav.engage`, `helm.dock`, `helm.undock`) use `class:"continuous"`: the client sends at most `rate_per_s` (10) per second, only while the control is changing, and one final message when it is released. The server applies only the newest and MAY drop the rest; it replies `ok` at most once per second per verb (the client does not wait). Continuous commands are never confirmed.

## 4.7 Idempotence

A repeated `id` within 60 seconds MUST NOT run the command twice: the server answers with the original reply. A client MUST NOT reuse an id within 60 seconds. After a reconnect ids may restart.

## 4.8 The command catalogue

`status` is `live-verified` for verbs whose typed text was confirmed on the running CobraMUSH dev game or listed in its own Operations help, and `designed` for every other verb, defined in **chapter 18** (the role-based crew game). The full machine-readable catalogue is `examples/commands.catalogue.json`; chapter 18.3 lists all of it by role. The **real game's verbs keep their exact typed forms**:

| Verb | Who | Typed form | Args |
|---|---|---|---|
| `dmg.assign` | operations, engineering, room:engineering | `dmg assign {team}={system}` | team, system |
| `power.set` | operations, engineering, room:engineering | `power {target}={value}` | target, value |
| `eng.main` | operations, engineering | `eng main {value}` | value |
| `eng.aux` | operations, engineering | `eng aux {value}` | value |
| `hatch.toggle` | operations | `hatch` | – |
| `dock.doors` | operations | `dd {state}` | state |
| `tractor.lock` | operations | `tractor lock {cid}` | cid |
| `tractor.dest` | operations | `tractor dest {room}` | room |
| `tractor.engage` | operations | `tractor engage` | – |
| `tractor.reset` | operations | `tractor reset` | – |
| `scan.srs` | operations, science | `srs` | – |
| `scan.lrs` | operations, science | `lrs` | – |
| `scan.passive` | operations, science | `passive {cid}` | cid |
| `scan.internal` | operations, science | `internal {cid}` | cid |
| `scan.dock` | operations, science | `dockscan {cid}` | cid |

System, deck, team and group names in arguments (`dmg.assign.system`, `repair.priority.system`, `power.set.target`, `power.reroute`) are matched **case-insensitively** by the server (normalised: lower case, underscores and spaces equal), so a sprite zone id (`port_nacelle`) can be passed for `Port_Nacelle`.

Command ids are lower-case dotted. Games add verbs by listing them in `Welcome`; clients ignore verbs they have no UI for.

A catalogue of ~100 verbs does not fit one default-sized (16 KiB) GMCP body: `Cobra.Welcome.commands` carries part 1 and sets `commands_parts: n`; the rest follows immediately as `Cobra.Commands {part, parts, commands}` (parts 2..n, each within the client's `max`). The catalogue is complete when all `n` parts have arrived; a client MUST NOT offer commands before then. A client with a large `max` receives it in one message (`commands_parts` absent or 1).
