# 8. Pack delivery, versioning and hosting

Schemas: `cobra.pack.*.json`, `cmcp-index.json`, `common.json#/$defs/packref`, `sound-pack.json`. Vectors: `conformance/faults.json`.
A **pack** is any content-addressed bundle the server tells the client about: a layout pack (JSON), a sound pack manifest (JSON), and the audio files it names.

## 8.1 Announcing packs

`Cobra.Welcome.packs` (and `Cobra.Console.ship.packs` for ship-specific ones) list **pack entries**:

```json
{"id":"fspace-std","kind":"layout","version":"1.0.0","sha256":"fa25…3d98","size":11634,"inline":true,
 "url":"https://game.example:4443/cmcp/v1/blob/fa25…3d98","sig":{"alg":"ed25519","key":"<b64>","sig":"<b64>"},"needs":{"proto":1}}
```

- **Identity** is `(id, version, sha256)`; the file is the exact bytes whose SHA-256 is `sha256` (lower-case hex). `size` is its byte length. A different hash is a different pack, whatever the version says.
- `kind`: `layout`, `sounds` (a sound pack manifest), `art`, `theme` (a theme pack, chapter 19: fetched only when the theme is selected).
- **Theme renditions (19.1).** A `theme` entry is ONE announcement (`id`, `version`) and may carry `renditions: {"gpu": {sha256, size, inline|url, sig?}, "cell": {...}}` instead of (or besides) the top-level `sha256`/`size` of the combined file. The client fetches **only the rendition for its `Hello.render.kind`** and ignores the other; each rendition is a self-contained theme pack of that class, verified and cached on its own (cache key host + sha256 + id; 8.7). Without `renditions` the combined file is fetched and the client extracts its part. A peer set of both classes fetches both.

| Kind | Cap per file | Inline allowed | Notes |
|---|---|---|---|
| `layout` | 1 MiB | ≤ 64 KiB | one file |
| `sounds` | manifest 256 KiB; sound file 2 MiB; whole pack 16 MiB | manifest only | files by hash |
| `art` | 1 MiB | ≤ 64 KiB | |
| `theme` | gpu rendition 256 KiB, cell rendition 64 KiB, combined 320 KiB | each file ≤ 64 KiB | one packref, one file per render class (19.1) |
- `inline: true` means the server will send it over CMCP if asked (8.3). `url` (optional) is where to fetch it over HTTPS (8.4). At least one of the two MUST be present.
- A client compares each entry with its cache **by sha256** (8.7). If it has the exact hash it does nothing; otherwise it fetches **when it needs it**. The client's `Hello.packs.cache` tells the server what it has.
- **Lazy fetching.** `Welcome.packs` lists **all** the packs the game offers (every empire, every ship), but the client decides **when** to fetch. A client SHOULD fetch only the layout packs its **current ship and screen name** (the pack of `Cobra.Console.ship.pack`, the pack of the screen it is about to show, the packs of the contexts on its stack) and **defer the others** until a ship change or screen needs them. This avoids downloading, say, eight 300 KB packs on connect. Sound packs and files are likewise fetched on first use (9.4). The built-in `std.*` screens cover the time before a pack arrives (16.6).

## 8.2 Which mechanism

| Size | Mechanism | Needs a web server? |
|---|---|---|
| ≤ 128 KiB (SHOULD be ≤ 64 KiB) | **inline chunks** over CMCP | no |
| larger packs, all sound files | **static content-addressed HTTPS files** | a static file server |
| per-player entitlements, signed expiring URLs, packs assembled on demand | **dynamic service** (optional later extension, 8.5) | a dynamic server (e.g. FastCGI behind nginx/Caddy) |

A game needs no dynamic server. A game with only small packs needs no web server at all.

## 8.3 Inline chunked transfer

```
Client → Cobra.Pack.Get   {"id":"fspace-std","version":"1.0.0","sha256":"fa25…"}
Server → Cobra.Pack.Data  {"id":...,"version":...,"sha256":...,"part":1,"parts":3,"data":"<base64>"}   × parts
(client may send Cobra.Pack.Cancel {id, sha256}; server may send Cobra.Pack.Fail {id, sha256, err})
```

- Each chunk carries at most 12 288 raw bytes (≤ 16 384 base64 characters), so a chunk fits the default body limit; both sides respect the negotiated `max` (use smaller chunks when it is smaller than 16 384).
- `parts` is constant for a transfer and ≤ 64. The server paces itself to at most one chunk per 50 ms and runs at most one inline transfer per connection at a time (`busy` if another is running).
- The client concatenates decoded parts in order, and when the last part arrives **verifies the SHA-256 and the size** before touching the content (vector `inline-hash-mismatch`). A missing part for 30 seconds, a duplicate part with different data, or `part > parts` ends the transfer: send `Cobra.Pack.Cancel`, discard the bytes (vector `inline-missing-part`).
- `Cobra.Pack.Fail.err`: `not_found` (no such pack), `too_large`, `busy`, `internal`.

## 8.4 Static content-addressed HTTPS

**Contract.** Given an origin `O` and base path `B` (default `/cmcp/v1`, announced as `Welcome.assets.{origin,base}`):

| URL | Content | Headers |
|---|---|---|
| `O B/blob/<sha256>` | the exact bytes of the pack or sound file whose SHA-256 is `<sha256>` (lower-case hex, 64 chars) | `Content-Type` per kind (`application/json`, `audio/ogg`, `audio/wav`), `Content-Length`, `ETag: "sha256-<sha256>"`, `Cache-Control: public, max-age=31536000, immutable` |
| `O B/index.json` | optional listing (`schemas/cmcp-index.json`): `{format:1, game, generated, packs:[packref], sounds:[packref]}` | `ETag`, `Cache-Control: no-cache` (clients revalidate) |

- The URL contains the hash, so the content never changes; `immutable` caching is correct and the client's own cache is keyed the same way. A server publishing a new version publishes a new blob and a new Welcome/index entry; old blobs MAY stay.
- `Welcome.packs` carries the same information as the index, so **the index is optional**: a client MUST work without it and MUST NOT fetch it unless it wants a listing for tooling.
- Sound files are listed inside the sound pack manifest by file name with their own `sha256` and fetched from `O B/blob/<sha256>` like packs.
- `url` in a pack entry, when present, MUST be exactly `O B/blob/<sha256>`; a client MAY ignore it and derive the URL. A client MUST NOT follow a `url` on another origin.

**Fetching (client).**
1. Only the client's **native side** (Go in SquatClient and gtf) makes the request, never the web view. The verified bytes are handed to the UI; the web view needs no network permission for packs.
2. Origin rule: the origin must be the one announced in **this connection's** `Welcome.assets`, it must be `https://`, and its host must equal the host the player connected to, or be an origin the player explicitly allowed for this game. Otherwise no fetch (vectors `wrong-origin-announce`, `https-other-host-refused`). Redirects: only same-origin (same scheme, host and port), at most 2; any other redirect fails the fetch (vectors `wrong-origin-redirect`, `different-origin-refused`).
   **Developer exception: loopback HTTP.** A developer flag, **`dev_allow_loopback_http`** (**off by default, never enabled in release builds**, named so it is unmistakable in settings and logs), may let a client accept an **`http://`** assets origin, and **only** when (a) the origin's host is a **loopback address** (`localhost`, any `127.0.0.0/8` address, `::1`, or a name whose every resolved address is loopback), **and** (b) the **game connection's own host is loopback too** (so a remote game cannot make a developer's client contact local services), **and** (c) the origin is exactly the one announced in this connection's Welcome. Hash verification, size caps, timeouts, the same-origin redirect rule and consent apply **in full**: content-addressed hashes make plain HTTP integrity-safe, and confidentiality is irrelevant on loopback. Any non-loopback `http://` origin stays **refused**, with or without the flag (vectors `http-origin-refused`, `http-non-loopback-refused-with-flag`, `remote-game-announcing-loopback`), and loopback `http://` is refused without the flag (`loopback-http-needs-the-flag`). All cases are in `conformance/origin.json`.
3. Limits: 10 s without receiving a byte, 60 s total for a pack, 120 s for a sound file, response size ≤ announced `size` (stop at `size+1` bytes → failure, vector `size-mismatch`), per-kind caps (layout pack 1 MiB, sound file 2 MiB, whole sound pack 16 MiB, vector `too-large`), at most 4 concurrent fetches, 2 retries on 5xx with 2 s and 8 s back-off, no retry on 404 (vectors `slow`, `http-500`, `not-found`, `truncated`).
4. TLS must validate normally. A developer flag (`dev_trust_loopback_selfsigned`, off by default, never in release builds) may trust a self-signed certificate **for loopback hosts only** (vector `invalid-tls`).
5. **Verify before use**: SHA-256 over the bytes must equal `sha256` (vector `wrong-hash`), then parse and validate against the schema (vector `bad-pack-json`); only then store in the cache and hand over. A failure at any step discards the bytes, keeps any previously cached good version active, and lets the session continue (`fallback_builtin` until a good pack exists).

## 8.5 Optional dynamic service

A game MAY run a dynamic service for per-player entitlements, signed expiring URLs, or packs assembled on demand (for example per ship). **It MUST honour exactly the contract of 8.4**: the URL a client finally fetches is `O B/blob/<sha256>` (optionally with `?exp=<unix>&sig=<b64url>` appended), the bytes hash to that `sha256`, the same headers apply, and the client verifies the hash like any other blob. Extra endpoints (names are a convention, not required by v1):

| Endpoint | Purpose |
|---|---|
| `GET O B/entitlements` (authenticated by a token in `Cobra.Welcome.assets.token`, a later extension) | list of pack entries the player may fetch |
| `GET O B/sign/<sha256>` | a fresh `url` with `exp` and `sig` |

A signed URL past its `exp` answers 403; the client MAY request a fresh one once, then behaves as for any failed download (vector `expired-url`). Nothing here changes the wire protocol: `Welcome.packs[].url` simply carries the signed form.

## 8.6 The dev tool `cmcp-host`

The same URL and caching contract is served by a development tool, `cmcp-host`, so a client can be tested against "production-like" hosting on one machine. It is **specified here and built later**.

**Modes** (identical URLs and headers in both):
- `--mode static`: plain HTTPS static server for a directory of packs and sounds.
- `--mode fcgi`: a FastCGI application (Go `net/http/fcgi`) listening on a socket, to sit behind nginx or Caddy; the front server terminates TLS, the app answers the same paths. The tool prints a ready-made nginx and Caddy snippet.
- Local TLS with a self-signed certificate it generates (`--tls auto`, prints the fingerprint and a PEM for clients' dev trust); `--listen`, `--origin` options.

**Must do:**
1. Ingest a directory (`--root`) of `*.json` packs, sound pack manifests, and audio files; compute SHA-256 of each; publish each at `B/blob/<sha256>` with the headers of 8.4 (`ETag`, `immutable`, correct `Content-Type`); honour `If-None-Match` (304).
2. Generate `B/index.json` (and a `Welcome.packs`-shaped JSON file on request) from what it ingested; recompute on file change (`--watch`).
3. Serve over HTTPS and (dev only) HTTP on loopback (a client accepts that only under `dev_allow_loopback_http`, 8.4); support HTTP range requests for large sound files.
4. Optional dynamic endpoints (8.5): `entitlements` and `sign` with an HMAC key from `--sign-key`, expiry from `--sign-ttl`.
5. **Fault injection** (per path or global; random or fixed): `slow` (first byte delay, bytes per second), `truncated` (close after N%), `size_mismatch`, `wrong_hash` (serve altered bytes), `wrong_origin` (announce or redirect to another origin), `expired_url` (403 on exp), `http_5xx`, `http_404`, `too_large`, `invalid_tls` (serve a different certificate), `bad_pack` (right hash, invalid content), `bad_recipe`, `inline_chunks` and `inline_hash` (for an inline-pack mode that speaks the CMCP side).
6. Log every request (path, status, bytes, faults applied) as JSON lines so a test can assert what the client did.

**Conformance cases** (`conformance/faults.json`): each fault names what the client must do, drawn from the actions `drop_download`, `keep_cached`, `keep_playing`, `no_consent_prompt`, `log_only`, `fallback_builtin`. A client passes when, for every case, it ends up with the previous good pack (or the built-in screens/sounds) active, the session unaffected, and no prompt shown for unverified content.

## 8.7 The cache

- Key: `(game host, sha256)` → verified bytes plus metadata `(id, version, kind, fetched)`. Different games never share entries (privacy: a game cannot learn which packs another game uses); identical hashes under different hosts are stored twice.
- Size cap 256 MiB per client; least-recently-used eviction of packs not currently referenced; a pack referenced by the current ship is never evicted.
- A client reports its cache in `Hello.packs.cache` (id, version, sha256 of up to 16 most recent).

## 8.7.1 Progress is shown in the notice line

A client shows every transfer in the **notice line** (6.16): *Downloading <name> pack...* with a percent when `size` is known (the bytes received over the announced size), replaced in place by *Downloaded <name> pack* (lingers 5.5 s) or, on a failed check, *Could not download <name>: <reason>, using built-in* (lingers 8 s and is logged). Inline chunk transfers (8.3) and HTTPS fetches (8.4) alike.

## 8.8 Consent, signatures and updates

- **The setting `pack_consent`: `always` (DEFAULT) | `ask` | `never`**, for every kind of pack (layout, theme, sound):
  - **`always`**: a pack announced by the game's **own origin** (the `Welcome.assets` origin, 8.4) is accepted **automatically**, with no prompt. Nothing else is relaxed: the pack is still **origin-pinned, SHA-256 verified, size-capped, schema- and limits-validated, data only and cached per host + hash**; the developer flags and every other check are unchanged, and a pack that fails any check is never applied. A **major version bump** or a **changed signing key** from the same game also applies, but the client prints **one notice line** (6.16): `Accepted interface pack <id> <version> from <host>`.
  - **`ask`**: the client asks the player once ("This game wants to use its interface 'fspace-std' 1.0.0 from game.example. Allow?"), remembered per `(game, pack id, version, key)` as the rules below say; a valid signature from a pinned official key and a same-key minor update still apply silently, a major bump, a new key or new `needs.widgets` prompt again.
  - **`never`**: every announced pack is refused and the built-in screens, themes and sounds are used; no prompt.
  Built-in `std.*` screens never need consent. A pack that fails the checks is never offered for consent or applied, under any setting (vector `no_consent_prompt`). Vectors `conformance/consent.json`.
  *Trade-off (owner decision).* The prompt before first use annoys more than it protects in v1, because a pack is **data only**: JSON that can draw, animate and arrange, with **nothing executable** (chapter 10), fetched from the origin the game itself announced and verified by hash. A player who prefers to be asked sets `ask`; a player who wants no remote interfaces at all sets `never`. When a later edition adds a scripted tier (11), it is a separate pack kind and will have its own consent (it will not ride on `always`).
- **Signature (optional in v1)**: `sig {alg:"ed25519", key, sig}` where `sig` is the Ed25519 signature over the 32 raw bytes of the pack's SHA-256 digest and `key` is the signer's public key. **Official packs** are signed with keys pinned in the client (a list shipped with the client, keyed by key id); a valid signature from a pinned key lets the client skip the prompt for that pack. Other signers: **TOFU** — the client records the first key seen per `(game host, pack id)` and prompts if it ever changes; an unsigned pack is allowed and, under `ask`, always prompts at first use.
- **Auto-update**: when a new entry has the same `id`, the same signing key (or the same unsigned status with prior consent), the same major version, and `needs` that the client satisfies, it is installed silently once verified. Under `ask`, a new major version, a new key, or a new `needs.widgets` prompts again; under `always` they apply and the major bump or key change prints the notice line.
- **Rollback**: the client keeps the previous version. If the new pack fails validation, or the screen raises 3 evaluation errors within a minute, it reverts to the previous version (or the built-in screens) for the rest of the session and logs why.
- **Offline or failed fetch**: use the cached version of the pack with that `id` if any (even if older than announced), else the built-in `std.*` screens; the session works either way.

## 8.9 Hosting recipes

**Evennia proof of concept.** Evennia's web server serves files collected under `/static/` (`STATIC_URL`); the dev game has `WEBSERVER_ENABLED = False` by default (`testgame/server/conf/settings.py`), the web server is plain HTTP, and `web/static/` is the folder for custom static files (`server/.static/` is the collected copy). Put the ingested blobs at `testgame/web/static/cmcp/v1/blob/<sha256>` and the index at `testgame/web/static/cmcp/v1/index.json`, and announce `assets.base = "/static/cmcp/v1"`. A conforming production origin is HTTPS: terminate TLS with `cmcp-host` or a reverse proxy such as Caddy in front, or use `cmcp-host` directly with `--root testgame/web/static/cmcp/v1`. **For local testing** the PoC may announce a plain loopback origin (for example `http://127.0.0.1:4102`) and the client runs with the developer flag `dev_allow_loopback_http` (8.4); the PoC's Welcome is then schema-valid (`assets.origin` allows `http://`) but a client without the flag refuses it. (Not verified: Evennia's `collectstatic` behaviour on start-up; chapter 15 Q9.)

**CobraMUSH.** The source (`bsd.c`) contains only the telnet and Pueblo listeners; it has no HTTP server. Static files therefore come from an external web server on the game host (nginx or Caddy serving a directory; CobraMUSH's `game/` tree can hold the files), or from the web gateway sketched in `docs/AUDIT_AND_WEB_INTERFACE.md` if it is ever built. Who operates it is left open (Q5). A game with only inline-sized layout packs and no sound files needs none.
