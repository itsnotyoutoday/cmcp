# CMCP 2: decisions and status (the one page everyone works from)

> **ALPHA, IN ACTIVE DEVELOPMENT.** CMCP 2 is not frozen: the user tests it against real clients and the design follows what works and what reads well (for example the level cap in 20.14.9 and the rules in 20.14.1a came from that). Nothing here is a finished standard; expect changes. Nothing is deployed to a public game other than the dual-serving testgame on nexus, where released v1 clients keep working unchanged.


Maintained by the CMCP session. Source of truth for the protocol is `20-protocol-v2.md`; this file says what is **decided**, by whom, what **state** each part is in, and what is **open**.
If you (SquatClient, gtf, core, testgame) think a line is wrong, say so to the CMCP session; do not work around it silently.

## 1. Decided (with the decider)

| # | Decision | By |
|---|---|---|
| D1 | The protocol states what a game wants and the minimum every client must honour. **How a client builds it is the client's choice** (SquatClient and gtf may do the same thing differently). Spec 20.14.1a (minimal contract) and 20.14.8 (not defined). | user |
| D2 | Version is named in the GMCP gate: a client announces exactly one of `Cobra 1` / `Cobra 2`; the server serves that one for the connection. Old servers/clients are never sent messages they do not know. | user + spec 20.2 |
| D3 | Released builds speak **v1 only** and keep working against v1 and the dual-serving testgame. CobraMUSH will speak **v2 only**. | user |
| D4 | The testgame dual-serves; it keeps v1 for **one week after** v2 is deployed to nexus. **Nothing is deployed to nexus yet**; the live nexus game is v1. | user |
| D5 | The definition is **announced** (`def` in `Cobra.Server`/`Welcome`) and **fetched on request** (`Cobra.Defs.Get` -> `Ref` url or `Data`), acknowledged with `Cobra.Defs.Have`; nothing streams before that. It may be served from another port or host (20.3.7). | user |
| D6 | v2 model: **scopes** own lifetimes (`Cobra.Scope`), contexts have a game-defined **type**, **layout** (what to draw) is separate from **context** (where you are, data, verbs). **A console is just a context of type `ship.console`**; there is no `Cobra.Console`. | user |
| D7 | `ambient` absent means **false**; the testgame sets it explicitly. | CMCP session |
| D8 | Presentation: ordered preference list per context type, `screen` always last; main screen chosen **only among contexts presented as `screen`**; off-screen contexts are shown in addition; `textport` is the main text pane (not drawn twice); every context stays reachable. | CMCP session, user's principle D1 |
| D9 | The player's local screen menu switches only among the **allowed layouts of the active context** (context `layouts`, else type `layouts`, else its own); getting another console is the game pushing another context (verb `console.man`). | CMCP session |
| D10 | File sharing is **not part of CMCP**: optional extension, own GMCP package `CobraFiles`, negotiated separately, switchable per room/player/moment (`CobraFiles.State`). Spec only, nothing built. | user |
| D11 | gtf: v2 only (user, earlier). | user |

## 2. Resolved from the user's own words (as quoted by the SquatClient session)

**D12. SquatClient version policy.** The user said, in order: "i'm perfectly okay with us doing just v2, depending upon complexity of it is keeping v1 or not" / "Okay but i won't to be able to turn off full v1 support to ensure something is working right on v2 and not v1/v2 mix.." / "Yes, but if we declare and run both. I want an option in a world... to select protocol 1 or 2 .... i don't wan tot emulate both on one world..".
So: SquatClient has a per-world **CMCP version** setting (Default = 2, 2, or 1), **exactly one version per connection, never both**, so pure v2 can be verified; `SQUATCLIENT_CMCP_PROTO=1` only changes the default for worlds with no choice (a test aid). **Whether v1 stays in the product long-term is the user's later call**; v2-only is acceptable to them. Consequence: **the shared core keeps its v1 path and phase B (removing it) is ON HOLD** until the user says otherwise; gtf stays v2-only (D11).

**D13. Levels (the user, 2026-11-15):** "server should say.. don't take it further than level 1, 2, or 3". A context (and its definition type) carries `level` 1..3 (1 text, 2 widgets, 3 full console look), the MOST a client may draw; the client/player may cap lower (SquatClient's chip: Text only / Widgets / Full console); effective level = the lower of the two. Spec 20.14.9. The meaning of the three numbers is my reading of the chip, confirmed by the SquatClient session. The user chose **level 1 (text only) for the Spacedock Concourse screen**; ship screens are 3; the concourse guide pane is 2.

**D14. Rooms draw no screen (the user, 2026-11-15):** "don't use special layouts like that on regular rooms... just if its red alert or yellow alert.. have a hallowing/glowing yellow or red around the output area." A client draws NO screen for a ship room (ship.shiproom, ship.room, ship.dock, ship.away: any context whose type does not end in `.console`) unless the player turned a room-screens setting on (OFF by default, as in v1); a ship console always draws. With no screen the ship-wide alert still shows as a coloured edge/glow around the output area (spec 6.17.1; the core's UI.Ambience / Client.Ambient). A hit is still felt (a nudge or flash). This is a client choice; the game keeps sending level 3 and ambient true.

**Client decisions that are consistent with D1 (no objection):** SquatClient's status strip reads the always-subscribed package of an owned scope from the definition; the unskinned frame is used for any context whose scope is not `ship`; packs/themes/sound era are looked up in `Welcome.packs` + ship + scope-owner packs; the nav column is built from the allowed layouts of the active context; surfaces are announced as `["screen"]` only until panel/dock/float are drawn.

## 3. State by component

| Component | State | Owner |
|---|---|---|
| Spec (ch. 20, 21), vectors (`conformance/v2`, 252 checks), Python reference model, v2 schemas (`schemas/v2`) | written, validating, uncommitted | CMCP session |
| Testgame (Evennia): dual-serve, definition, concourse + briefing contexts, `Cobra.Layout`, world verbs | built and tested locally (129+ tests, live script 43 checks), uncommitted, **not deployed** | CMCP session |
| Shared core `cmcp/go` | v2 client API + server mode, off-screen surfaces/panes (`UI.Surfaces`, `UI.Panes`, `OmitTextport`) and the Go runner for all v2 vectors done, additive beside v1 (`Config.Protos`), green. **Next**: embed the new context `layouts` schema field and honour it in the allowed layouts. v1 path stays (D12) | core agent |
| gtf | gate/notices/definition cache done; v2 screens work against the testgame; **building** a screen-menu entry for pane contexts (its own way, per D1) | gtf agent |
| SquatClient (+ daemon) | first pass works end to end against the testgame (committed locally on branches `cmcp-v2-client`, `squatclient-v2-and-native`, not pushed); per-world CMCP version (D12); nav column from allowed layouts done; now panel/dock/float using the core panes API (announces `["screen"]` only until drawn) | SquatClient session |

## 4. Open work (not decided or not built)

- Testgame: `layouts` on `ship.console` contexts (the alternates v1's screen menu offered): **done and live on 127.0.0.1:4101**; schema field `layouts` added to `schemas/v2` (core embed pending).
- `cobra-core` shared definition and `extends` (spec 20.3.5): not implemented.
- Squatter handshake (CMCP-0.2.md 4.5): **built** in WaypointMU's CMCP core (waypointmu `cmcp`, wired in wpmu): `kind:"squatter"`, the union of the displays, `peers`, re-Hello on attach and detach, the expected display class with no display attached.
- Squatter wire (SWP) carry of CMCP v2 to peers that run their own CMCP client (the `cmcp` feature): designed (20.11), not built. WaypointMU does not need it: its host presents and its displays get widget trees.
- File sharing (`CobraFiles`): spec only.
- Deploy of the dual-serving testgame to nexus: waits for the user.

## 5. Proposed clarifications (CMCP client parity, 2026-12-02)

wpmu runs two CMCP 0.2 clients, its built-in Go client (the shared core `sdks/go`) and the cmcp-0.2 JavaScript extension (waypointmu-libs, a port of `tools/cmcp_ref2.py`), and now compares what each makes of the same recorded session field for field. Where the two read the same JSON differently and the text does not settle it, the extension was made to follow the Go core. Proposed wording, for the CMCP session to accept or change:

- **P1. A full snapshot with null members (CMCP-0.2.md 7.2, the table of the data rules).** "`full:true`: replace the document" does not say what a `null` member of `d` means. The Go core applies a full snapshot as a merge patch into nothing: null object members are dropped (recursively; members of arrays are left alone), and an object over the 4096-key cap is cut to its first 4096 keys in sorted order (10.3). The reference model kept the nulls, so `has(@Pkg:x)` and a renderer could tell an explicit null from an absent key. Proposal: "a full snapshot is a merge patch applied to an empty document: its null members are absent".
- **P2. Data of a package nobody holds any more (20.4.2, 7.2).** When a context leaves (`pop`, `set`, `clear`, or a `push` that replaces the same key) the Go core forgets the documents (and their `seq`/`desync` state) of its subscribed packages that no other context, explicit subscription or always-held rule still holds; the reference model kept them. Proposal: "a package whose holders drop to zero is forgotten; a later subscription starts from its full snapshot".
- **P3. `layout.cell.order` / `layout.gpu.order` (6.13).** "position among siblings in that class" does not say how siblings with and without an order interleave, or whether `0` is an order. The Go core: any number present is an order, `0` included; a sibling without one keeps its own index as its key; the sort is stable on that key. The extension had read `0` as absent (the damage screen's schematic column then sorted after the teams column). Proposal: state that rule.
- **P4. What "implements" means for a fallback (6.5).** The Go core tries a node's widget, then its `fallback` list, against the core widgets plus the optional widgets the client announced in `Cobra.Hello.widgets`; a client that could draw `scope` but did not announce it falls back. Proposal: "a client implements the core widgets and the optional widgets it announces in `Hello.widgets`".
- **P5. A layout pack announced with `inline: true` and a `url` (8, 10.2).** The Go client asks for an inline pack with `Cobra.Pack.Get` and takes the chunks; for `inline: false` it fetches `<origin><base>/blob/<sha256>` from the Welcome's assets without asking first. The extension had fetched the `url` in both cases. Proposal: say which a client uses when both are possible, and whether a client may fetch an announced non-inline pack without `Cobra.Pack.Get`.
- **P6. Verbs before the catalogue is whole (4.8).** No verb is offered before `Cobra.Welcome` (and every `Cobra.Commands` part) arrived; the extension had treated the empty catalogue as complete. Implied by 4.8; proposal: say "before the Welcome no verb is offered" explicitly.

## 6. Proposals for the next edition (0.3): the squatter's displays (2026-12-03)

Both are **proposals**, not part of 0.2 and not sent by any client yet. Both are additive (CMCP-0.2.md 12.2): a server that does not know them ignores them, and a client keeps sending everything 0.2 requires.

- **Q1. Per-display capability notes in `Hello.peers`.** Today a peer entry is `{id, kind, role, widgets}`, and the rest of the Hello is the union, so a game can see that *some* display can draw a GPU viewscreen but not whether the player's only GUI is a phone-sized one or whether every other display is an 80x24 terminal. Proposal: a peer entry MAY also carry
  `render` (`{kind, surfaces[]}`, that display's own), `audio` (`{play}`), `size` (`{cols, rows}` in cells, informational, rounded to tens), `reader` (true when a screen reader is in use) and `primary` (true for the display whose size the game is told). A game MAY use them to decide what to send (a large viewscreen only when a GUI is present, a text summary when a screen-reader display is attached). It MUST still accept the union as the contract: a display it did not plan for degrades by 11.4. The fields are hints for presentation, never for permissions or trust, like `input`. Privacy: nothing that identifies a person or a device (the `id` stays opaque; no names, addresses or device ids).
- **Q2. `Cobra.Peers`, a light "displays changed" notice.** A full re-Hello re-announces everything and makes the server answer with a full `Cobra.Welcome`, the command catalogue included, which is wasteful when a phone attaches and detaches every few minutes. Proposal: a server that lists `peers` in `Cobra.Welcome.features` accepts `Cobra.Peers {rev, peers[]}` (client to server, `rev` +1 per message on the connection, `peers` as in `Hello.peers` with Q1's notes) in state `ready`, with no answer. A squatter sends it instead of a re-Hello when **only** `peers` changed; when the union changes (a GPU display arrives, the last audio display leaves) it still sends a full `Cobra.Hello`. A server that did not list the feature never gets it (the squatter falls back to the re-Hello). Rate: at most one a second; a squatter coalesces bursts.

