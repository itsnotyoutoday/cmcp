# 21. File sharing: the optional `CobraFiles` extension (draft)

**Status: design for review; nothing is implemented.**

**This is not part of CMCP.** File sharing is a separate, **optional extension with its own GMCP package, `CobraFiles`**. Many MUSHes and MUDs that speak CMCP will never support it,
and many clients will not implement it; neither is a gap. A game turns it on by configuration. Concretely:

- It has **its own gate**, independent of `Cobra`: a client that supports it announces `CobraFiles <version>` in `Core.Supports.Set` next to `Cobra 2`
  (`["Cobra 2", "CobraFiles 1"]`); a server that supports it answers with `CobraFiles.Server`. If either side does not, **no `CobraFiles.*` message is ever sent**, the `CobraFiles`
  package does not exist on that connection, and nothing in chapters 1 to 20 changes or depends on it.
- Core CMCP (chapter 20) never mentions files. A server's `Cobra.Welcome` neither advertises nor requires it, a client that lacks it is a complete CMCP client, and a game that lacks it
  is a complete CMCP game. `CobraFiles` has its own version number and can evolve on its own.
- Like `Cobra`, an old or unaware peer is protected by GMCP itself: the package is only used when both sides named it.
- **The reference server implementation** is the Evennia testgame, which supports it through **its sidecar web server** (the secondary process that already serves packs and sound), using
  the `http` method (21.3, 21.6). Other games choose their own method, or none.

## 21.1 Principles

1. **The server decides.** Whether files can be shared, how big, which types, to whom, for how long, and by which transport are the **server's** answers, announced in `CobraFiles.Server`
   and enforced on every request. A client never invents a transport.
2. **Bytes do not go through peers.** Files travel client to a place the *server* controls or has authorised, and from there to the recipients. Never client to client. A direct
   path would expose the sender's address, bypass moderation and quotas, and make "who sent this" unverifiable.
3. **One command language.** Every file action has a typed form (`file send ...`, `file save ...`) that works in a plain terminal client, so gtf and SquatClient respond to the same
   verbs; SquatClient additionally offers drag and drop, gtf a path argument.
4. **Safe by default.** Allow-listed types, size caps, hash verification, a sandboxed download folder, nothing is ever opened or executed by the client, and a download needs the
   player's consent unless they opted in for a small image.
5. **Reuse what exists.** Location is told on request (20.3.7), origins follow the 8.4 rule, hashes verify content, only the client's native side makes requests (never a web view).

## 21.2 Negotiation (the `CobraFiles` gate)

```
Client → Core.Supports.Set   ["Cobra 2", "CobraFiles 1"]                       the client supports the extension
Server → CobraFiles.Server   {"proto":[1], "methods":["http","inline"], "max_size":8388608,
                              "types":["image/png","image/jpeg","image/webp","image/gif","text/plain","application/pdf"],
                              "quota_bytes":52428800, "retention_s":604800, "targets":["room","player"], "scan":false, "moderated":false}
Client → CobraFiles.Hello    {"proto":1, "send":true, "receive":true, "methods":["inline","http","s3"], "max_inline":262144}
```

- The server only sends `CobraFiles.Server` to a connection that announced `CobraFiles`. A server without the extension never answers; a client that announced it and hears nothing
  (after `cmcp_wait`) simply has no file sharing and does not show file commands as available.
- The method used is the first of the **server's** list that the client also lists. No common method: no file sharing, and the server sends `CobraFiles.Deny {err: "unavailable"}` to any offer.
- The server may update its offer at any time with a new `CobraFiles.Server` (a player over their quota just sees `CobraFiles.Deny`).
- `CobraFiles.*` messages need the CMCP session to be ready only in the sense that file sharing is meaningful for a game that has one; the extension itself does **not** require CMCP: a
  GMCP-only text client with the extension could use it (gtf's typed commands, 21.5, work without any screen).

### 21.2.1 Enablement changes at any time: `CobraFiles.State`

Whether a player may share files is **not fixed for the connection**. A game can switch it **per room or location, per player, per target, or at any moment** (a quiet room, a
punishment, a roleplay scene, a room flagged `no files`, an event, an operator turning the feature off for everyone). The server says what is currently allowed with:

```
Server → CobraFiles.State   {"send": false, "receive": true, "reason": "disabled_here", "hint": "No file sharing in the Brig.", "until": null}
Server → CobraFiles.State   {"send": true,  "receive": true}                              enabled again
```

| field | meaning |
|---|---|
| `send`, `receive` | whether this player may offer files now, and whether shares may be delivered to them now (independent) |
| `reason` | why it is off: `disabled_here` (the place), `restricted` (this player), `disabled` (the whole game), `maintenance`, `quota` |
| `hint` | a human sentence the client shows when the player tries (verbatim) |
| `until` | optional seconds after which the server expects to re-enable (informational; the server still sends a `State` when it does) |
| `targets`, `types`, `max_size` | optional narrowing for the current place (for example only images here): they can only **reduce** what `CobraFiles.Server` offered |

Rules:

1. The server sends `CobraFiles.State` **once after `CobraFiles.Hello`** and **again whenever the answer changes** (the player moves, a flag is toggled, an operator acts). A client that has
   never received one assumes `send` and `receive` true within the `CobraFiles.Server` offer.
2. **The server is authoritative.** `State` is information for the interface: the server checks the real answer on every `CobraFiles.Offer`, `CobraFiles.Done`, `CobraFiles.Get` and
   delivery, and refuses with `CobraFiles.Deny {err: "disabled_here" | "restricted" | "disabled"}` whatever the client believed. A client that ignores `State` is refused, not trusted.
3. **A client reflects it at once**: the `file-drop` widget and drag and drop are disabled with the `hint`, `file send` prints the hint instead of starting an upload, and a share
   already visible stays visible (disabling sending does not delete files that were legitimately shared).
4. **Disabling `receive`** stops delivery: a `CobraFiles.Share` is not sent to that player while it is off; the server tells the sender (`Deny {err: "recipient_unavailable"}`) for a
   player target and simply does not deliver to the room members who have it off. The server does **not** queue shares for later.
5. **Uploads in flight** when sending becomes disabled may be completed or cancelled by the server (`CobraFiles.Fail {err: "disabled_here"}`); a one-time upload url that was issued is
   revoked at the file service.
6. The state is **per connection and per player**, and a game is free to decide it from anything it knows: the room, a flag on the room (a lock or attribute), the player's account, the
   time, or the number of recent uploads.

## 21.3 Methods

| method | where the bytes go | the server needs | notes |
|---|---|---|---|
| `inline` | chunked over CMCP, like pack data (8.3) | nothing extra | the fallback; capped by `max_inline` (default 256 KiB); fine for a small picture |
| `http` | the game's own **file service**: a second process next to the game (the same small Python process that already serves packs and sound can accept uploads and serve downloads) | that process, a storage directory, short-lived tokens shared with the game | one `PUT` to a one-time upload url, one `GET` per read url |
| `s3` | an S3-compatible bucket: the server creates a **write-only presigned url** for the sender and, after validation, a **read-only presigned url** for the recipients | a bucket and credentials held **by the server only** | the game never proxies the bytes; urls expire; compatible with R2, MinIO, B2 |

**Client-hosted sharing is not offered.** A client that wants to send something to a place it controls (its own web host, a paste service) does it as an ordinary **text link** in
the game's normal chat. That is already possible and carries no trust: the receiver sees plain text, and the client's file features never fetch from it.

## 21.4 The flow

```
 sender                                   server                                    recipients
   │ CobraFiles.Offer  {id,name,size,mime,sha256,to,caption}  │
   │ ───────────────────────────────────────────────────────▶ │ checks: permission, quota, size, type, rate
   │ ◀─ CobraFiles.Slot {id,file,method,upload{url,method,headers,expires,max_size}}     (or CobraFiles.Deny {id,err,hint})
   │ upload: PUT url  (http, s3)   or   CobraFiles.Chunk {file,part,parts,data} … (inline)
   │ CobraFiles.Done {id,file,size,sha256}  ─────────────────▶ │ verifies size, hash, sniffed type, scan
   │ ◀─ CobraFiles.Ok {id,file}                               │ CobraFiles.Share {file,from,name,size,mime,sha256,thumb?,caption,
   │                                                           │                    read{url,expires} | inline,  to}  ───────────────▶
   │                                                           │                                         recipient fetches (GET url)
   │                                                           │                                         verifies sha256, saves or shows
```

| message | direction | meaning |
|---|---|---|
| `CobraFiles.Offer` | c2s | "I want to send this file": `id` (client request id), `name`, `size`, `mime`, `sha256` (of the bytes), `to` (`{kind: room|player|channel, id}`), `caption` |
| `CobraFiles.Slot` | s2c | permission to upload: `file` (the server's id), `method`, and for `http`/`s3` an `upload` object (`url`, `method` `PUT` or `POST`, required `headers`, `fields` for a form post, `expires`, `max_size`); for `inline` the chunk size |
| `CobraFiles.Deny` | s2c | refusal with `err` (`too_large`, `type_not_allowed`, `quota`, `rate_limited`, `not_permitted`, `unavailable`, `disabled_here`, `restricted`, `disabled`, `recipient_unavailable`) and a human `hint` |
| `CobraFiles.Chunk` | c2s | `inline` upload: `file`, `part`, `parts`, `data` (base64) |
| `CobraFiles.Done` | c2s | upload finished: `file`, `size`, `sha256` |
| `CobraFiles.Ok` / `CobraFiles.Fail` | s2c | the server accepted (after verifying size, hash, sniffed type and scan) or rejected the upload |
| `CobraFiles.Share` | s2c | a file is available to this client: `file`, `from`, `name`, `size`, `mime`, `sha256`, optional small `thumb` (inline, ≤ 16 KiB), `caption`, and **how to read it**: `read: {url, expires}` for `http`/`s3`, or `inline: true` (then `CobraFiles.Get`) |
| `CobraFiles.Get` | c2s | ask for a file (a fresh read link after expiry, or inline data) |
| `CobraFiles.Link` / `CobraFiles.Data` | s2c | the answer: a new `read` link, or inline chunks |
| `CobraFiles.State` | s2c | what this player may do right now (21.2.1): `send`, `receive`, `reason`, `hint`, optional narrowing; sent after `Hello` and on every change |
| `CobraFiles.Revoke` | s2c | the server withdrew a file (moderation, expiry): the client forgets the share and deletes its cached copy |

### 21.4.1 What the server checks (normative)

- **Before** the slot: file sharing is enabled for this player **in this place right now** (21.2.1), the player may send there at all, quota and rate, `size` and `mime` against the offer in `CobraFiles.Server`, the target exists and the player may reach it.
- **After** the upload: the stored size equals the announced size and is within the cap; the **sha256 equals the announced one** (S3: require `x-amz-checksum-sha256` in the presigned
  request so the store enforces it; `http`: the file service hashes while writing); the **type is sniffed from the bytes** and must match `mime` and the allow-list (never trust the
  extension or the header); the optional scan (`scan: true`) passes. Only then is the file shared.
- The write url is **single use, short lived (default 300 s), size limited and content-type pinned**. The read url is **read only, unguessable and expiring**; a recipient asks for a
  fresh one with `CobraFiles.Get`. Nothing public: a file is visible only to the target it was shared with.
- **Hashes are content addresses**: the same bytes shared twice are stored once; a recipient may skip the download when it already holds that `sha256`.

### 21.4.2 What the client does (normative)

1. Only the **native side** makes the requests (as 8.4 rule 1), over HTTPS, to an origin announced in this connection's `Welcome.assets`/`files` routes (20.3.7); other origins are refused.
2. It **verifies the sha256** of everything it downloads, and the size, before showing or saving it.
3. It decides how to show it from the **sniffed** type, never from the name. Images are decoded by a local decoder with a pixel cap (for example 8192×8192) and shown as a thumbnail or in
   a panel (20.14); everything else is **saved, not opened**.
4. Downloads go to a **sandbox folder** the client owns; file names are sanitised (no path separators, no leading dots, no reserved names, length capped) and never overwrite.
5. **Consent.** The first file from a player or a game asks once; an image up to a size the player chose (`files_auto_image_kb`, default 512) may auto-load; everything else asks. A
   `CobraFiles.Revoke` removes the file from view and from the cache.
6. The client never executes or opens a received file with another program on its own.

## 21.5 Typed commands (the common language)

| typed | does |
|---|---|
| `file send <target> <path> [caption]` | offer and upload a file (`<target>` is `room`, a player name, or a channel) |
| `file list` | the shares this client holds, with ids |
| `file save <id> [name]` | download and save a share |
| `file show <id>` | show an image share (a panel in SquatClient, a half-block preview in gtf, otherwise "saved to ...") |
| `file drop <id>` | forget a share and delete the cached copy |

These are **client commands** (like `/cmcp status`), not verbs the server executes; the server only sees the `CobraFiles.*` messages. SquatClient adds drag and drop and a paste
handler, gtf a `/sendfile <path>` alias. A layout may place a **`file-drop`** widget (optional, `widgets.file-drop` (announced in `Cobra.Hello.widgets`, a widget of the layout system, only meaningful when the extension is on)) and a **`file-list`** widget; a client without them shows the typed
commands and a one-line notice when a share arrives ("file photo.png from Ada: file save 7").

## 21.6 Running the server side

- **`http` (the file service) and the Evennia testgame.** The testgame supports the extension **through its sidecar web server**, the secondary process that already serves
  `web/static/cmcp/v1/blob/...` (packs, definition, sound). It gains two endpoints: `PUT /files/up/<token>` (one-time, size-limited, content-type-pinned) and
  `GET /files/<sha256>?t=<token>` (read only, expiring). The game process and the sidecar share a secret (or a small database) for the tokens; the sidecar enforces the size cap,
  writes to a storage directory, hashes while writing and runs a retention sweep. The game (Evennia) answers `CobraFiles.Offer` with `CobraFiles.Slot` carrying the sidecar's upload url,
  verifies the result with the sidecar (size, sha256, sniffed type) and then sends `CobraFiles.Share` with a read url. Configuration: `CMCP_FILES=off` (the **default**: the extension is
  not announced, `CobraFiles.Server` is never sent) or `CMCP_FILES=http` with `CMCP_FILES_DIR`, `CMCP_FILES_MAX`, `CMCP_FILES_TYPES`, `CMCP_FILES_QUOTA` and the sidecar's origin. The testgame decides the per-place state from a **room flag**: a room (or any location) with the attribute `files = off` (or a lock `cmd:files()`) sends `CobraFiles.State {send:false, reason:"disabled_here"}` to everyone inside, a staff command (`files off|on [room|player]`) toggles it live, and the state is re-sent from the same refresh that already runs when a character moves. Without the
  sidecar the testgame can offer only `inline`; with neither it does not offer the extension.
- **`s3`.** The game creates a presigned `PUT` (with `Content-Length` range, `Content-Type` and `x-amz-checksum-sha256` pinned, expiry 300 s) and, after validation, a presigned `GET`
  (expiry 600 s, re-issued on request). A lifecycle rule on the bucket expires objects after `retention_s`. Credentials never leave the server.
- **`inline`.** Always available as the fallback, with the `max_inline` cap.

## 21.7 Vectors and acceptance

Vectors `v2-files-*`: negotiation (no common method means no `CobraFiles.*`); offer → slot → done → ok → share for each method; every `Deny` reason; a wrong hash or type rejected after
upload; a stale write url refused; `CobraFiles.Get` after expiry gives a fresh link; revoke removes the cached copy; a share whose bytes do not match `sha256` is discarded by the
client; a name with path separators is sanitised; a v1 peer never sees any of it.

## 21.8 Open questions

1. **Targets.** Room, player and channel in the first edition, or only player and room? (Channels need membership rules the game defines.)
2. **Scanning.** `scan: true` is a server promise; which scanner (ClamAV in the file service?) is an operator choice, not part of the protocol.
3. **Retention and quota.** Defaults above are placeholders; a game will want its own, and a way to tell the player how much quota is left (`CobraFiles.Server.quota_bytes` plus a
   `CobraFiles.Quota` notice?).
4. **Voice, video, large media.** Out of scope here; chapter 17 reserves voice.
5. **Pictures in the text pane.** SquatClient could inline small images in the output; gtf cannot. A later extension; this chapter only offers the panel and the save path.
