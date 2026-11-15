# 10. Security and abuse model

## 10.1 Threats considered

| Threat | Example |
|---|---|
| A **hostile or compromised game server** | sends oversize or malformed messages; announces an evil pack origin (including an `http://` or loopback origin, to make the client contact other machines or the player's own services); serves a pack with a deceptive UI; floods commands or sounds |
| A **hostile network** | tampers with downloads; substitutes files |
| A **hostile pack** | expression bombs, huge sprites, recipes that burn the CPU, UI that imitates the real input bar |
| A **hostile peer or script** on a squatter | sends commands it should not |
| A **confused client** | acts on stale data after a ship change |
| **Privacy leaks** | the client contacts third parties; the server learns local files |

Non-threats in v1: the player's own machine and the player's own scripts (they are trusted), a malicious *player* of the game (the server must protect itself; chapter 4.3 gives the order of checks).

## 10.2 Rules

1. **Gating.** No CMCP traffic before the client declared it (1.5). Stock clients are untouched.
2. **No remote code in v1.** Packs, sprites, recipes, era maps and expressions are data in total languages; no script, no shader, no plugin is ever downloaded or executed (9.10 states the future rules).
3. **Validate before use, reject whole.** A pack is verified (SHA-256), then schema-validated, then every expression parsed (6.8), every path checked (7.3), every limit checked (7.7), before any part of it is used. Any failure rejects the **whole** pack (no partial use).
4. **Origin pinning.** Pack and sound fetches go only to the origin announced in `Welcome.assets`, and only if its host is the game host or one the player allowed (8.4). HTTPS only; certificate validation normal; no cross-origin redirects; no third-party fetches, ever. The **only** exceptions are developer flags that are **off by default and never enabled in release builds**: `dev_allow_loopback_http` (an `http://` origin, only for a loopback host *and* a loopback game connection *and* the origin announced in this Welcome; hash, size, timeout, redirect and consent rules unchanged: plain HTTP is integrity-safe because content is addressed by hash, and confidentiality is irrelevant on loopback; threat note: a remote game announcing `http://127.0.0.1:...` is refused because the game connection itself is not loopback, so a developer's client cannot be pointed at local services) and `dev_trust_loopback_selfsigned` (a self-signed certificate on a loopback host). Non-loopback `http://` is refused always (`conformance/origin.json`). Nothing in a pack, sprite, recipe or message causes the client to contact any other host.
5. **Hashes, not trust.** Content-addressed storage; every byte used was verified against the announced hash; signatures are optional and only reduce prompts, never replace the hash check.
6. **Consent.** The setting `pack_consent` is `always` (default: packs from the game's own origin are accepted automatically, every other check unchanged), `ask` (prompt on first use, 8.8) or `never` (built-ins only). This is safe to default because a pack is data only (nothing executable in v1) and still hash-verified, size-capped, origin-pinned and schema/limits-validated; a failed check is never offered or applied. A major bump or changed key under `always` prints one notice line.
7. **The real text pane and input bar are inviolable, and the text comes first** (6.13.1: textport about 35% of the height or 50% of the width by default (`balanced`), player setting `textport_default`, prominent animated LOG toggle, screen-off toggle). Every screen contains exactly one `textport` which the client places; no widget, sprite, glow or animation may cover, clip or obscure it, or the real input bar, and nothing a pack draws may imitate them (a drawn "input box" is not allowed to accept typing: only the real input bar does). Widgets cannot read keystrokes, the clipboard, or the input bar's contents, cannot take focus from the input bar except by player action, cannot navigate, open windows or links, or make network requests.
8. **Commands are verbs, not text.** A pack can only trigger verbs the server listed, with arguments that satisfy the specs; the client validates, the server re-validates (4.3). A pack cannot send raw text, cannot run client commands, and cannot reach squatter functions. Mutating commands are echoed to the player (4.5).
9. **Rate limits** (also in the sections that define the messages): see 10.4.
10. **Stale data is dropped.** Ship/epoch checks (3.2.1) make a click or a message from a previous ship harmless.
11. **Failure is quiet.** On any failed download, bad pack, bad message or resource limit the client drops the offending item, logs it, keeps the session running as plain text (or with the built-in screens), and does not alarm the player unless a prompt is the only way to proceed.

## 10.3 Hostile-content handling

| Item | Defence |
|---|---|
| JSON | depth ≤ 32; numbers must be finite; duplicate keys: last wins; strings ≤ 64 KiB; reject NaN/Infinity (not JSON anyway) |
| Frames | 1.4: size limits, IAC rules, UTF-8 validity |
| Package names | regex of 1.4; at most 256 distinct package names tracked per connection |
| Maps keyed by id | at most 4096 keys per document (contacts) — excess keys dropped with a log; `Resync` if the delta cannot be applied |
| Strings shown | control characters and ANSI/OSC escapes stripped from every server string shown in the UI (names, hints); never interpreted as markup or HTML |
| Expressions | parsed at load; depth ≤ 16, length ≤ 512; total, side-effect free; at most 4096 node evaluations per frame per screen (over the budget: the frame keeps the previous values and a counter is logged) |
| Paths and sprites | grammar 7.3; ≤ 64 layers, ≤ 4096 chars; flattening capped at 4096 segments per path; raster ≤ 256×256; decompression bomb impossible (run lengths verified against `w*h`, 7.4) |
| Theme packs | ≤ 256 KiB, ≤ 256 shapes, ≤ 512 points per polygon, paths ≤ 8 KiB, closed sets for motion and effects, no code and no font or image data; a bad pack falls back to the built-in theme and never hides the textport (19.10). The jailed remote-Lua tier stays reserved (19.1) |
| Layout | node count ≤ 512 per screen, depth ≤ 32, `children` cycles impossible in a tree; a screen over the limits is rejected |
| Recipes | ≤ 8 KiB per recipe; ≤ 8 voices; duration ≤ 10 s; `map` ≤ 16 points; all numbers finite and within hard ranges: frequency 10..20 000 Hz, `q` 0.1..30, LFO rate 0.01..100 Hz, gain ≤ 1 per voice and ≤ 1 master (clamp, never exceed); ADSR times ≥ 0 and ≤ duration; at most 32 voices playing in total across all recipes; a recipe that violates any range is rejected whole; loud peaks are limited by the client's master limiter |
| Sounds | ≤ 16 voices; ≤ 2 MiB / 60 s per file; decoders must not be pointed at files that fail the hash; `Sound.Play` flood: more than 20/s dropped |
| Subscriptions | ≤ `limits.max_subs` (default 24); a packages list from `Hello.packs.cache` ≤ 16 entries |
| Local sound folder | path validation 9.8.2; real path inside the folder (symlinks resolved); size ≤ 2 MiB, duration ≤ 60 s, decode errors skip the file; never executed, never uploaded |
| Pack cache | 256 MiB cap, per-host keys, hash re-checked on load from disk |

## 10.4 Limits summary

| Limit | Value |
|---|---|
| GMCP body | default 16 384, 4 096..1 048 576 negotiated |
| Commands | server verbs' `rate_per_s`; total `limits.cmd_rate_per_s` (default 10/s); continuous verbs ≤ 10/s |
| Resync | ≤ 1 per second per package (`limits.max_resync_per_s`) |
| Subscriptions | ≤ 24 packages (default), `rate_ms` ≥ 100 |
| Inline packs | ≤ 128 KiB, one transfer at a time, ≤ 1 chunk per 50 ms |
| HTTPS | 10 s idle, 60 s total (pack) / 120 s (sound), ≤ 4 concurrent, retries 2 |
| Packs | layout 1 MiB; sound file 2 MiB; sound pack ≤ 16 MiB of needed files |
| Cache | 256 MiB |
| Malformed frames | > 20 in 10 s → `Bye{protocol_error}` allowed |

## 10.5 Squatter specifics

The squatter MUST: rewrite command ids (2.7); apply each peer's role (viewer: no commands); refuse commands while `readonly`; forward only catalogue verbs; apply `squatter_restrict` unchanged for everything else it already governs; keep one cache per game connection, not shared with other connections; never expose a peer's CMCP traffic to another peer except the data the game sent to all. A peer MUST treat a squatter as an untrusted server for the purposes of this chapter unless the player owns it.

## 10.6 Privacy

- The client contacts only the game host and its announced origin (when it is the game host or allowed).
- `Hello` reveals the client name and version, render kind, widget versions, themes and audio ability, and the pack cache (ids, versions, hashes of up to 16 packs). It reveals nothing about the local sound folder, the file system, or other games.
- Pack and sound caches are per game host.
- No telemetry is part of CMCP. A client MAY log locally.
- Local sound files and era choices are never sent to the server; the server cannot ask for them.

## 10.7 Safe defaults

New installs: `pack_consent` **`always`** (the game's own packs are accepted automatically and verified; `ask` and `never` are the opt-outs); `theme_mode` **`ship`** (suggested themes are followed; a player who prefers one look sets `fixed`; a suggested theme pack is fetched under the `pack_consent` setting); sounds **on** at moderate volume with the `ui` category lowest; terminal bell **off**; local sound folder **empty** and era **tng**; no outbound fetch from anywhere except the announced origin; the developer flags `dev_allow_loopback_http`, `dev_trust_loopback_selfsigned` and `dev_force_theme_download` (prefer a downloaded theme pack over the embedded copy whatever its version, 19.10) **off** (and absent from release builds).
