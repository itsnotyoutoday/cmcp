# 9. Audio

Schemas: `sound.play.json`, `sound.stop.json`, `sound-pack.json`, `sound-recipe.json`, `era-map.json`.
Examples: `examples/messages/Sound.*`, `examples/recipes/*.json`, `examples/packs/fspace-sounds`, `examples/packs/fspace-klingon-sounds`, `examples/era-maps/*.json`, and the generated CC0 set in `assets/sounds/` (with `manifest.json`, converted to a compliant `assets/sounds/sound-pack.json` by `tools/build_sound_pack.py`).
Vectors: `conformance/sound-resolution.json`, `conformance/recipe-params.json`.

## 9.1 Model

The server never sends audio and never names a file. It sends **semantic events** ("a torpedo hit, damage 0.35"); the client decides what that sounds like. What a given event sounds like on a given ship comes from the ship's **sound map**, and from the player's own choices (mute, volume, era, local files). This gives per-ship and per-empire sound without a server-side asset pipeline and keeps players in control.

## 9.2 Sound events

Canonical event ids (lower-case, `^[a-z][a-z0-9_]{0,31}$`). Parameters are numbers 0..1 unless stated. `L` = normally looped (needs a `Sound.Stop`). Priority is the default 0..9 used when `Sound.Play` gives none; categories let the player mute groups.

| Event | Category | Pri | Params | Meaning |
|---|---|---|---|---|
| `red_alert` L | alert | 9 | | red alert klaxon (staged, 9.5) |
| `yellow_alert` L | alert | 7 | | yellow alert |
| `alert_off` | alert | 8 | | stand-down (also the `on_stop` of an alert) |
| `alert` | alert | 8 | `level` = `yellow`/`red` (string) | alert whose variant depends on level (9.5) |
| `proximity_warning` | alert | 8 | | collision/proximity |
| `phaser_fire` | weapon | 6 | `power`, `pan` | beam weapon fired |
| `phaser_hit` | impact | 6 | `damage` | beam hit |
| `torpedo_launch` | weapon | 6 | `count` | torpedo launched |
| `torpedo_travel` L | ambient | 3 | | torpedo in flight |
| `torpedo_hit` | impact | 8 | `damage` | torpedo impact |
| `shield_hit` | impact | 6 | `strength`, `facing` (string), `pan` | shield absorbs a hit |
| `shield_up`, `shield_down` | system | 7/8 | | shields raised/dropped |
| `hull_hit` | impact | 7 | `damage` | hull damage |
| `explosion` | impact | 8 | `size` | generic explosion |
| `ship_destroyed` | impact | 9 | `size` | ship destroyed |
| `warp_engage`, `warp_disengage` | system | 7 | | warp transitions |
| `impulse_loop` L, `warp_core_hum` L | ambient | 1 | `power` | engine beds (loop pitch follows `power`) |
| `tractor_engage`, `tractor_release`, `beam_shimmer` | system | 5 | | tractor beam |
| `hatch_open`, `hatch_close`, `docking_door` | system | 3-4 | | doors |
| `power_up`, `power_down` | system | 5 | | power transitions |
| `comm_beep`, `hail` | ui | 6 | | incoming comms |
| `lock_acquired`, `lock_lost` | ui | 6 | | targeting |
| `console_click`, `console_confirm`, `console_error`, `damage_control_assign` | ui | 2-4 | | UI feedback (played locally by clients; a server MAY also send them) |

Games may add events; clients play only events some map names. Unknown events are silent.

**Crew-game events.** The role-based game of chapter 18 adds 25 events (orders and requests, target designation, analysis, course, hails, treaties, announcements, objectives, casualties, intruders, bulkheads, the transporter, away teams, role handoff, AI crew); the table with categories, priorities and the existing sample each falls back to is in 18.10. The eight crew events the proof-of-concept server emits and twelve base events have synthesis recipes in `examples/recipes/` (listed in 18.10), so they are audible without audio files; the rest fall back to the generated samples.

## 9.3 `Sound.Play` and `Sound.Stop`

```json
{"key":"alert","event":"red_alert","loop":true,"volume":0.8,"priority":8}
{"event":"hull_hit","params":{"damage":0.35},"pan":-0.4}
{"key":"alert","fade_ms":300}                                  // Sound.Stop
```

| Field | Meaning |
|---|---|
| `event` or `sound` | an event id (resolved through the sound map, 9.4) or a sound id/file name of the active sound pack (at least one is required) |
| `params` | numbers/strings the recipe or the staging guards consume (9.5, 9.6) |
| `volume` | 0..1, multiplies the player's volume (default 1); `pan` −1..1; `priority` 0..9 (default per table); `loop`; `fade_ms` 0..10 000 |
| `key` | ≤ 32 chars: a handle. `Sound.Play` with a key that is already playing **replaces** that sound (this is how an alert escalates); `Sound.Stop {key}` / `{event}` / `{all:true}` stops with an optional fade and then plays the stage's `on_stop` sound if the map defines one |
| `pack` | optional: a sound pack id other than the ship's current one |

Rules: at most **16** simultaneous voices per client; when full the lowest priority (then oldest) is stopped, and an event below every playing voice's priority is dropped. A looped sound without a key is stopped by `Sound.Stop {event}`. A client MUST ignore `Sound.Play` when the player has audio off, and MUST NOT retain sounds across a ship change (16.3). Rate: a client MAY drop more than 20 `Sound.Play` per second.

### 9.3.1 The alert sound is ship-wide (normative)

While a ship is in **red** (or yellow) alert, **every player aboard hears it, in every room, context and console**, not only at a console: the server sends `Sound.Play {key:"alert", event:"red_alert", loop:true}` (or `event:"alert"` with `level`, 9.5) to every client aboard when the alert starts, replaces it on escalation (the same `key`), and ends it with `Sound.Stop {key:"alert"}` (the stage's `on_stop` is `alert_off`) when the alert is cleared. **Leaving the ship** (unboard, ship hop, epoch change, disconnect, 16.x) stops the alert sound locally at once, without waiting for a `Sound.Stop`; boarding a ship already in alert starts it (the server sends the `Sound.Play` to the arriving player). The visual side is 6.17.1.

## 9.4 Sound maps and sound packs (per ship)

A **sound pack** (`schemas/sound-pack.json`) is a manifest plus audio files:

```json
{"format":1,"id":"fspace-sounds","version":"1.0.0","license":"CC0-1.0",
 "files":{"red_alert.ogg":{"sha256":"…","size":41000,"format":"ogg","duration_ms":1600,"loop":true,"channels":1,"rate":44100,
                           "source":"generated","author":"cmcp sound tools","license":"CC0-1.0"}},
 "recipes":{"red_alert":{...}},
 "events":{"red_alert":[{"recipe":"red_alert"},{"sample":"red_alert.ogg"}]}}
```

- `events` maps an event id to a **preference-ordered list** of options. An option is `{recipe}`, `{sample}`, either of them guarded by `when {param, in[...]}`, or a staged option (9.5). The first option whose guard matches and whose asset the client can use wins; if none, the event is silent (or the bell, 9.9).
- **Each layout pack (each ship/empire) names its own sound pack** (`sound_pack` in the layout pack, or the `Console.ship.pack` it belongs to), so `red_alert` differs per ship: the Klingon-style ship's pack maps it to its own klaxon, the Federation-style one to another. A layout pack MAY also carry an inline `sounds` map (`schemas/sound-map.json`) that overrides the pack's `events`.
- Files are fetched on first use and cached (chapter 8). A client fetches only formats it can play, preferring Ogg Vorbis, then WAV.
- **Formats and limits**: Ogg Vorbis or PCM WAV; mono or stereo; 22 050 to 48 000 Hz; ≤ 2 MiB and ≤ 60 s per file; ≤ 16 MiB per sound pack counting only the files a client actually needs; ≤ 128 files; ≤ 64 recipes.

### 9.4.1 Provenance is part of the manifest

Every file entry records `source` (a URL, or `generated` for our own synthesis), `author` and `license` (an SPDX id such as `CC0-1.0` or `CC-BY-4.0`), optionally `license_url` and `attribution`. These fields are **required**, so the origin and licence of every distributed sample is auditable by tools and reviewers. Third-party samples from CC0 (or other properly licensed) collections are first-class citizens of a pack, provided the manifest says where they came from. A release or distributed pack MAY contain **only original or properly licensed (for example CC0) audio**. Anything else is not distributed (9.8).

## 9.5 Staged sounds

An option may describe a *sequence* instead of one sound:

```json
{"stages":[{"at_s":0,  "sample":"kl_klaxon_a.ogg","loop":true},
           {"at_s":45, "sample":"kl_klaxon_b.ogg","loop":true,"crossfade_ms":800},
           {"at_s":180,"recipe":"red_alert","loop":true,"gain":0.6,"crossfade_ms":1500}],
 "on_stop":{"sample":"kl_stand_down.ogg"}}
```

- `at_s` is the time in seconds since the `Sound.Play` was received at which the stage replaces the previous one (the first stage has `at_s` 0). A looped stage repeats until the next stage starts or the sound is stopped; a non-looped stage plays once and then falls silent until the next stage. `crossfade_ms` overlaps the old and the new stage. Maximum 8 stages.
- `on_stop`: played once when the sound is stopped by `Sound.Stop` (the stand-down chime after an alert).
- **Escalation by duration** is the `at_s` times above. **Escalation by level**: options guarded by a parameter, e.g. an `alert` event whose first option has `when {param:"level", in:["yellow"]}` and the second `in:["red"]`; the server escalates by sending a new `Sound.Play {event:"alert", key:"alert", params:{level:"red"}}`, which replaces the yellow one.
- A staged option whose assets are unusable is skipped like any option. A stage whose own asset is missing falls back for that stage as in 9.8 (vectors `staged-partly-local`, `staged-nothing-local`).

## 9.6 Sound recipes (synthesis as data)

When no sample is available, or the pack prefers it, a client with a synthesiser (Web Audio in SquatClient) renders a **recipe**: a JSON synth patch, no code. Schema `sound-recipe.json`; worked examples in `examples/recipes/` (`red_alert` (loopable), `phaser`, `torpedo_launch`, `torpedo_hit`, `shield_hit`, `hull_hit`, `explosion`, `comm_beep`).

```json
{"format":1,"id":"phaser","duration":0.7,
 "voices":[
  {"type":"osc","wave":"saw","freq":{"start":{"param":"power","map":[[0,900],[1,1400]],"default":1100},"end":260,"curve":"exp"},
   "amp":{"peak":0.35,"a":0.005,"d":0.1,"s":0.5,"r":0.25}},
  {"type":"noise","color":"white","filter":{"type":"bandpass","cutoff":{"start":3000,"end":800,"curve":"exp"},"q":4},"amp":{"peak":0.12,"a":0.002,"d":0.08,"s":0.3,"r":0.2}}],
 "master":{"pan":{"param":"pan","map":[[-1,-0.8],[1,0.8]],"default":0}},
 "vary":{"pitch_cents":[-40,40],"time_pct":[-8,8],"gain_db":[-2,0],"seed":"event"}}
```

| Element | Meaning |
|---|---|
| `duration` | seconds, 0.05..10; `loop: true` repeats seamlessly |
| `voices` | 1..8, either `osc` (`wave` sine/square/saw/triangle, `freq`) or `noise` (`color` white/pink/brown, `filter {type lowpass/highpass/bandpass, cutoff, q}`) |
| `freq`, `cutoff` | `{start, end?, curve: lin|exp, time?}`: a sweep from `start` to `end` over `time` seconds (default: the duration) |
| `amp` | ADSR envelope `{peak, a, d, s, r}`: attack, decay (seconds), sustain level (fraction of peak), release (seconds) |
| `lfo` | `{target: freq|amp|cutoff, rate, depth, wave}`: a modulator |
| `delay`, `pan`, `gain`, `detune_cents` | per voice |
| `master` | `{gain, pan}` for the whole sound |
| `vary` | random spread so repeats differ (below) |

### Values and parameters

Anywhere a number is expected, a **Value** may be used: a literal number, or `{"param":"damage","map":[[x0,y0],[x1,y1],…],"default":d}`: the output is the piecewise-linear interpolation of the named event parameter through the points (x strictly increasing, 2..16 points), **clamped** at both ends; if the parameter is missing or not a number the result is `default`, or the first point's y when no default is given (vectors in `recipe-params.json`). Parameters come from `Sound.Play.params`; `hull_hit {damage 0..1}` brightens and loudens the impact, `shield_hit {strength}` raises pitch and amplitude, an engine bed's `{power}` sets the loop pitch.

### Variation

`vary` ranges `[lo, hi]` for `pitch_cents`, `time_pct`, `gain_db` are drawn uniformly, in that fixed order, from a deterministic generator **mulberry32** seeded with `seed`: an integer, or `"event"` (the client's choice: any value that differs between plays, such as a per-event play counter mixed with a hash of the event id). Tests pass an integer seed. mulberry32:

```
state = seed (uint32)
next():  state = (state + 0x6D2B79F5) mod 2^32
         t = state
         t = imul(t xor (t >>> 15), t or 1)
         t = t xor (t + imul(t xor (t >>> 7), t or 61))
         return ((t xor (t >>> 14)) >>> 0) / 4294967296
```
(`imul` is 32-bit signed integer multiplication as in JavaScript's `Math.imul`.) The vector in `recipe-params.json` was produced by a port of this routine; implementations SHOULD check it against their own and report a mismatch.

Clients without Web Audio or any synthesiser ignore recipes and use the next option. Recipe limits and hostile-input rules are in chapter 10.

## 9.7 What the player controls

Per-category volume and mute (`alert`, `weapon`, `impact`, `system`, `ambient`, `ui`), a master volume, "sounds off", the era (9.8), and per-event overrides ("never play `console_click`"). `Sound.Play.volume` and `priority` are advisory to these settings. A client without audio hardware or with sound off simply ignores `Sound.*`; the server may skip sending them when `Hello.audio.play` is false.

## 9.8 Bring your own sounds (eras)

Players who want, for example, original-series or deep-space-station style sounds from recordings **they obtained themselves** can use them privately:

1. **Local sound folder.** Each client has a *user-level local sound folder*, never part of any pack: macOS `~/Library/Application Support/<Client>/sounds`, Windows `%AppData%\<Client>\sounds`, Linux `${XDG_DATA_HOME:-~/.local/share}/<client>/sounds`; configurable in the client's settings. Its files are user-supplied. They are **never uploaded, distributed, bundled into a pack or release, or referenced by the server** (the server names events, never files). By convention the folder is git-ignored; this repository ignores `sounds-local/` and `local-sounds/`.
2. **Era maps.** An *era map* (`schemas/era-map.json`, examples `examples/era-maps/{tos,tng,ds9,voy,klingon,romulan,ferengi}.json`) is a small JSON file mapping event ids to **relative file names** inside the local folder (`tng/red_alert.wav`), with `loop`, `volume`, staging (`stages`, `on_stop`) and variants (`files`). It contains **no audio**. Era maps ship with the clients and may ship inside CMCP packs; each names the conventional file names (`tng/red_alert.wav`, `tng/alert_off.wav`, `klingon/red_alert_a.wav` ...) so a player knows where to put their files. Allowed extensions `wav ogg mp3 flac`; paths are relative with `/` separators, no `..`, no leading `/` (the schema enforces this; a client also resolves the real path and refuses anything that escapes the folder, including through symbolic links).
   **A user's own map.** A client SHOULD load `<local sound folder>/era-maps/<era>.json` when it exists, **in preference to** its built-in era map of that name. Paths in such a user map are relative to the **local folder root**, with any sub-folder layout the player likes (`my-pack/ships/alert.flac`). Clients MUST NOT filter local files to Ogg and WAV only: the **60 s / 2 MiB / Ogg-WAV limits of 9.4 apply to distributed sound packs only**, not to the player's own files (a local file is still bounded by what the client can decode safely: it skips a file it cannot decode, and may refuse to load one above a generous safety cap such as 256 MiB).
   **Optional keys.** An era map may carry `unmapped` (an array of event ids the map deliberately leaves out, for example `torpedo_travel` and `tractor_release`, which 9.2 treats as core events but many eras have no recording for) and `confidence` (an object from event id to a number 0..1 saying how well the supplied file fits the event); both are informational, for tools and for a future settings screen, and a client ignores them when resolving.
   **The generic era `any`.** The era named **`any`** (`examples/era-maps/any.json`, names under `any/`) is the generic fallback: era-independent sounds the player drops in once. When the active era's map has no usable file for an event, a client SHOULD try the `any` map before falling to the pack (a sub-step of (a) in the order below).
3. **Resolution order, per event**: (a) a file named by the active era map that **exists** in the local folder (staged options resolve each stage on its own) → (b) the pack's sample (CC0/our own) → (c) the pack's synth recipe → (d) the terminal bell for clients that can ring it and for events marked `bell` (9.9) → (e) silence. Because it is decided per event, a **partly filled folder works**: missing files fall through to the pack. Vectors: `conformance/sound-resolution.json` (local wins, variants, partly filled, empty folder, no pack, bell, staged, guards).
   **Long beds and short loops.** Local files may be long background beds (up to about four minutes). A client SHOULD **stream** such files instead of decoding them whole. Looped beds whose ends have been faded SHOULD be **crossfaded** at the loop point (the stage's `crossfade_ms`). MP3 encoders add padding at the start and end that can click on **short loops**; prefer WAV or Ogg for short loops, and document that to players.
4. **Choosing the era.** The era is the player's explicit choice if set; otherwise the era of the theme in effect (6.6: the ship's suggested theme in `theme_mode` `ship`, the default; the player's own theme in `fixed`) maps to an era through the index (`examples/era-maps/index.json`: `tng→tng`, `ops→tng`, `tos→tos`, `klingon→klingon`, ...); otherwise the default era (`tng` in the reference). Vector set `era_selection`. A ship's `theme` can therefore suggest an era, and the player can always override it.
5. **Licensing statement.** Packs and releases distributed by the game, the clients and this specification contain **only original or properly licensed audio** (for example CC0), with the manifest recording source, author and licence per file (9.4.1). Audio from third-party productions that a player supplies stays on that player's machine, is not shared, is not referenced by name by the server, and is the player's own responsibility. The specification ships era maps as *names only*.

## 9.9 Fallback when a client cannot play

A client that cannot play audio (gtf in a terminal, a headless client) ignores `Sound.*`, except that a terminal client MAY ring the terminal bell (`BEL`, 0x07) for events with the `bell` flag: `red_alert`, `yellow_alert`, `proximity_warning`, `comm_beep`, `hail`, and only if the player enabled the bell. Otherwise it is silent. Never print `Sound.*` into the text stream.

## 9.10 Reserved extension: remote jailed Lua (FUTURE, out of scope for v1)

Version 1 **downloads no code**. A later version MAY allow a pack to ship Lua to run in a sandbox for custom widgets or themes. The rules such an extension MUST obey are fixed now so v1 does not box it in:

- no `io`, `os`, `debug`, `package`, `load`, `dofile`, `loadfile`, `require` of anything but the pack's own modules; no `setmetatable` on globals, no `collectgarbage` control;
- confined to its own session: no access to other sessions, settings, files, the clipboard, the real input bar or the text pane's contents; it can draw into its widget area, read **subscribed** data, and request **listed commands** through the same `Cobra.Cmd` path (arguments validated by the same specs);
- budgets: CPU time per frame and per second, a memory cap, a per-second message cap; exceeding a budget stops the script for that session and shows a notice;
- **no arbitrary shaders**: GLSL is code that runs on the GPU and can hang it; shaders stay in the client or as named, reviewed effects selected by parameter;
- explicit player consent per pack hash (chapter 8.8), signature or TOFU rules, a visible "remote interface" indicator, and a global switch to refuse all remote code.

Nothing in v1 depends on it: every v1 screen is data. `Hello` will advertise `"features":["lua1"]` when a client supports it; v1 servers MUST NOT send Lua.
