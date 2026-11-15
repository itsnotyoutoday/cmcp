# 17. Voice — planned extension (details to be worked out later; not part of CMCP 1)

**Status: planned extension, reserved.** Nothing here is implemented or required in version 1. Only the **names**, the **capability flag** and the **security rules** below are fixed, so that v1 cannot box voice out. Everything else is an idea to be specified in a later edition.

## 17.1 Principle

**Audio never travels over the game connection.** CMCP would carry only **signalling** (who may talk in which room, how peers find each other); the media itself flows between clients (or to a media server) over WebRTC with Opus. The game server stays a text/data server.

## 17.2 Topologies

| Topology | For | Privacy |
|---|---|---|
| **Peer-to-peer WebRTC** (default) | small rooms (a ship's intercom, a hail between two ships) | participants learn each other's IP addresses |
| **TURN relay** (optional) | players who want their address hidden, or whose network blocks P2P | the relay sees traffic but participants do not see addresses; setting `relay`: `always` / `on-demand` (only when P2P fails) / `never` |
| **SFU / media server** (optional) | large rooms (a fleet net) | clients connect to the server, not to each other; self-hostable open-source servers such as LiveKit fit; a hosted one is optional |

The **privacy trade-off must be stated to the player** before they join: P2P exposes IPs to the other participants; relay and SFU do not (to participants) but put a server in the path. No recording or moderation is possible in P2P mode on the game side (a limit to document, not a feature).

## 17.3 Reserved names (not defined further in v1)

| Package | Direction | Purpose (sketch) |
|---|---|---|
| `Voice.Rooms` | server → client | the rooms the player may join now (ship intercom, hail channels, fleet) with ids, names and the topology to use |
| `Voice.Join`, `Voice.Leave` | client → server | request to join/leave; the server answers with a **short-lived signed token** for the room |
| `Voice.Signal` | both | SDP/ICE relay between *permitted* peers; rate-limited |
| `Voice.Mute`, `Voice.Block` | client → server | the player's mute/block choices (server may enforce for its rooms) |
| `Voice.State` | server → client | who is speaking, for the UI (speaking indicators) |

These names follow the rule of 1.4 (capitalised segments) and live under the reserved `Voice.*` prefix (11.4).

## 17.4 The capability flag (fixed now)

`Cobra.Hello.voice` (optional, schema `cobra.hello.json`): `{"mode": "none" | "p2p" | "sfu", "mic": "unknown" | "denied" | "granted" | "unavailable", "relay": "always" | "on-demand" | "never"}`. Absent means `none`. A v1 server ignores it; a v1 client need not send it. **gtf** has no audio capture, so it is *text-only* for voice (`mode: none`; it may show `Voice.State` and transcripts). **SquatClient** needs microphone permission handling in its web view (*unverified on macOS WKWebView*).

## 17.5 Security rules (fixed now)

1. Voice is never negotiated implicitly: the player must **opt in** per session (and grant the OS microphone permission); the default is off.
2. A join requires a **server-issued, short-lived, signed token** bound to the player, the room and an expiry; a token is useless for another room or after expiry.
3. `Voice.Signal` is relayed only between peers the server has put in the same room, is size- and rate-limited, and contains only SDP/ICE (no code, no files).
4. The client never contacts a signalling or TURN/SFU host other than those named by the game's own server for that room (origin-pinning logic of 10.2 rule 4 applies); no third-party fetches.
5. Mute and block always work locally and instantly, independent of the server.
6. The IP-exposure trade-off of 17.2 is shown before joining a P2P room.

## 17.6 Deployment

- **Peer-to-peer only** needs **no extra process**: the game provides CMCP signalling (17.3) and the clients do the rest (a public STUN address is the only outside dependency, and it is optional).
- A **relay** (for example coturn) or an **SFU/media server** (for example LiveKit) is an **additional process** in the distribution and deployment: optional, separate from the game server, self-hostable, and announced to clients only through the game's `Voice.Rooms`.

## 17.7 Ideas for game-aware voice (non-binding)

Room membership follows the ship, the manned console and hails (a hail opens a two-ship room); distance or damage to the comms system may degrade quality or cut a link; a faction radio filter applied client-side; optional text transcripts for accessibility and for gtf.

## 17.8 Open questions

1. **Default topology** — peer-to-peer for small rooms and an SFU above what size?
2. **Relay policy** — default `on-demand`, `always` or `never`; who operates the relay.
3. **Moderation and logging** — nothing is possible game-side in P2P mode; what is promised for SFU rooms, and to whom.
4. **Microphone permission** in SquatClient's web view (macOS WKWebView behaviour is unverified) and push-to-talk versus open mic.
5. **Bandwidth and room size limits** — per-room participant caps, Opus bitrate, per-client upstream budget.
