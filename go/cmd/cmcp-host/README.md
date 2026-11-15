# cmcp-host

Development and "production-like" file host for CMCP packs and sounds (spec/08, sections 8.4 to 8.6).
One small Go program, standard library only. It serves a content root at the content-addressed URLs of 8.4,
generates `index.json`, speaks plain HTTPS, plain HTTP (loopback) or FastCGI, and can misbehave on purpose so a
client's download, consent and pinning paths can be tested.

```
cd cmcp/go && go build -o /tmp/cmcp-host ./cmd/cmcp-host
```

Sample content root (only repo files: the std pack, the four empire packs from `packs/`, the ten themes of `examples/themes/` with gpu/cell renditions and hosting.json, `assets/sounds/sound-pack.json` and its audio; `TestSampleRootFresh` fails if it goes stale): `cmcp/hostroot-sample/root` (rebuild with `sh cmcp/hostroot-sample/build.sh`).

Everything binds to loopback only unless you pass `--allow-nonloopback`.

## URLs (base `B` is `/cmcp/v1`, change with `--base`)

| URL | Answer |
|---|---|
| `B/blob/<sha256>` | exact bytes; `Content-Type` by kind, `Content-Length`, `ETag: "sha256-<sha256>"`, `Cache-Control: public, max-age=31536000, immutable`; `HEAD`, `Range`, `If-Range`, `If-None-Match` (304) |
| `B/index.json` | `{format, game, generated, packs[], sounds[]}`; `kind: theme` entries carry `renditions: {gpu, cell}` (each file hashed, validated against `theme-pack.json`, capped 256 KiB gpu / 64 KiB cell / 320 KiB combined, `inline` when <= 64 KiB), `ETag`, `Cache-Control: no-cache` |
| `B/welcome.json` | `{assets:{origin,base}, packs:[...]}`: the part of a `Cobra.Welcome` a game can merge |
| `B/entitlements`, `B/sign/<sha256>`, `B/assemble` | only with `--dynamic` (below) |

Anything else is 404 (hash must be 64 lower-case hex; no dot segments, no double slashes, no encoded separators).
There is no file path in the grammar, so a request can never name a file; ingestion never follows symlinks.

## Content root

Every regular file (not dot-files, not `*.sig`, not symlinks) is published at `B/blob/<its sha256>`. JSON files with
`"format":1` and `screens` are layout packs, with `files`+`events` sound pack manifests: they are validated against
`schemas/layout-pack.json` / `sound-pack.json` (schemas directory found automatically, or `--schemas DIR`), size caps
(layout 1 MiB, sound file 2 MiB, sound pack 16 MiB) are checked, and for a sound pack every listed file must exist by
hash and size. A manifest that fails is reported (`scan error` lines, `/state`) and not published or indexed
(`--serve-invalid` publishes it anyway, `--strict` refuses to start). `<pack>.sig` next to a pack is an Ed25519 signature
(below); a valid one appears in the index entry's `sig`. `--watch` rescans when the tree changes.

## Run modes

```
# plain HTTPS on a port (generates and persists a local CA + server certificate; prints the pins)
cmcp-host --root cmcp/hostroot-sample/root --listen 127.0.0.1:4443
# plain HTTP, loopback only, for tests
cmcp-host --mode http --root cmcp/hostroot-sample/root --listen 127.0.0.1:4480
# FastCGI app behind nginx or Caddy (TCP or unix socket)
cmcp-host --mode fcgi --root cmcp/hostroot-sample/root --listen 127.0.0.1:9000 --origin https://localhost:8443
cmcp-host --mode fcgi --root ... --listen unix:/tmp/cmcp-host.sock
```

`--origin` is the origin written into index `url` members and `welcome.json`; without it it is derived from the request
(`Host`, `X-Forwarded-Proto`, FastCGI `HTTPS`). Request log: one JSON object per line on stdout (`--log FILE`).

### Local TLS

`--tls auto` (default for `--mode static`) keeps `ca.pem`, `ca.key`, `server.pem`, `server.key`, `rogue.pem` in `--state`
(default: your user config dir `/cmcp-host`) and reuses them. The CA is name-constrained to local names. At start it prints
the CA path, the server certificate path, and three pins: SHA-256 of the certificate DER (hex), of its SPKI (base64),
and of the CA. `cmcp-host tls` prints them without serving; `--hosts game.example` adds names.
Trust the CA (`ca.pem`) or pin the certificate in the client under test. `--tls files --tls-cert F --tls-key F` uses your own.

### nginx and Caddy (FastCGI)

`contrib/nginx.conf` and `contrib/Caddyfile` (also `cmcp-host snippets -state DIR -fcgi 127.0.0.1:9000 -name localhost:8443`).
nginx: start the app in fcgi mode, include the server block, `nginx -t && nginx`, then
`cmcp-host verify-client --origin https://localhost:8443 --ca DIR/ca.pem`. Caddy: `caddy run --config contrib/Caddyfile`.
The front server terminates TLS with the generated certificate; the app answers 206/304 itself (Range and
If-None-Match reach it as `HTTP_*` variables). `fastcgi_buffering off` / `flush_interval -1` keep the slow and
truncated faults visible. (These two configs were written from the nginx and Caddy documentation, not run in this
environment: neither server was installed. The FastCGI side is tested with a hand-written FastCGI client.)

## Dynamic endpoints (`--dynamic`, off by default)

```
cmcp-host ... --dynamic --sign-key 'at least 16 bytes' --sign-ttl 5m [--require-sign] \
              [--entitlements ent.json] [--overlays ov.json]
```

* `ent.json`: `{"tokens":{"<token>":{"player":"alice","packs":["fspace-std"]}}}` (`"*"` = all). With it, `B/entitlements` and
  `B/sign/` need `Authorization: Bearer <token>` (401 otherwise); without it they are open.
* `GET B/entitlements` -> `{"format":1,"player":P,"packs":[packref],"sounds":[packref]}` where each `url` is signed.
* `GET B/sign/<sha256>` -> `{"sha256":H,"exp":UNIX,"url":"<origin>B/blob/H?exp=UNIX&sig=SIG"}`; 404 unknown, 403 not entitled.
* `SIG = base64url-no-padding( HMAC-SHA256(sign-key, "<sha256>\n<exp>") )`. A blob URL with `exp`/`sig`: 403 when expired
  (`{"err":"expired"}`), 403 on a bad signature; with `--require-sign` 403 when unsigned. Otherwise it is the ordinary blob
  of 8.4 (same bytes, same headers).
* `GET B/assemble?base=<layout pack id>&ship=<ship>` (needs `--overlays`: `{"ships":{"marauder":{"color.accent":"#f00"}}}`) assembles a
  layout pack on demand: base pack + the ship's token overlay, id `<base>-<ship>`, schema-validated, published at
  `B/blob/<sha256>`; the answer is its packref.
* Dynamic answers are `Cache-Control: no-store`. Signatures are not written to the log.

## Signing

```
cmcp-host keygen -out dev.key            # Ed25519; prints the public key to pin in the client
cmcp-host sign -key dev.key pack.json    # writes pack.json.sig = {"alg":"ed25519","key":"<b64>","sig":"<b64>"}
cmcp-host verify [-pin <b64 key>] pack.json
```
`sig` is the Ed25519 signature over the 32 raw bytes of the pack's SHA-256 digest (spec 8.8), standard base64. The
index entry's `sig` member is that file verbatim.

## Fault injection

Give faults at start (`--fault`, repeatable, `--fault-file`) or live through the loopback control listener
(`--control 127.0.0.1:4490`): `GET /faults`, `PUT /faults?spec=...` (replace), `POST /faults?spec=...` (add),
`DELETE /faults`, `GET /log?n=50`, `POST /rescan`, `GET /state`. A spec is `name[:k=v,...][@path-substring]`
with the extra keys `prob=` (0..1, random with `--seed`) and `count=` (fire N times). Each case of
`conformance/faults.json` is a named preset:

| faults.json case | `--fault` | what the host does (defaults) |
|---|---|---|
| slow | `slow` (`delay_ms=8000,bps=100`) | first byte after the delay, then throttled |
| truncated | `truncated` (`pct=50`) | `Content-Length` full, connection closed after pct% |
| size-mismatch | `size-mismatch` (`extra=4096`) | sends `extra` more bytes than announced |
| wrong-hash | `wrong-hash` | same length, one byte flipped, still under the announced ETag |
| wrong-origin-announce | `wrong-origin-announce` (`origin=https://evil.example`) | `index.json`/`welcome.json` announce the foreign origin |
| wrong-origin-redirect | `wrong-origin-redirect` | blob answers 302 to the foreign origin |
| expired-url | `expired-url` (`needs_exp=true` only for URLs with `exp`) | 403 `{"err":"expired"}` |
| http-500 | `http-500` (`status=500,503,retry_after=1,recover=true`) | 500 then 503 (then 503; `recover` serves it), `Retry-After` |
| http-origin-refused | `http-origin-refused` (`origin=http://assets.example`; `origin=self` announces this host's own plain-http origin) | index/welcome announce a plain http:// origin |
| not-found | `not-found` | 404 for the blob |
| too-large | `too-large` | announces a layout pack of 1 MiB+1 and a sound file of 2 MiB+1 (real bytes, right hashes) |
| invalid-tls | `invalid-tls` | presents `rogue.pem` (self-signed, different key) instead of the real certificate |
| bad-pack-json | `bad-pack-json` | announces `fault-bad-pack`: right hash, fails `layout-pack.json` |
| bad-sound-recipe | `bad-sound-recipe` | announces `fault-bad-recipe`: a recipe with 50 voices and 60 s |
| inline-missing-part | `inline-missing-part` (`drop=2,chunk=4096`) | inline peer omits that part |
| inline-hash-mismatch | `inline-hash-mismatch` | inline peer corrupts a byte of the last part |

Extra: `redirect_same:hops=N` answers N same-origin redirects (to test the "at most 2" rule). The synthetic
entries of bad-pack/bad-recipe/too-large exist only while their fault is active. The two inline faults
need `--inline-listen 127.0.0.1:4491`: a tiny GMCP-over-telnet TCP peer that answers `Cobra.Pack.Get` with
`Cobra.Pack.Data` frames (12 288 raw bytes per chunk, one chunk per 50 ms, `busy`/`not_found`/`too_large` as in 8.3);
it is not a game server (no handshake gate).

## Reference checker (not a client)

```
cmcp-host verify-client --origin https://127.0.0.1:4443 --ca ~/.config/cmcp-host/ca.pem [--pin HEX] [--json]
                        [--idle 10s --total 60s --backoffs 2s,8s] [--expect-drop]
```
Fetches `index.json`, then every pack and sound file with the client rules of 8.4 (origin check, <= 2 same-origin
redirects, 10 s idle / 60 s total / 120 s sound limits, `size+1` stop, per-kind caps, 2 retries on 5xx, no retry on 404, hash
check, schema validation) and checks headers, `HEAD`, 304, `Range`/416. Failures print the conformance case and the
actions a conforming client must take (`DROP ... client must [drop_download keep_cached ...]`). Exit status 1 on any
FAIL, or on dropped downloads unless `--expect-drop`.

## Tests

`go test -race ./cmd/cmcp-host` (black-box harness: starts the real server on loopback ports, plus the built binary
in http, https and fcgi modes); fuzz: `go test ./cmd/cmcp-host -run '^$' -fuzz FuzzParseRoute` (also `FuzzSafeRel`, `FuzzResolveInRoot`).
