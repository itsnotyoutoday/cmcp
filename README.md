# CMCP — CobraMUSH Client Protocol (draft 1)

An out-of-band protocol carried **inside GMCP** that lets a MU* server drive real interfaces (consoles, gauges, radar, a viewscreen with turning ships, damage-control screens, sounds) while the game stays a text game. Any telnet or GMCP client that does not declare CMCP just plays text and never receives a CMCP message.

Scope: the **server** (the Evennia proof of concept, later CobraMUSH) and two clients — **gtf** (a terminal of 24-bit UTF-8 cells) and **SquatClient** (WebGL). Voice is a reserved, planned extension (chapter 17).

## The three planes
1. **Layout and art packs** — static, versioned, hashed, cached; screens as JSON widget trees, vector sprites (the same format gtf's rasteriser and SquatClient's canvas draw), sound maps.
2. **Console control** — `Cobra.Console`: which ship and console are active, which screen to show, what to subscribe to.
3. **Live data** — `Space.*` subscriptions: snapshot, then merge-patch deltas with per-package sequence numbers; `Cobra.Cmd`/`Cobra.Reply` for clicks; `Sound.*` for audio events.

## Reading order
| Chapter | |
|---|---|
| [00 Overview](spec/00-overview.md) | goals, terms, architecture |
| [01 Layers and framing](spec/01-layers-and-framing.md) | telnet, TTYPE, how GMCP is on, the frame, the gate, state machine |
| [02 Handshake and the squatter model](spec/02-handshake-and-peers.md) | Server/Hello/Welcome, required vs negotiated, peers |
| [03 The three planes](spec/03-planes.md) | console control, data envelope, sequence rules, subscriptions |
| [04 Commands](spec/04-commands.md) | Cmd/Reply, processing order, error codes, the catalogue |
| [05 Package catalogue](spec/05-package-catalogue.md) | the data documents, from the real game |
| [06 Layout packs](spec/06-layout-packs.md) | widgets, expression language, actions, themes |
| [07 Art](spec/07-art.md) | sprite format shared with gtf's rasteriser, views, viewscreen scenes, the SVG converter |
| [08 Delivery and hosting](spec/08-delivery-and-hosting.md) | inline chunks, static HTTPS, `cmcp-host`, consent, signatures |
| [09 Audio](spec/09-audio.md) | events, staged sounds, recipes, era maps, bring-your-own sounds |
| [10 Security](spec/10-security.md) | threat model, limits |
| [11 Evolution](spec/11-evolution.md) | additive rules, versions, reservations |
| [12 Implementation guides](spec/12-implementation-guides.md) | Evennia, CobraMUSH, the shared Go core, gtf, SquatClient |
| [13 Evennia PoC brief](spec/13-evennia-poc-brief.md) | the mini space game |
| [14 Work breakdown and acceptance](spec/14-work-breakdown-and-acceptance.md) | workstreams, scenarios E1–E17 |
| [15 Open questions](spec/15-open-questions.md) | what is undecided and what could not be verified |
| [16 Ships, boarding, AI mode](spec/16-ships-boarding-ai.md) | epochs, per-ship packs, AI takeover |
| [17 Voice (planned)](spec/17-voice-reserved.md) | reserved |
| [19 Theme packs](spec/19-theme-packs.md) | a look as data: palette, frames, widget skins, motion, effects, arrangement, the `cell` rendition, selection and fallback |
| [18 A role-based cooperative starship game](spec/18-role-based-game.md) | roles, consoles, ~100 verbs, crew packages, rooms and contexts, the Transporter Room, AI crew |

## Machine-readable parts
- `schemas/` — JSON Schema 2020-12 for every message, data document, pack, sprite, recipe, sound pack, era map, hosting index; `index.json` maps package → schema; `widgets.catalogue.json` is the widget vocabulary (with the `core` flag).
- `examples/` — one valid example per package, wire transcripts, the reference layout pack and sprite, recipes, sound packs, era maps (names only, no audio).
- `conformance/` — byte-exact frames, malformed input, handshake traces, sequence/resync and multi-ship scenarios, expression vectors, raster/half-block, sprite parity (measured with gtf's rasteriser), view selection and projection, recipe parameter mapping, sound resolution, hosting faults.
- `assets/sounds/` — generated CC0 sound set and manifest; `tools/build_sound_pack.py` turns it into a compliant sound pack.

## Tools
```
pip install jsonschema referencing          # once
python3 tools/validate.py                   # validates schemas, examples, packs, expressions, every conformance file
python3 tools/build_schemas.py              # regenerates schemas/ (committed)
python3 tools/gen_examples.py && python3 tools/gen_conformance.py     # regenerate examples/ and conformance/
python3 tools/gen_ch18.py                    # regenerates spec/18-role-based-game.md from tools/crew_game.py and tools/crew_screens.py
python3 tools/gen_themes.py                  # regenerates examples/themes/ (the seven reference theme packs)
python3 tools/build_sound_pack.py           # assets/sounds/manifest.json -> sound-pack.json
```
`tools/cmcp_ref.py` is a small reference of the tricky rules (framing, merge patch, sequence tracking, expression language, recipe values, sound resolution, view selection). It is **not** an implementation: where it and the specification disagree, the specification wins.

## Licence of third-party audio
Distributed packs contain only original or properly licensed (for example CC0) audio, with source, author and licence recorded per file. Audio a player supplies privately stays on that player's machine and is never part of this repository.
