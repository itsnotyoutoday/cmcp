# 16. Ships, boarding, AI mode and pack switches

Examples: `examples/messages/Cobra.Console--{manned-operations,unmanned,boarded-klingon,ai-takeover,taken-by-other}.json`, transcript `examples/transcripts/03-boarding-and-ai.txt`. Vectors: `conformance/scenarios.json` (`hop-between-four-ships`, `ai-takeover-while-screen-open`, `console-taken-by-someone-else`, `old-console-rev-ignored`).

The player is aboard one **ship** at a time. Games with several playable ships (one per empire in the PoC) let the player **board** another ship, and any ship can be put under **AI** control. This chapter defines the wire behaviour. The ship is identified in every data message so nothing from a previous ship is ever applied to the next.

## 16.1 Identity: ship id and epoch

- `ship.id` is a stable string id of the ship (`^[A-Za-z0-9_.-]{1,64}$`). `ship.epoch` is an integer that starts at 1 on connection and **increases by one every time the player's ship changes** (boarding, reconnect to another ship, being moved). Boarding the same ship again later still yields a **new epoch**, so late messages for the earlier stay are distinguishable from new ones (vector `hop-between-four-ships`: "ship A, epoch 1" vs "ship A, epoch 5").
- **Every `Space.*` data message carries `ship` and `epoch`** (3.2.1; `Space.Scan.Report` too). A client drops (`drop_stale`) any message whose pair differs from the current one, whatever its `seq`.
- `Cobra.Cmd.epoch` tells the server which epoch the click was made on; a mismatch is answered `stale_ship` (4.3 step 3).
- A server MUST NOT send data for a ship other than the one the player is aboard.

## 16.2 Per-ship suggestions: theme, layout pack, sound pack

`Cobra.Console.ship` carries `theme` (suggested look) and `pack` (`{id, version, sha256}` of the ship's layout pack) and may carry `packs[]` (full pack entries the client may not know yet). The layout pack names its sound pack (`sound_pack`, 9.4). So each ship/empire has its own screens, its own suggested theme, and its own sounds.

**Screens versus themes stay separate** (6.6): the server names the **screen** (`fspace-klingon/tactical`); the player's local theme decides the look. The suggestion (`console.theme`, `ship.theme`, the screen's `suggest_theme`, the layout pack's `theme` hint) is followed by default (player setting **`theme_mode`** = `ship`, so each empire's ship looks and feels different); a player who prefers one look sets `fixed` and their own `theme` is used. The same selection yields the **era** for sounds (9.8): explicit era, else the era of the theme in effect through the era index, else the default era.

## 16.3 Boarding another ship

Sequence on the wire (the player types `board bortas`, or clicks a `ship.board` command):

1. The server moves the player and sends **one** `Cobra.Console` (reason `boarded`) with `ship.id` = new ship, `ship.epoch` = old + 1, the new ship's `theme`/`pack`/`packs`, the console the player now mans (or `null`), the screen, the **implicit subscription set for the new ship's console** and the allowed commands. `rev` increases as always. The server stops all pushes for the old ship **before** this message.
2. The client, on seeing a different ship id or epoch (`reset_ship`): discards **all** CMCP state — every package document, `seq`/`desync` state, explicit subscriptions, in-flight commands (they will fail or are moot), selected contact/team (`$ui`), playing keyed sounds (it stops them with a short fade) and any open consent prompt for the old ship's packs. Subscription sets are replaced by the new implicit set; the client re-sends explicit `Cobra.Subscribe`s only if the new screen needs them.
3. The server sends **fresh full snapshots with `seq` 1** (epoch of the new ship) for each package of the new set. Messages of the old ship that are still in flight carry the old ship/epoch and are dropped by rule 16.1 (vector step "late `Space.Power` for A is dropped as stale").
4. The client resolves the new pack (16.5) and shows the screen (the built-in screen of the same console meanwhile).
5. The `Welcome.packs` list is not re-sent; new pack entries arrive in `Console.ship.packs` (or are already known from `Welcome`).

The same sequence is used when the player's own ship changes for any reason (respawn, transfer, an admin move).

### 16.3.1 Leaving a ship without boarding another: the no-ship state

Leaving a ship for no ship (a forced move, a transporter to a non-ship place, evacuation, destruction, `unboard`) is **not** a ship hop: it sends the **no-ship sentinel** `Cobra.Console` (3.1.1: ship id `none`, epoch old+1), after popping every context. The client drops the whole ship model and draws no CMCP screen; **it never keeps a retained ship as proof of being aboard**. Boarding a ship afterwards is a normal hop (16.3) with the next epoch. The same sentinel is sent after `Welcome` when the player logs in while not aboard.

## 16.4 AI mode on and off

- **AI on** (`ship.ai on`, or an admin/the game): the server sends `Cobra.Console` with the same ship and epoch, `ship.ai: true`, `readonly: true`, `reason: "ai_on"`, `console` = the current console with `manned_by: "AI"` (or `null` if the player had none), and `commands: []`. The screen **stays open** and its data **keeps updating** (the player watches the AI fly), but the client offers no commands. Any `Cobra.Cmd` that still arrives (a click raced the message) is answered `ship_on_ai` with `hint_cmd: "ai off"`.
- **AI off**: a `Cobra.Console` with `ai: false`, `readonly` absent, `reason: "ai_off"`, and the restored `commands`; the player's console may be re-manned (`reason: manned` follows if so).
- The epoch does **not** change for an AI toggle (same ship), so no state is discarded (vector `ai-takeover-while-screen-open`).

## 16.5 Someone else mans the console (per-console permission change)

If another player takes the console the player was manning: `Cobra.Console` with `console.manned_by` = the other player's name, `readonly: true`, `reason: "taken"`, `commands: []`, and a reduced implicit set (the stream this console no longer feeds this player stops: the client discards those packages, vector `console-taken-by-someone-else`). Commands answer `console_taken`. When the player mans again, a normal `manned` message restores everything. If the console becomes free (nobody manning), `console: null` with `reason: "unmanned"`.

## 16.6 Pack switches

When `Console.ship.pack` (or a screen's pack) names a pack the client does not have the screen for:

1. **Cache lookup** by `(game host, sha256)` (8.7). Hit: use it immediately.
2. **Miss**: show the **built-in screen** of the same console in the active theme right away (`std.<console>` — the client never shows an empty console), and fetch the pack (inline or HTTPS, chapter 8) in the background. First use of a pack asks for consent (8.8) — the built-in screen stays up while the prompt is open.
3. **When verified and validated**, switch to the pack's screen without losing data state (the data stream is independent of the layout, plane separation) and without resetting `$ui` of unrelated screens.
4. **Failure** (hash mismatch, invalid pack, refused consent, offline): stay on the built-in screen for this ship; the session is unaffected; a later announcement may retry once.
5. A **pack update** for the current ship (`reason: "pack_changed"`, new sha256) follows the same steps; the old pack stays active until the new one is ready. Auto-update rules are in 8.8.

## 16.7 Reconnecting

On a new connection, `Welcome` then `Cobra.Console` (reason `resume`) describe the ship the player is currently aboard; epochs restart at 1 for the new connection (there is nothing stale to confuse on a new TCP connection).

## 16.8 The four-ship hop (acceptance scenario)

A scripted session per client: connect, `man opera` (Federation-like ship, epoch 1) → click-assign a damage team → `board bortas` (Klingon-like, epoch 2: Klingon pack/sounds/theme suggestion, old state gone, a late old-ship message dropped) → `board valdore` (epoch 3) → `board daimon` (epoch 4) → `board booty` (epoch 5: back on the first ship, its first-ship messages of epoch 1 dropped) with `ship.ai on` while the Klingon screen is open at one point. The test checks, at each hop: the screen shown (built-in first, then the pack's), the theme chosen under both `theme_mode` values (`ship` and `fixed`), the era chosen, that stale messages changed nothing, that no commands were sent during AI, and that the text pane and input bar worked throughout.

## 16.9 Contexts, crews and the stack across ship changes

- **The context stack is per ship and per connection.** Boarding another ship (16.3), or leaving for no ship (16.3.1, the no-ship state of 3.1.1), clears the whole stack and every package before the new ship's first `Cobra.Console`/`Cobra.Context` applies; the new ship's server state (rooms the player is in, consoles they man) is announced afresh with increasing serials (3.3.2 rule 7).
- **The generic ship room** (`room:shiproom`, 3.3.3) belongs to the ship the player is aboard: boarding pushes it for the new ship (after the stack is cleared), unboarding or a hop removes it with the rest of the stack.
- **Crews are per ship.** `Crew.Roster`, `Ship.Orders`, `Ship.Log`, `Ship.Target`, `Ship.Viewscreen` and the other `Ship.*`/`Crew.*` documents describe the ship the player is aboard; after a hop they restart at `seq` 1 with the new epoch. Boarding a ship whose roles are all AI-held puts the player in the role they man (18.5); orders given on the previous ship are gone with it.
- **AI mode of a whole ship** (`ship.ai`, 16.4) is separate from the **AI crew** of a role (18.5): a ship on AI is flown entirely by the game; a ship with AI crew is flown by players with AI filling empty stations.
