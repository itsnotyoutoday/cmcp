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
| `epoch` | the ship epoch the client believes it is on; the server answers `stale_ship` on mismatch (so a click racing a boarding never acts on the wrong ship) |
| reply `ok` | `true` if the server accepted and ran it; `false` otherwise, with `err` (a code from 4.4), optional `hint` (text for the player) and `hint_cmd` (a typed command that fixes it, e.g. `man opera`, `ai off`), optional `result` object |

## 4.2 The catalogue advertised in Welcome

`Welcome.commands` is a list of command specs (`schemas/common.json#/$defs/commandspec`):

| Field | Meaning |
|---|---|
| `name`, `consoles` | verb and the console ids that may use it (`[]` = any, even with no console: used for `ship.board`, `ship.ai`) |
| `mutating` | the command changes game state; clients MUST show the player what is sent (4.5) and SHOULD ask for confirmation for commands marked `confirm` by a pack |
| `class` | `action` (default) or `continuous` (4.6) |
| `text` | the equivalent typed command with `{arg}` placeholders: `dmg assign {team}={system}` |
| `args` | map name → `{type, min, max, maxlen, values, pattern, required (default true)}`; types `int`, `number`, `string`, `bool`, `enum`, `cid` (a contact id present in `Space.Contacts`) |
| `rate_per_s` | maximum sustained rate for this verb |
| `status` | provenance: `live-verified`, `component-model`, `proposed` (chapter 5.1) |

The server re-validates everything; client-side validation exists to avoid pointless sends and to disable buttons.

## 4.3 Server processing order

For each `Cobra.Cmd` the server MUST proceed in this order and answer with the first failure (error codes in 4.4):

1. connection READY, else `Cobra.Error{not_ready}` (no id is trusted before Welcome);
2. well-formed (`id`, `cmd` present), else `Cobra.Error{bad_request}`;
3. `epoch` matches the player's current ship epoch (when given), else `stale_ship`;
4. verb known, else `unknown_cmd`;
5. the player is aboard a ship that is not on AI, else `ship_on_ai` (with `hint_cmd:"ai off"` when the player may take control);
6. the player mans a console that may use the verb, else `not_available` (hint: the game's own text, e.g. "That function is not available from this console.", and `hint_cmd` such as `man opera`); if the console is read-only because someone else took it, `console_taken`;
7. the player is permitted (flags, roles), else `not_permitted`;
8. arguments valid per the spec, else `bad_args` (`hint` names the first bad argument);
9. rate limit not exceeded, else `rate_limited`;
10. **execute through the same code path as the typed command** (same permission checks, same side effects, same text output to the player), then reply `ok:true` or the game's failure as `ok:false` with the closest code and the game's message in `hint`.

The server MUST reply to every `Cobra.Cmd` with exactly one `Cobra.Reply` (or `Cobra.Error` in steps 1 and 2) within 5 seconds; if execution is still pending it replies `busy`. A client treats 10 seconds without a reply as failure and shows "no answer".

**Same path as typing.** The game's usual text output of the command (for example the lines `dmg assign` prints) goes to the player's text stream exactly as if typed. CMCP data then updates the screens through the normal data pushes; a reply does not carry the new state (a `result` object MAY carry small facts such as an assigned team id).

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

Controls that stream values (the joystick: `helm.stick {yaw, pitch, throttle}`) use `class:"continuous"`: the client sends at most `rate_per_s` (10) per second, only while the control is changing, and one final message when it is released. The server applies only the newest and MAY drop the rest; it replies `ok` at most once per second per verb (the client does not wait). Continuous commands are never confirmed.

## 4.7 Idempotence

A repeated `id` within 60 seconds MUST NOT run the command twice: the server answers with the original reply. A client MUST NOT reuse an id within 60 seconds. After a reconnect ids may restart.

## 4.8 The command catalogue (version 1)

`status` says how sure the verb is. **live-verified**: the text form was confirmed on the running CobraMUSH dev game. **component-model**: the engine has the component command (`Fire`, `Lock`, ...) but the player-facing text was not observed. **proposed**: a design for CMCP.

| Verb | Consoles | Typed form | Args | Status |
|---|---|---|---|---|
| `dmg.assign` | operations | `dmg assign {team}={system}` | team int 1..20, system string | live-verified |
| `power.set` | operations | `power {target}={value}` | target group or component name, value `max`/`off`/`N%`/amount | live-verified |
| `eng.main` / `eng.aux` | operations | `eng main {value}` / `eng aux {value}` | value as above | live-verified |
| `hatch.toggle` | operations | `hatch` | | live-verified |
| `dock.doors` | operations | `dd {state}` | state `open`/`close` | live-verified (ship without doors answers "not present") |
| `tractor.lock` | operations | `tractor lock {cid}` | cid | live-verified |
| `tractor.dest` | operations | `tractor dest {room}` | room string | live-verified |
| `tractor.engage` / `tractor.reset` | operations | `tractor engage` / `tractor reset` | | live-verified |
| `scan.srs` / `scan.lrs` | operations, science | `srs` / `lrs` | | `srs` run live; `lrs` listed in the game's own Operations help |
| `scan.passive` / `scan.internal` / `scan.dock` | operations, science | `passive {cid}` / `internal {cid}` / `dockscan {cid}` | cid | listed in the game's own Operations help (text forms), report output seen live |
| `target.lock` | tactical | `lock {cid}` | cid | component-model |
| `weapon.fire` | tactical | `fire {mount}` | mount name or `all` | component-model |
| `weapon.torpedo` | tactical | `launch {tube}` | tube int | component-model |
| `helm.stick` | navigation | (none; continuous) | yaw, pitch -1..1, throttle 0..1 | proposed |
| `ship.board` | any | `board {ship}` | ship id | proposed (PoC) |
| `ship.ai` | any | `ai {state}` | `on`/`off` | proposed (PoC) |

Command ids are lower-case dotted. Games add verbs by listing them in `Welcome`; clients ignore verbs they have no UI for.
