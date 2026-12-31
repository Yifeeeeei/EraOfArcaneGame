# AGENTS.md

This file is for future coding agents working on EraOfArcaneGame. Treat it as the current project map and read it before changing code.

## What This Project Is

EraOfArcaneGame is a browser and Electron game for the tabletop/card game "奥术纪元 / Era of Arcane". The repository includes a local playtest server and a single-instance cloud deployment. Read [cloud deployment](docs/cloud-deployment.md) and [desktop release notes](desktop/README.md) before changing either.

The current product goal is narrow: make the released card packs playable and testable in a real two-player frontend match. Two packs ship today (`基础包` and `王权纷争`). Do not assume any other expansion is supported.

## Current Scope

- Two card packs are supported for live games: `基础包` (base set) and `王权纷争` (Royal Conflict). The authoritative list is `cards.SupportedVersionNames` in `server/cards/loader.go`; treat that constant as the source of truth, not this document.
- `server/cards/definitions_gen.go` is the compiled Go definition file for all 739 supported cards (393 `基础包` + 346 `王权纷争`, including derived cards).
- `cards.PlayableCardDB` is the active pool for deck validation and matches. `cards.BaseCardDB` holds only `基础包` and exists for release comparison, not for gameplay.
- `data/supported_card_infos.json` is the snapshot of both supported packs, used for balance review and regeneration of compiled definitions.
- Cards from unsupported versions are intentionally absent from the runtime card pool.
- Runtime card behavior must be explicit Go code. Do not add text parsers that infer effects from card descriptions.

## Tech Stack

Backend:
- Go.
- Standard `net/http` server.
- `github.com/gorilla/websocket` for realtime matches.
- One Go process owns live rooms and engines. Cloud mode uses PostgreSQL via pgx for accounts, sessions and match records.

Frontend:
- Static HTML/CSS/JS.
- Vue 3 is vendored in `web/vendor/`. The browser frontend is static. Electron packaging uses npm in `desktop/`.
- `web/js/arcane-ui.js` reads `window.ArcaneArtBase` from `assets/art-release.js`. A release uses a pinned asset prefix for originals and WebP previews. Standalone playtests fall back to GitHub Raw and local previews.

Serving:
- `server/main.go` selects cloud mode when `DATABASE_URL` is set. The API image requires it via `ARCANE_CLOUD=1`. With no database configured, the local playtest server serves the API, WebSocket and static files together.
- Main routes:
  - `/`
  - `/game.html`
  - `/card-test.html`
  - `/api/cards`
  - `/api/deck/validate`
  - `/api/room/create`
  - `/api/bots` (available opponent metadata) and `/api/solo/create` (plugin practice)
  - `/api/tutorial/create` (private guided duel, optional `lesson_id` query parameter, defaults to the first lesson)
  - `/api/room/list`
  - `/api/room/info`
  - `/api/test-room/create`
  - `/api/test-room/add-card`
  - `/api/test-room/elements`
  - `/api/test-room/card-state`
  - `/api/test-room/state`
  - `/ws`

- `/api/test-room/*` is for local playtests only. Cloud mode disables it. Keep test-room mutations confined to `Room.TestMode`.
- Cloud WebSockets use `/ws?room=...&join=frame` and a JSON join frame. The server derives the player identity from the authenticated session. The local server also supports legacy query joins. Spectators receive only the public view.

## Important Files

- `server/main.go`: process entrypoint. Loads compiled card definitions, sets playable card DB, registers behavior objects, serves routes on port 9090.
- `server/bot/` is only for adventure encounters and recovery. Keep campaign content and tutorial controllers in this repository.
- `server/plugin/` discovers HTTP services, pins an opponent per seat and validates replies. Read [plugin protocol](plugins/README.md). Ordinary AI strategies, decks and bot-match live in [EraOfArcanePlugins](https://github.com/Yifeeeeei/EraOfArcanePlugins) under ai-opponent. Do not embed or launch them from the game process. No plugins is a supported configuration. Preserve legacy opponent IDs and keep the list dynamic.
- `server/game/decision_support.go`: pure decision queries and detached observations; never return the opponent's hidden zones or let queries spend resources.
- `server/match/bot.go` and `server/api/solo.go`: reserved AI seat, normal action scheduling, disconnect pause and lifecycle cleanup.
- `server/game/tutorial.go` and `tutorial_plan.go` validate lessons. The three base-set story chapters in `tutorial_fire.go` (fire-wind, fire-union, fire-night) stage mid-duel openings with equivalent summons and alternate ordering. Six Branches is tutorial-only. The independent `dawn-duel` practice in `tutorial_dawn.go` starts at mulligan with fixed draws and supports grouped consumes. Keep the legacy v1 scripts available for published desktops. `server/match/tutorial.go` schedules the scripted opponent and pauses when the learner disconnects. Tutorial rooms reject spectators, stay out of the public lobby and are not test rooms. Each lesson must reach victory through regular game actions. Run `tests/frontend_advanced_tutorial.cjs` for all four lessons, alternate actions, reloads and transitions. Use `--dawn-only` to verify independent access with no prior completion.
- `data/card_keyword_glossary.json` and `server/internal/cardhelp/`: static printed-text help only. After changing card text or help definitions, run `go run ./cmd/generate-keyword-index` from `server/` to regenerate `web/assets/card-keyword-index.js`. Never use this offline display scanner to decide runtime effects. `web/js/card-keywords.js` renders the same separated help section in hover and full details; instance statuses do not change that glossary.
- `tests/frontend_tutorial.cjs`: real lobby-to-victory lesson, opening/combat reload recovery, and matching keyword help in both inspection views. Uses the same Playwright environment as `frontend_solo.cjs` and writes screenshots/results under ignored `agent-data/frontend-tutorial/`.
- For `tests/frontend_solo.cjs` run the official service separately and use `go run . -plugins ../plugins/local.json` from server. Also test the tutorial and adventure without plugins. Use `docker compose -f compose.yaml -f compose.plugins.yaml up -d --build` for local Compose with the optional service.
- `server/cards/definitions_gen.go`: generated Go definitions for all currently supported cards across both packs.
- `server/cards/interfaces.go` and `server/cards/category_markers_gen.go`: card category interfaces and generated marker methods for hero/companion/skill/item subtypes.
- `server/cards/loader.go`: declares `SupportedVersionNames` and loads compiled cards into `CardDB` / `BaseCardDB` / `PlayableCardDB`.
- `server/cards/snapshot.go`: exports the playable card pool as a stable JSON snapshot.
- `server/cmd/extract-supported-cards/main.go`: extracts cards whose `version_name` is in `cards.SupportedVersionNames` from `data/all_card_infos.json` into `data/supported_card_infos.json`.
- `server/cmd/check-card-metadata/main.go`: audits structured card metadata such as `effect_categories` and `effect_optionality`.
- `server/cmd/generate-card-definitions/main.go`: regenerates compiled Go card definitions from `data/supported_card_infos.json`.
- `server/cmd/snapshot-supported-cards/main.go`: regenerates `data/supported_card_infos.json`.
- `server/cmd/agent-player/main.go`: headless CLI used by Codex agents to initialize local match data, validate decks, create rooms, and play through the backend WebSocket without opening the frontend.
- `server/game/card_behavior.go`: card behavior interfaces such as `OnEnterBehavior`, `OnDeathBehavior`, `PerTurnAbility`, and `UltimateAbility`.
- `server/game/card_<number>_<name>.go`: the preferred layout — one file per concrete card with custom behavior. Some short effects remain grouped by mechanic; see "Card Behavior File Layout" below.
- `server/game/card_effects_catalog.go`: registers lazy behavior factories with the engine adapter; it should not instantiate every behavior at startup.
- `server/game/engine.go`: engine ownership and action dispatch. Action implementations live in focused modules such as `summon.go`, `spell_cast.go`, `defense.go`, `pending_action.go`, and `turn_end.go`.
- `server/game/resolution.go`: explicit sequential-effect frames and choice/spell continuation ownership; see `docs/engine-resolution.md` before changing pause/resume behavior.
- `server/game/rules.go`: focused rules helpers.
- `server/game/payment.go`: element payment logic.
- `server/game/base_cards_smoke_test.go`: smoke coverage for all currently supported cards.
- `server/logs/rooms/*.jsonl`: ignored local replay/debug logs. Cloud mode disables these logs and the local duel save/admin service.
- `web/index.html`: lobby.
- `web/game.html`: actual match UI.
- `web/card-test.html`: card testing workbench; drives the `/api/test-room/*` endpoints.
- `web/css/main.css`, `web/css/lobby.css`, `web/css/game.css`: current visual language.
- `docs/agent-player-protocol.md`: required machine-oriented workflow and action payload reference for headless Codex-agent matches.
- `docs/agent-player-data-layout.md`: explains the ignored local archive, bounded context packs, and long-term knowledge layout.

## Running Locally

For local playtests, run from the `server` directory with `DATABASE_URL` unset:

```bash
cd server
go run .
```

Then open:

```text
http://localhost:9090/
```

The server currently assumes `../web` is available relative to the `server` directory. Card data is compiled into Go and is not read from JSON at startup.

For cloud behavior, run `docker compose up -d --build` from the repository root and open `http://localhost:8080/`. Use that exact origin for login and WebSocket requests. Compose runs Nginx, Go and PostgreSQL separately, with persistent database and adventure volumes. Use separate browser profiles for two players. See [local verification](docs/cloud-deployment.md#复测) for opt-in integration tests. The headless agent CLI and card workbench use the standalone server.

## Headless Codex-Agent Matches

When asked to run, coordinate, debug, or review a Codex-agent match without the
frontend, read these files before acting:

1. `docs/agent-player-protocol.md`
2. `docs/agent-player-data-layout.md`

Discover the CLI and initialize its ignored local data from the `server`
directory:

```bash
cd server
go run ./cmd/agent-player --help
go run ./cmd/agent-player init-data
```

Start exactly one game server from `server/`, then create a room in another
terminal:

```bash
GOCACHE=/tmp/eraofarcane-go-cache go run .
go run ./cmd/agent-player create-room
```

Use `agent-player validate-deck` before connecting. Each player agent must run a
separate persistent `agent-player connect --is-bot --bot-profile codex` process with a distinct stable
`player-id` and transcript path. AI-operated clients must declare `is_bot: true`
in the initial join frame and check the server acknowledgement. Use a stable
non-personal strategy label. External agents remain ordinary network seats,
never server-controlled bots. See the protocol for cloud session handling. In a regular room, both clients send
`{"action":"room_ready","data":{"ready":true}}` before mulligan. Actions are
newline-delimited JSON written to each client's stdin. `sample-deck` is available
for a first smoke match.

Keep agent match transcripts, internal reviews, strategy experiments and
agent match workbooks in the ignored `agent-data/` directory. Put material
for the game author to review or maintain in the ignored `docs/project/`
directory. Only reusable workflow instructions belong in versioned docs.

Shared cross-machine match knowledge lives in the separate repository:

```text
https://github.com/Yifeeeeei/EraOfArcaneAgentLab
```

For agent-match tasks, prefer a sibling checkout at
`../EraOfArcaneAgentLab`. If it exists, read its `AGENTS.md`, then its bounded
`context-packs/bootstrap.md` and `context-packs/next-match.md`; do not preload
its complete match history. Record the exact EraOfArcaneGame commit in every
shared match or deck artifact.

The knowledge repository is optional infrastructure, not a game dependency.
Normal coding, tests, builds, and human frontend matches must work without it.
If it is unavailable, continue with ignored local `agent-data/` and report that
shared knowledge was not loaded. Do not silently clone, pull, push, or modify
the external repository unless the current task authorizes those network or
repository changes.

Routine raw transcripts and server room logs stay ignored locally. When a task
does authorize sharing new experience, promote only compact match metadata,
summaries, independent reviews, exact deck codes, and repeatedly supported
knowledge to EraOfArcaneAgentLab; game bugs themselves still belong in this
repository's GitHub Issues.

## Card Behavior Architecture

Read `docs/engine-architecture.md` for action preparation/commit, typed rule events, shared spell dispatch, continuous grants and impact analysis. Production card damage uses `EffectContext.DealDamage` or `Engine.ApplyDamage(DamageRequest)`; do not construct string-keyed damage payloads. Rule queries must not spend resources or uses.

The game should be understandable from Go code alone. JSON snapshots are reference material only; they are not runtime truth.

- A horizontal card may still use `回合技` / `绝技` unless that specific card text or implementation says otherwise.
- A `消耗:` effect is different from a normal `回合技`: it pays by turning a vertical card horizontal, so it cannot be used when the source is already horizontal. Most `消耗:` cards should be implemented through `TriggerOnConsume` so `handleConsume` enforces this. Cards such as `渡鸦信使` that use an active button for `消耗:` must explicitly reject horizontal sources and set themselves horizontal without granting their printed load.
- Defensive payment uses `透支`, not `消耗`. During a defense window the player selects one main defense spell, any number of legal boosts, and units to overexert, then confirms together. Overexerting a unit turns it horizontal only for paying that defense cost; it does not trigger consume effects, does not grant elements to the pool, and any excess load is lost.
- End-of-turn cleanup follows the actual phase order: discard down to hand limit, reset cards, then settle marks. This matters for `冷却`: a horizontal skill with `冷却1` must fail to reset while the mark is still present, then the mark is removed, leaving the skill unavailable for the next turn as intended.
- Reactive sorceries such as `冰封消解` are not normal main-phase attack spells. Model them with explicit reaction behavior and a frontend action during the defense/spell window.
- If a card implements `SpellReactionBehavior`, make sure it is exposed to the frontend as `can_react`. Forgetting this makes the backend effect technically present but impossible for a human to use. Current reaction examples include `冰封消解`, `风洞`, and `虹吸`.
- A player may inspect their own remaining deck only as an unordered summary. Opponent deck contents are hidden; opponent graveyards are public. If a hand card is revealed by a card effect or keyword, expose it through an explicit revealed-hand zone rather than by making the whole hand visible.
- Skill card UI must distinguish learn/entry cost (`elements_cost`) from cast/use cost (`elements_expense`). Do not collapse them into a single generic "费用" label when both exist.
- Card metadata lives in compiled Go definitions under `server/cards`.
- Card text metadata may include `effect_categories` (`主动`, `条件`, `光环`, `入场`, `遗言`, `反制`, `响应`, etc.) and `effect_optionality` (`强制`, `可选`). These fields are for review and frontend display only; runtime effects still require explicit Go behavior.
- Card categories are Go interfaces (`HeroCard`, `CompanionCard`, `SkillCard`, `ItemCard`, plus item subtypes) rather than runtime-only string checks.
- Custom rules live on concrete structs under `server/game`, one file per card, for example `card_1021006_grocer.go` containing `Card1021006Grocer`.
- Category and trigger behavior is expressed through Go interfaces. A card gets an enter effect by implementing `OnEnter(*EffectContext) error`; an ultimate by implementing `OnUltimate(*EffectContext) error`; and so on.
- Behavior interfaces are instance-aware. Do not decide that a card "has deathrattle", "has a per-turn ability", "can react", or "has a modifier" from interface conformance alone. The concrete behavior must implement the matching `HasActive...(*CardInstance) bool`, usually by embedding `AlwaysActive`. Rule checks should use active helpers such as `cardHasActiveDeathrattle`, `cardHasActivePerTurn`, and `cardHasActiveSpellReaction` when current card state matters. Example: `白骨骑士` still has the same card number after it returns, but its `HasActiveDeathrattle` becomes false.
- Damage observers receive `DamageEvent` and declare their scope; source player and damaged target are distinct. Card effects should use `ctx.DealDamage` to preserve attribution. Damage adjustments are pure, and spending reductions belongs in the damage modifier commit plan.
- Counter windows come from `CounterBehavior`, including a distinct `TriggerBeforeDamage` replacement window. Do not add card-number dispatch lists to core action handlers.
- Spell-specific preparation belongs in `SpellPreparationBehavior`; prepare validates before payment, while its commit hook cannot fail validation. Ability/item requirements use validation behaviors on the card.
- A spell remains pending until its complete hit interaction finishes. Check the phase to decide whether defense is open; `PendingSpell != nil` alone does not mean an opponent can defend.
- Production card creation and randomness must use the owning engine (`newCardInstance`, `randomIntn`, `shuffleCards`). `NewEngineWithSeed` and `DebugResolutionTrace` are private replay/test tools; never expose the seed or private trace in player or spectator state.
- Runtime-granted abilities should use attached behavior objects on `CardInstance`, not ad hoc `Statuses` string checks. For example, "give a unit deathrattle" should attach an `AttachedDeathrattleBehavior`; then `cardHasActiveDeathrattle` and death resolution will see it like any printed deathrattle.
- Use `runResolution` for sequential steps that must wait for choices or new spells. `Combine` only composes synchronous handlers. Do not wrap pending-action callbacks or move spell waiters in card code; use `continueAfterPendingAction` and `replacePendingSpell`. Keep simultaneous damage/death batching separate from sequential interaction waits.
- `EffectRegistry` still exists as an engine adapter, but new work should add or change card behavior structs, not description parsers or string-inferred effects.
- Behavior registration is lazy. `RegisterAllCardEffects` registers factories only; concrete behavior objects should be constructed only when a card number is queried during play or serialization.
- Cards from packs outside `cards.SupportedVersionNames` should not be added until the supported scope changes.

## Card Behavior File Layout

Non-trivial behavior belongs in `card_<number>_<name>.go`, including its validation, counter conditions and modifier hooks. The former `card_batch_*`, `card_base_update_20260619.go` and `card_royal_conflict_simple.go` were split into per-card files. Do not recreate batch/catch-all files.

Short mechanic groups still exist for stealth, shield, flip, bound skills and red moon. Shared operations live in helper modules; a helper needed only by one card should live beside that card. Pack identity remains data, not a reason to group unrelated effects.

Use `go run ./cmd/card-impact --card <number>` from `server/` for a conservative source/interaction/test-reference report. For a changed engine module, use `--file damage.go` (relative to `game/`). The report is a review aid and does not replace full tests.

### Card numbers already encode collection metadata

A 7-digit card number is self-describing, so per-card filenames lose no grouping information.
Verified against all 739 supported cards:

| Position | Meaning | Values |
| --- | --- | --- |
| digit 1 | card type | `1`=伙伴 `2`=道具 `3`=技能 `4`=人物 |
| digit 2 | element | `0`=无 `1`=火 `2`=水 `3`=气 `4`=地 `5`=光 `6`=暗 |
| digit 3 | derived card | `0` for derived cards after excluding heroes (digit 1 is `4`), matching ArcaneComposer. Only derived cards belong in the optional extra deck. |
| digit 5 | card pack | `0`=基础包 `1`=王权纷争 |

So `card_1121104_magma_fortress_chariot.go` is already legible as 伙伴 / 火 / 王权纷争 without opening it,
and the same facts are on the card as `Type`, `Category`, and `VersionName`. Pack membership is
data, not file structure. To list a pack, query the data rather than relying on a directory:

```bash
# every 王权纷争 card that has its own behavior file
ls server/game/card_[0-9]*.go | awk -F'card_|_' '$2 ~ /^[0-9]{7}$/ && substr($2,5,1)=="1"'
```

When adding a card: prefer a `card_<number>_<name>.go` file. Only add to a grouped file when the effect is a few lines and the group is mechanic-based. Do not create batch or catch-all behavior files.

## Rule Clarifications From Prior Corrections

These are rules that previous agents have misunderstood. Treat them as hard constraints unless the user explicitly changes the game rules.

- Before fixing a bug or implementing a card-data update, compare the current card/rule text with the implementation and any test notes. If a test note conflicts with current effect text, prefer the effect text unless the user explicitly says that text is obsolete.
- Do not infer mechanics from `Description` text. Code such as `strings.Contains(card.Description, "精通")`, `includes("穿透")`, or similar text parsing is tech debt and should be removed, not expanded. Keywords and categories must be represented through Go interfaces or explicit card behavior methods.
- A keyword belongs to a specific card instance, not to a player globally. For example, `精通` is not a player-wide value; cards that care about mastered cards must inspect cards that implement the relevant interface/state.
- Spell stat modifiers have different owners and timing. Friendly spell bonuses are collected from the caster's field, but cards that say `敌方法术...` must implement the explicit enemy-spell modifier surface and be evaluated from the non-caster's field. Also keep power calculation and hit-damage calculation separate: damage prevention cards such as `冰霜之心` / `暗影披风` must not consume themselves while the engine is only calculating spell `威`.
- Some triggers originate from zones other than the battlefield. Example: `灵兽 辛柯` responds from hand/deck after a friendly unit takes enemy damage and should be summoned for free, not searched to hand, and not implemented as a battlefield-only passive.
- If a card cares about a specific damage source such as `点燃伤害`, pass explicit source metadata through the damage pipeline. Do not infer it from the target merely having a mark; a burning unit can take normal damage too.
- `绑定技能` is not a learnable skill. It does not enter the skill pool, does not occupy one of the 5 skill slots, and cannot be learned with `learn_skill`. It is attached to its host card as runtime state such as `BoundSkills`; when the host leaves the battlefield, the bound skill disappears with it and does not go to the graveyard as an independent card. Example: `"风暴之女" 艾拉雅` binds `风暴之怒` on herself.
- A derived/generated skill may still have a concrete Go behavior file. Being generated or bound does not justify special parser logic.
- `反制` consumable items are set into the item/equipment area for free and face-down. They pay their printed entry cost only when their trigger window opens and the owner chooses to reveal/resolve them; that reveal payment may use overexertion during the opponent's turn.
- Cards reset from horizontal to vertical at the end of their owner's turn, not at the beginning of that player's next turn.
- `消耗:` is a tap payment. It requires the source card to be vertical first. A horizontal card can still use `回合技` or `绝技` if rules allow, but it cannot pay a `消耗:` cost because that cost is turning vertical to horizontal.
- `奥术`/`无` in a play cost is a wildcard requirement whose exact paid element can be ambiguous. If the player has multiple possible elements that could satisfy an arcane cost, the frontend should ask the player to choose the payment rather than silently picking one.
- `吞噬:3\气` and similar summon requirements happen before choosing/placing the summoned card on the battlefield. Select other friendly battlefield cards satisfying the printed requirement (companions, equipment, or learned skills as applicable) and discard them as part of summoning; do not universally restrict devour to companions. Do not model this as a later optional ability.
- `速攻` means the card can be vertical and usable immediately after entering, according to the card's type/implementation. Apply the keyword generally, not only for one named card.
- Bound, generated, or temporary cards still need to be visible enough in the frontend for a human to understand why an effect exists. Showing bound skills in the inspector/detail view is appropriate; showing them in the skill pool is wrong.
- Remaining deck visibility must not reveal order. If exposing deck contents, expose only an unordered summary by card number/name/count, never the ordered deck slice or instance IDs.

## Tests

Always run:

```bash
cd server
go test ./...
go vet ./...
```

Toolchain: use the Go version in `server/go.mod` as the minimum; any newer toolchain is fine.
Do not trust a version written down here — check the machine you are on:

```bash
go version          # actual toolchain
grep '^go ' server/go.mod   # required minimum
```

Also run the race detector when touching `server/api`, `server/match`, or engine locking:

```bash
go test -race ./...
```

For session or deployment changes, also run `node --test web/js/*.test.js` and the opt-in Compose test in `server/api/cloud_test.go`. Run `node --test desktop/session.test.cjs` with `ARCANE_TEST_ORIGIN=http://localhost:8080` to exercise device login. The Electron `--smoke` test creates real test accounts and a room on the configured server. Use an isolated environment for destructive restart tests.

For frontend/gameplay changes, backend tests are not enough. The project has already found issues that only appear when operating the UI. Do a browser-level check when changing `web/game.html`, `web/css/game.css`, WebSocket state shape, targeting, pending actions, or turn flow.

Minimum frontend sanity check:
- Start server.
- Create a room from `card-test.html`.
- Join with two real frontend clients.
- Keep mulligan on both.
- Learn a skill.
- Consume for elements.
- Cast a spell.
- Resolve defense window.
- Resolve discard pending action.
- Reach game-over on both clients.

## Supported Card Snapshot Workflow

After syncing the reviewed spreadsheet export to `data/all_card_infos.json` and the corresponding art to ArcaneImages, regenerate the snapshot, definitions, keyword index, art index and local previews together:

```bash
python scripts/update-cards.py
cd server
go test ./...
```

For metadata review, run this separately:

```bash
cd server
go run ./cmd/check-card-metadata
```

`check-card-metadata` may fail while `effect_categories` / `effect_optionality` are still being filled in; treat that as a data-review checklist, not as runtime behavior or a required test gate until the metadata is complete.

Then inspect:

```bash
git diff -- data/supported_card_infos.json server/cards/definitions_gen.go server/cards/category_markers_gen.go
```

This diff is intended to show exactly which cards changed, were added, or were removed.

## Design Language

The frontend should visually match:

- `https://yifeeeeei.github.io/EraOfArcane/`
- `https://yifeeeeei.github.io/ArcaneComposer/`

Current direction:
- dark black/brown tabletop surface
- thin gold borders
- square, not pill-shaped, controls
- serif Chinese fantasy typography
- restrained tool-like layout for lobby/test bench
- dense but readable game board

Avoid introducing generic modern SaaS styling, bright blue panels, purple gradients, large rounded cards, or marketing landing-page sections.

## Cloud Architecture and Deployment

Read [docs/cloud-deployment.md](docs/cloud-deployment.md) for the current AWS topology, release commands and certificate renewal. The live deployment uses one Lightsail VM, a private PostgreSQL RDS database and a private S3 bucket served through CloudFront. Caddy terminates HTTPS on a static IP. Nginx serves the browser UI, limits request rates and proxies `/api/*`, `/ws` and `/healthz` to Go. Only the HTTPS entry point and HTTP certificate challenge/redirect need public web access.

- **Single owner.** `server/api/cloud.go` takes a PostgreSQL advisory lock on a dedicated connection and checks it periodically. One API instance owns the in-memory room directory. Multiple replicas cannot share a match. Do not start a second instance against the production database.
- **Persistence.** Cloud startup initializes the schema and marks leftover active matches `interrupted` without a winner. `server/match/journal.go` and `server/api/journal.go` record ordinary matches, seats, decks, ordered actions and results. Request IDs deduplicate retries within a seat. The journal does not reconstruct the engine after a restart. Adventure saves use the persistent `/data` volume and are scoped to the account. Keep both stores when moving hosts.
- **Player history.** Cloud match seats own their individual gzip format-1 tapes in PostgreSQL `match_replays`. See `server/match/view_replay.go`, `server/api/view_replay.go`, `web/js/replays.js` and `tests/frontend_cloud_replay.cjs`. The archive endpoints always derive the requesting seat from the session. Keep the private fork journal out of both playback and export. Imported .arcane files stay local, are untrusted, and never establish an official result. See docs/cloud-deployment.md for versioning and verification.
- **Cloud duel forks.** For human 1v1, `server/api/duel_replay.go` stores private setup and build identity, and `actions` stores each replay digest and rejection flag. `server/fork.go` accepts an operator command via a container-local Unix socket only. `server/match/cloud_fork.go` verifies the prefix before publishing a new room for the original accounts. Keep seeds private. See the operator procedure in `docs/cloud-deployment.md`.
- **Lifecycle.** `server/match/room_lifecycle.go` expires idle cloud lobbies after 15 minutes, games after 30 minutes without valid human actions and finished rooms after 5 minutes. Heartbeats and spectators do not extend these deadlines. Disconnect forfeits follow the room's separate grace period. SIGTERM blocks new rooms and starts, allows existing matches and reconnects for up to 10 minutes, then shuts down. Preserve the Compose stop grace period of 10 minutes 15 seconds.
- **Sessions.** `server/api/cloud.go` checks the configured `PUBLIC_ORIGIN` on WebSockets and mutating requests. Browser account cookies last 7 days. Guests last 24 hours and do not transfer to registered accounts. Cards and room options are public. Cloud deck backup and restore are explicit user actions. Never trust a client-provided player ID to authorize a seat.
- **Transport.** `server/api/ws.go` uses a bounded event queue, a separate writer, deadlines and ping/pong. Keep blocking I/O out of engine callbacks. Preserve seat replacement, private views, action revisions and the reconnect state sync. Use relative API URLs and `web/js/match-sessions.js` for browser and desktop socket selection.
- **Releases.** The current IP deployment uses both `deploy/compose.aws.yaml` and `deploy/compose.ip.yaml`. Keep the live environment file, RDS CA and certificate state private. `scripts/prepare-art-release.py` resolves an ArcaneImages revision, validates the art index and builds WebP previews. Upload the immutable versioned prefix before switching `art-release.js`. `scripts/package-aws-release.py` prepares the deploy bundle in ignored `agent-data/`. Do not deploy to AWS or change paid resources without user authorization.
- **Independent versions.** Use `scripts/package-aws-release.py --api-only --version api-vX.Y.Z` for rules-only fixes and `--web-only --version web-vX.Y.Z` for web releases. Read the [release procedure](docs/cloud-deployment.md#独立发布与版本记录) before applying a bundle. Run `node desktop/check-compat.cjs desktop-v1.0.0` against local Compose with the relevant published desktop tag. New protocol features must preserve older clients during rollout. The deployment script records observed container versions and the verified desktop release in `release-history.jsonl`. Desktop binaries and pinned art have their own release cycles.

## Electron Desktop

- `desktop/main.cjs` serves the bundled frontend under `arcane://client/` and forwards API requests. Keep the renderer sandboxed and isolated. `desktop/preload.cjs` exposes only the account name and socket endpoint. `desktop/session.cjs` keeps credentials in the main process and uses Electron safeStorage. Desktop decks and saved matches are account-specific.
- `server/api/device.go` exchanges a device token for a 24-hour session. Device tokens expire after 90 days of inactivity and are revoked on logout. Keep tokens out of logs, URL parameters, renderer storage and test output.
- `desktop/endpoint.cjs` verifies the signed endpoint from `Yifeeeeei/EraOfArcaneEndpoints` and falls back to the last verified or bundled configuration. Change the server address with a higher signed version. Keep the private key outside Git. Only the public key and signed JSON belong in the client.
- Mac update manifests use the separate `desktop/update-mac-public.pem` from desktop 1.0.4 onward. Sign on the original Mac with `desktop/sign-update-mac.cjs`; its private key stays in the macOS Keychain. Windows updates and server endpoints retain the original Windows-managed key. Mac 1.0.3 must manually install 1.0.4 once to trust the new key. Never publish private keys or package signing helpers.
- Build with `npm --prefix desktop run build` for Windows x64 or `npm --prefix desktop run build:mac` for Apple silicon. Preserve Mac symlinks and executable permissions. The first desktop release is a prerelease. The Mac build still needs hardware validation. Put ZIPs and checksums in GitHub Releases, never in the source tree.

## Known Constraints And Risks

- Many older root docs were written by a previous agent and may be stale. Prefer code, tests, this file, and recent git history over old status docs.
- Be careful with existing dirty worktrees. Do not revert user changes unless explicitly asked.

## Git Hygiene

- This project is changing quickly. Before investigating a bug or starting new implementation work, sync with the latest `main` when possible; the issue may already be fixed. If the worktree is dirty, inspect the changes first and do not overwrite user work.
- Reuse the long-lived `dev` branch for local playtests, bug fixes and routine improvements. Before and after each round of fixes or testing, fetch `origin/main` and `origin/dev` and integrate any new upstream commits into `dev`. Preserve unpublished work, rerun affected tests after merging, and keep the branch after a PR. Leave synchronization to these work sessions.
- Keep commits small and descriptive.
- Keep open rulings, review sheets, and other files the author works with in Git-ignored `docs/project/`. Link current items from `docs/project/README.md` and keep past reviews in `docs/project/历史记录/`. Leave scripts, test outputs, and agent working files in `agent-data/`. Publish only confirmed rules.
- Do not commit generated binaries.
- Use a feature branch and pull request for changes to `main`. Do not bypass branch protection. Keep release artifacts, credentials and local deployment state out of Git.
- Do not commit stale progress notes unless they are updated to current facts.
- If adding a new playable card behavior, add or update tests.

## Issue Workflow

GitHub Issues and merged PRs are the project's authoritative history. Prefer them over
markdown status files in this repo, which go stale. Agents have read access through the
`gh` CLI, which is installed and authenticated against `Yifeeeeei/EraOfArcaneGame`.

Read before starting work on a bug or a card:

```bash
gh issue list --state open --limit 30                   # what is currently broken
gh issue list --state all --search "巨型沙虫"            # has this card been reported before?
gh api repos/Yifeeeeei/EraOfArcaneGame/issues/147 -q '.title, .state, .body'
gh api repos/Yifeeeeei/EraOfArcaneGame/issues/147/comments \
  -q '.[]|"[\(.user.login)] \(.body)"'                   # follow-up findings and decisions
```

Prefer `gh issue view` / `gh pr view` with `--json`. Older `gh` builds fail on the bare forms
(`gh issue view 147` with no `--json`) against current GitHub, because they request the retired
Projects-classic field; passing `--json` takes a different query path and works regardless:

```bash
gh issue view 147 --json title,state,body
gh issue view 147 --json comments --comments
gh pr view 151 --json title,state,body
```

If a command fails with `GraphQL: Projects (classic) is being deprecated`, drop to the `gh api`
REST calls above, which work on every `gh` version. Check `gh --version` before assuming which
form you need rather than relying on a version recorded in this file.

Find how something was previously fixed:

```bash
gh pr list --state merged --limit 20 \
  --json number,title,mergedAt -q '.[]|"\(.number)\t\(.mergedAt[:10])\t\(.title)"'
gh api repos/Yifeeeeei/EraOfArcaneGame/pulls/151 -q '.title, .body'
gh pr diff 151                                          # the actual change
git log --oneline -- server/game/card_1021006_grocer.go # per-card change history
```

Issue bodies follow the templates in `.github/ISSUE_TEMPLATE/`, so a Card Effect report always
carries a commit hash and a `<number> <name>` card reference. Grep issue text for a card number
to find every report that touched it.

Rules:

- Before implementing a fix, search closed issues first. A card bug that looks new is often a
  regression of something already diagnosed, and the closed issue usually names the root cause.
- Cite the issue or PR number when you explain a change. `gh` output is checkable; prose in a
  status file is not.
- Do not create issues, comment, or push without being asked. Reading is always fine.
- Long-term bug and feature tracking should go through GitHub Issues, not only chat history.
- Only use the supported issue forms: Bug Report, Card Effect, and Frontend UX. Blank issues are disabled intentionally.
- Every issue must include a version or commit hash. If there is no formal version number yet, use the exact commit tested.
- Do not require every PR to close an issue; normal iteration PRs are allowed. When a PR does fix a tracked issue, mention it in the PR description.

## Confirmed Rules Update (2026-11-13)

The rule author's rulings in issues #166–#174 supersede older conflicting notes above and in historical tests. Only 基础包 and 王权纷争 are in scope.

- +life raises both current and maximum life and is not healing. Off-field buffs survive entry and off-field moves. Leaving the battlefield clears that visit's instance state, including permanent instance buffs. Preserve last-known information for damage/death resolution separately from the clean card in its new zone. Explicit until-game-end rules are player/game-scoped and survive instance cleanup.
- End turn: discard, reset orientations, settle marks, resolve end-turn triggers, expire until-end effects/abilities/temporary cards, refresh uses and clear elements, switch player. Finish each phase's choices/spells/deaths before continuing. A lethal mark must not permit the next player's draw.
- Unqualified next turn means the immediately following turn of either player. Per-turn uses still refresh at their owner's turn end.
- No defense main spell means no successful defense even at zero attacking power. Existing element pools remain usable during defense/counters; ordinary consume is forbidden there. Stun blocks tap payments, not every active ability.
- Auras stack unless explicitly stated otherwise. Implementation slot capacity is 99, not a game-rule limit of 8.
- Stealth does not form a front row. It prevents opposing single-target selection even with pierce; area centers are regions and may contain stealth units.
- Devour eligibility comes from the printed requirement and can include equipment or learned skills. Preserve deterministic automatic ordering by default. For manual 1v1 ordering, group simultaneous public triggers for the current turn player. Keep optional choices and private responses with their owners.
- A departed source does not erase otherwise legal results; skip results requiring the departed battlefield instance. Petrification/effect invalidation can cancel queued source effects and deathrattles. Control transfer also transfers attached bound skills and subsequent zone ownership to the new player.

## Confirmed 1v1 rulings (2026-12-12)

See sections 7, 13 and 23 of the [core rules](docs/rules/core-rules.md).

- Resolve the entire simultaneous death batch before checking for a draw. A hero death ends the duel before any companion deathrattle from that batch.
- Each attack and each declared defense has exactly one main spell across learned spells, bound spells and scrolls. Each side may add any number of legal boosts. Declining defense uses no spells.
- “使用此卡攻击时” and “使用此卡防御时” apply only to the matching main spell unless the text explicitly includes boosts. Boosts still count as spell uses.
- Prayer names a fixed timing point on the owner's turn, between the draw step and main phase. It occurs even when draws are skipped or the deck is empty. Drawing cards never triggers prayer.
- Devour applies to every entry, including free summons, revival and copies, unless the card explicitly waives devour. Validate materials and projected placement before spending them.
- Black Robe Executor counts the sacrificed or devoured companion's current life immediately before leaving play.

### Public statistics
- Live WebSocket games always resolve simultaneous triggers automatically. Keep legacy manual ordering in the engine for replay compatibility.
- Cloud players, including guests, open /stats.html. See docs/cloud-deployment.md under 公开环境统计. server/game/statistics.go tracks original instances only. server/api/stat_store.go indexes finished matches asynchronously. server/api/stat_query.go enforces publication limits before responding. Never put user identities, room IDs, individual decks or the internal match/slot keys in the public response. Do not apply publication limits when writing data.
