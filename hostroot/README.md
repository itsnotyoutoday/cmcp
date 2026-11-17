# Public pack host (static): build and deploy

Prepared, not deployed. Nothing here creates an account, uploads or pushes; the scripts print commands
(dry run) unless you run them yourself. The chosen host is **Cloudflare Pages**, project `cmcp-packs`,
origin `https://cmcp-packs.pages.dev`.

## What is built

`sh hostroot/build-public.sh` (or `cmcp-host publish-bundle`) writes `dist/public/` (git-ignored) and, beside it,
`dist/deploy/` (configs and scripts that are NOT published):

```
dist/public/
  _headers                       Cloudflare Pages / Netlify headers
  .nojekyll                      for GitHub Pages
  cmcp/v1/blob/<sha256>          every pack and audio file, named by its SHA-256 (spec 8.4)
  cmcp/v1/index.json             packs (std + 4 empires + themes with gpu/cell renditions) and sound packs, origin = --origin
  cmcp/v1/index.json.sig         Ed25519 signature of the index (extra, see Signing)
  cmcp/v1/welcome.json           assets + packs, ready to merge into a Cobra.Welcome
  cmcp/v1/licenses.json          each sound's source and licence (CC0-1.0 only) and each pack's id/version/hash
  cmcp/v1/LICENSE-sounds.txt     the CC0 dedication from assets/sounds/LICENSE
  cmcp/v1/signing-key.json       the public key and key id
dist/deploy/  bundle-manifest.json  cors-r2.json  cors-s3.json  upload-s3-compatible.sh  nginx-cmcp.conf  Caddyfile
```

Only these repository roots are ever read: `examples/packs/fspace-std`, `packs/fspace-*`, `examples/themes` (not
index.json/hosting.json) and `assets/sounds` (the generated CC0 sound pack and exactly the files it lists).
Symlinks, any path containing `trek_sounds`, files outside those roots, and any sound that is not
`CC0-1.0` + `generated` are refused. `--origin` must be `https://host[:port]`; every URL in index.json and
welcome.json uses it (checked).

Before it finishes, the build verifies the folder: every file named by its own hash, only allowed files, sizes under the
caps (layout 1 MiB; theme gpu 256 KiB, cell 64 KiB, combined 320 KiB; sound manifest 256 KiB; sound file 2 MiB;
sound pack 16 MiB; Pages 25 MiB per file and 20 000 files), all signatures, all licences, no foreign origin; then it
rebuilds the same bundle with a `https://127.0.0.1:<port>` origin, serves it over local TLS (generated CA) and runs
`cmcp-host verify-client` against it (blobs are byte-identical to the real bundle). To look at it yourself:
`cmcp-host serve-bundle --dir dist/public` and `cmcp-host verify-client --origin https://127.0.0.1:4443 --ca <state>/ca.pem`
(the served index announces `cmcp-packs.pages.dev`, so verify-client reports the url check; use the local rebuild above for a clean run).

## Signing

The spec signs **packs**, not the index (8.8): `sig` over the 32 raw bytes of the pack's SHA-256 digest, carried in the
index/Welcome entry (`sdks/go/fetch` verifies it: `fetch.VerifySignature`, pinned keys via `fetch.NewKeyring(pub...)`, TOFU
otherwise). The bundle signs every pack file, theme file and rendition, and the sound manifest (the audio is covered by
the manifest's hashes). `index.json.sig` (same scheme over the index's digest) is an addition for tooling; no client
verifies it yet.

```
cmcp-host keygen                       # key file outside the repo (macOS: ~/Library/Application Support/cmcp-host/signing.key, mode 0600)
cmcp-host publish-bundle --key "<that file>"
```
keygen and publish-bundle refuse a key inside a git work tree. Back the key up somewhere private; losing it means a
new key (clients that pinned the old one will prompt). **Pinning:** give the client the public key printed by keygen
(also in `signing-key.json`): `fetch.NewKeyring("<base64 key>")`. Not wired yet: the repository has no client setting or
shipped list that loads pinned keys (the Keyring API exists and is tested; the "keyed by key id" list of spec 8.8 has no
loader), and no client verifies `index.json.sig`.

## Cloudflare Pages (chosen)

One-time (you): create/log in to a Cloudflare account; the project name must be `cmcp-packs` so the origin is
`https://cmcp-packs.pages.dev`.

```
sh hostroot/build-public.sh
npx wrangler pages project create cmcp-packs --production-branch main      # once
npx wrangler pages deploy dist/public --project-name cmcp-packs --branch main
```
(Direct upload; wrangler asks for your login or `CLOUDFLARE_API_TOKEN`; this repo never touches credentials.
Check flags against `wrangler pages --help`; I could not run wrangler here.) Check:
`cmcp-host verify-client --origin https://cmcp-packs.pages.dev` (system trust store; add `--schemas schemas`).
Limits: 20 000 files, 25 MiB per file, 100 header rules. The bundle has 110 files, 9.1 MB, largest file 529 KB.
`_headers` uses exactly 100 rules, so the 10 last audio blobs have no explicit Content-Type (clients verify by hash and
ignore Content-Type). A custom domain later: Pages > Custom domains, then rebuild with `ORIGIN=https://packs.example.org`.

## R2 (S3-compatible) + custom domain

```
# once: create bucket in the dashboard, enable public access via a custom domain, create an API token (yours)
aws s3api put-bucket-cors --bucket BUCKET --cors-configuration file://dist/deploy/cors-s3.json --endpoint-url https://ACCOUNT.r2.cloudflarestorage.com
(cd dist/public && BUCKET=BUCKET ENDPOINT=https://ACCOUNT.r2.cloudflarestorage.com sh ../deploy/upload-s3-compatible.sh)   # dry run: prints
(cd dist/public && APPLY=1 BUCKET=BUCKET ENDPOINT=... sh ../deploy/upload-s3-compatible.sh)                               # does it
```
`cors-r2.json` is the same policy in the R2 dashboard's JSON form. Every object is uploaded with its exact
Content-Type and Cache-Control (immutable for blobs, `no-cache` for the index). Rebuild with `ORIGIN=https://<your domain>`.
AWS S3 + CloudFront: same script without `ENDPOINT`; CloudFront must forward/cache with the S3 headers and serve HTTPS only.

## GitHub Pages

GitHub Pages cannot set headers: cache is a fixed 10 minutes (not immutable), content type is guessed
(extension-less blobs come out as octet-stream; clients do not care), CORS is `*`. Usable for testing:
publish the contents of `dist/public` (with `.nojekyll`) on a `gh-pages` branch or from a Pages workflow, rebuild with
`ORIGIN=https://USER.github.io` (a project site adds a path prefix, which the origin cannot carry: use a user/org site or a custom domain).

## nginx / Caddy

`dist/deploy/nginx-cmcp.conf` and `Caddyfile`: HTTPS only, HTTP redirects, exact per-blob Content-Type, immutable blobs, CORS.
Written from the nginx and Caddy documentation; not run here (neither is installed).

## Decisions for you

* Origin/domain (now `cmcp-packs.pages.dev`), and whether the project name is free.
* The signing key (generate, back up) and whether clients should pin it.
* A licence for the packs and themes: the sounds are CC0, but the layout/theme packs declare none (`licenses.json` says
  "owner to confirm"). Theme fonts (`Barlow Condensed`, ...) are referenced by name and file path but not bundled.
* Whether sound `.wav` duplicates should be published (they are 6.1 MB of the 9.3 MB).
