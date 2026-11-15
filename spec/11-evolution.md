# 11. Evolution rules

## 11.1 Additive-only within a version

Within CMCP 1:

1. **Fields are only ever added.** A message, state document, pack or recipe may gain optional fields; no field changes meaning or type, none is removed, none becomes required.
2. **Unknown keys are ignored** by every receiver (objects of any depth), unknown enum values are treated as the documented "unknown" (a client shows the raw string; a server answers `bad_args`/`bad_request` only for fields it requires). Schemas in this repository therefore leave `additionalProperties` open.
3. **Unknown packages, events, commands, widgets, screens, sound events** are ignored (data) or omitted (widgets) without error. A server MAY send a package the client did not list in `Hello` only if the client could not have requested it otherwise; a client ignores packages it does not know.
4. **New packages and commands** appear in `Cobra.Welcome.packages` and `commands`; clients use what they understand.
5. **New message types** within `Cobra.*` are allowed only if a v1 peer ignoring them stays correct (that is, they are optional notifications, never requests that need an answer).

## 11.2 When the protocol version bumps

`proto` changes (1 → 2) only for changes that make a v1 peer **incorrect**: a field's meaning changes, a required field is added or removed, the envelope changes, sequencing or the handshake changes, an existing error code changes meaning, the framing changes.
A server may speak several versions (`Cobra.Server.proto: [1,2]`); the client picks the highest common one (2.3). A v2 server MUST keep serving v1 until it announces end of support in `Cobra.Welcome.features` as `"deprecated:1@2027-06-30"` at least two releases (or 6 months) in advance.

## 11.3 Independent version numbers

| Thing | Version | Bumps when |
|---|---|---|
| CMCP protocol | `proto` (int) | 11.2 |
| layout pack format | `format` (int, in the pack) and `needs.proto` | the pack schema changes incompatibly; clients refuse a higher `format` |
| sprite, recipe, sound pack, era map | `format` (int) | the same |
| a widget | `widgets` map value (int) | its props or events change incompatibly (a new optional prop does not bump) |
| a pack's content | semver `version` | content changes; major = prompts the player again (8.8) |
| a package's data shape | none; additive only | an incompatible shape needs a **new package name** (e.g. `Space.Power.Group2`) announced alongside the old one |

## 11.4 Name reservations

| Prefix | Owner |
|---|---|
| `Core.*` | the GMCP standard (`Core.Hello`, `Core.Supports.*`, `Core.Ping`, ...): CMCP only uses these as GMCP defines them |
| `Cobra.*` | CMCP control plane (handshake, console, subscriptions, commands, events, packs) |
| `Space.*` | CMCP space-game data |
| `Sound.*` | CMCP audio |
| `Voice.*` | **reserved** for voice signalling (chapter 17); not used in v1 |
| `Client.*`, `Char.*`, `Room.*`, `Comm.*`, `Group.*` | other GMCP standards; CMCP does not use them |
| `Xp.*` | experimental, any implementer, no stability promise (the segment is two letters to stay inside the name rule) |
| `Game.<Name>.*` | a game's own additions (e.g. `Game.Fspace.Hud`), outside CMCP |

Event ids, command names and widget names are lower-case; games add their own freely; to avoid clashes with future CMCP names a game-specific one SHOULD carry a prefix (`fs_`, `fs.`).

## 11.5 Deprecation

A deprecated field, package, command or widget keeps working for at least two releases of this specification. Deprecation is announced in this document's change log, in `Welcome.features` as `deprecated:<item>`, and by schema `deprecated: true`. A deprecated item is never reused with a different meaning.

## 11.6 Change log

- **Draft 1 (2026-11-14)**: first edition: framing, handshake, planes, commands, catalogue, packs, art, delivery, audio (events, staging, recipes, era maps), security, ships.

## 11.x Reserved extension: scripted themes (jailed remote Lua)

Theme packs (chapter 19) are data. Anything a data theme cannot express (procedural art, per-frame logic, bespoke widgets) is reserved for a **future** tier: a **jailed remote Lua** script bound to the scene and widget API, delivered, hashed and consented separately, under the limits of chapter 10. It is **not part of this edition**; v1 clients do not run remote code (chapter 10), and a theme pack never embeds code. When it arrives it will be a separate pack kind, so a data theme keeps working unchanged.
