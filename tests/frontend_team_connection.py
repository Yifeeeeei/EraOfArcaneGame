"""Four independent browser seats in a real 2v2 room.

Run python tests/frontend_team_connection.py against ARCANE_URL. Optionally set
ARCANE_CHROMIUM and ARCANE_TEAM_IDLE_SECONDS (default 95s, past the pong timeout).
"""
import asyncio
import json
import os
from collections import deque
from pathlib import Path
from typing import NamedTuple
from urllib.parse import urlencode

from playwright.async_api import async_playwright

from frontend_match import BASE, DECK, api


class Snapshot(NamedTuple):
    revision: int
    turn: int
    active_team: int
    team: int
    can_act: bool


class Seat:
    def __init__(self, slot, page, replacing=False):
        self.slot = slot
        self.page = page
        self.frames = deque(maxlen=16)
        self.errors = []
        self.joins = []
        self.current = None
        self.expected_joins = [(slot, replacing)]
        self.actions = []
        self.revision = -1
        page.set_default_timeout(10000)
        page.on("pageerror", lambda err: self.error(f"pageerror {err.stack or err}"))
        page.on("websocket", self.socket)
        page.on("console", self.console)

    def error(self, desc):
        self.errors.append(desc)
        print(self.slot, desc, flush=True)

    def console(self, msg):
        if msg.type == "error" and "Failed to load resource" not in msg.text:
            self.error(msg.text)
        if msg.text.startswith("TEST-SOCKET "):
            self.frames.append(msg.text)

    def socket(self, ws):
        if self.current:
            self.error("unexpected second socket")
        self.current = ws
        ws.on("socketerror", lambda err: self.error(f"socketerror {err}"))
        ws.on("framesent", self.sent)
        ws.on("framereceived", self.receive)
        ws.on("close", self.closed)

    def closed(self, ws):
        # Chromium may omit a close event for a destroyed page on navigation.
        if ws is self.current:
            self.error("unexpected socket close")

    def sent(self, data):
        msg = json.loads(data)
        if msg.get("action") and msg["action"] != "client_log":
            self.actions.append(msg["action"])

    def receive(self, data):
        msg = json.loads(data)
        kind = msg["type"]
        if kind == "joined":
            d = msg["data"]
            self.joins.append((d["slot"], d["reconnected"]))
            self.frames.append(("joined", self.joins[-1]))
        elif kind == "error" or (kind == "action_result" and not msg["ok"]):
            self.error(f"{kind}: {msg.get('message')}")
        elif kind == "game_event":
            evt = msg["event"]
            if evt["type"] == "state_sync":
                d = evt["data"]
                rev = d["revision"]
                if rev < self.revision:
                    self.error(f"revision regressed: {self.revision} -> {rev}")
                self.revision = rev
                self.frames.append((d["phase"], rev, d.get("turn_number"), d.get("mulligan_done")))
            else:
                self.frames.append(evt["type"])
        else:
            self.frames.append((kind, msg.get("revision")))

    async def enter(self, room):
        await self.page.add_init_script("""{
            const WS = window.WebSocket;
            window.__closeCodes = [];
            window.WebSocket = class extends WS {
                constructor(...args) {
                    super(...args);
                    window.__teamSocket = this;
                    this.addEventListener("error", () => console.error("TEST-SOCKET error"));
                    this.addEventListener("close", e => {
                        window.__closeCodes.push(e.code);
                        console.log("TEST-SOCKET close", e.code, e.reason, e.wasClean);
                    });
                    // Drop the receipt after the server has committed. The UI
                    // must reconcile via the new connection's first snapshot.
                    this.addEventListener("message", e => {
                        if (this.dropReceipt && JSON.parse(e.data).type === "action_result") {
                            this.dropReceipt = false;
                            this.dropped = true;
                            this.close(4100, "lost receipt");
                        }
                        if (this.dropped) e.stopImmediatePropagation();
                    });
                }
                // Hold the original browser frames until all four players have
                // clicked. This simulates latency without changing any payload.
                send(data) {
                    if (window.__holdOpening && JSON.parse(data).action === "mulligan") {
                        this.opening = data;
                        return;
                    }
                    super.send(data);
                }
                releaseOpening() {
                    window.__holdOpening = false;
                    super.send(this.opening);
                    delete this.opening;
                }
            };
        }""")
        query = urlencode(dict(room=room, seat=self.slot))
        fields = urlencode(dict(player_id=f"team-{room}-{self.slot}",
                                player_name=["甲一", "甲二", "乙一", "乙二"][self.slot], deck_code=DECK))
        await self.page.goto(f"{BASE}/game.html?{query}#{fields}", wait_until="domcontentloaded")
        if not self.expected_joins[0][1]:
            await self.page.locator("[data-room-ready]").wait_for()

    def expect_reconnect(self):
        self.current = None
        self.expected_joins.append((self.slot, True))

    async def reload(self):
        self.expect_reconnect()
        await self.page.reload(wait_until="domcontentloaded")

    async def click(self, name):
        await self.page.get_by_role("button", name=name, exact=True).click()

    async def consume(self):
        await self.click("一键消耗")
        confirm = self.page.get_by_role("button", name="确认消耗", exact=True)
        if await confirm.is_visible():
            while not await confirm.is_enabled():
                await self.page.locator(".payment-token:enabled").first.click()
            await confirm.click()

    async def sync(self, phase, rev, done=()):
        await self.page.wait_for_function("""([slot, phase, rev, done]) => {
            const app = window.__arcaneDebug, s = app?.gameState.value;
            return window.__teamSocket?.readyState === WebSocket.OPEN &&
                !document.querySelector(".connection-overlay") &&
                app?.mySlot.value === slot && s?.mode === "2v2" && s.players.length === 4 &&
                s.phase === phase && s.revision >= rev && !app.actionBusy.value &&
                done.every(i => s.mulligan_done[i]);
        }""", arg=[self.slot, phase, rev, done])
        assert self.joins == self.expected_joins, self.joins
        assert not self.errors, self.errors
        state = await self.page.evaluate("""() => {
            const s = window.__arcaneDebug.gameState.value;
            return [s.revision, s.turn_number, s.active_team, s.your_team, s.can_act];
        }""")
        assert not rev or state[0] == rev, state
        return Snapshot(*state)


async def reconnect_and_replace(seats, room, states):
    old = next(p for p in seats if states[p.slot].can_act)
    revision = states[0].revision
    old.expect_reconnect()
    await old.page.evaluate("window.__teamSocket.dropReceipt = true")
    await old.click("结束出牌")
    await asyncio.gather(*(p.sync("main", revision+1) for p in seats))
    assert await old.page.evaluate("window.__closeCodes") == [4100]
    assert old.actions == ["room_ready", "mulligan", "end_turn"], old.actions
    assert await old.page.get_by_role("button", name="继续出牌", exact=True).is_visible()

    # A second tab takes over this seat. Wait past the first automatic retry
    # and verify the displaced page cannot reclaim it in the background.
    page = await old.page.context.browser.new_page(viewport=old.page.viewport_size)
    replacement = Seat(old.slot, page, replacing=True)
    old.current = None
    try:
        await replacement.enter(room)
        await replacement.sync("main", revision+1)
        await old.page.wait_for_function("window.__closeCodes[1] === 4001")
        await old.page.get_by_text("此席位已在其他页面连接", exact=True).wait_for()
        await asyncio.sleep(1.2)
        await replacement.click("继续出牌")
        await asyncio.gather(*(p.sync("main", revision+2)
                               for p in [*seats, replacement] if p is not old))
        assert old.current is None and old.joins == old.expected_joins and not old.errors
        assert replacement.actions == ["resume_turn"], replacement.actions
        print("PASS reconnect and takeover", room, await old.page.evaluate("window.__closeCodes"), flush=True)
    finally:
        replacement.current = None
        await page.close()


async def play(seats, room, race):
    async def sync(phase, rev=0, done=()):
        states = await asyncio.gather(*(p.sync(phase, rev, done) for p in seats))
        print(phase, "revision", states[0].revision, "active", states[0].active_team, flush=True)
        assert all(s[:3] == states[0][:3] for s in states), states
        return states

    async def together(seats_to_click, button):
        await asyncio.gather(*(seats[i].click(button) for i in seats_to_click))

    await asyncio.gather(*(p.enter(room) for p in seats))
    await together(range(4), "准备")
    states = await sync("mulligan")
    if race:
        for p in seats:
            await p.page.evaluate("window.__holdOpening = true")
        await asyncio.gather(*(p.click("全部重抽" if p.slot % 2 else "保留手牌") for p in seats))
        for p in seats:
            opening = await p.page.evaluate("JSON.parse(window.__teamSocket.opening).expected_revision")
            assert opening == states[0].revision, opening
        await asyncio.gather(*(p.page.evaluate("window.__teamSocket.releaseOpening()") for p in seats))
        states = await sync("main", states[0].revision + 4, [0, 1, 2, 3])
        print("PASS simultaneous opening", room, flush=True)
        await reconnect_and_replace(seats, room, states)
        return
    await asyncio.gather(seats[0].click("保留手牌"), seats[1].click("全部重抽"))
    states = await sync("mulligan", states[0].revision + 2, [0, 1])
    await asyncio.gather(seats[0].reload(), seats[2].reload())
    await sync("mulligan", states[0].revision, [0, 1])
    assert not await seats[0].page.locator(".mulligan-panel").is_visible()
    await asyncio.gather(seats[2].click("全部重抽"), seats[3].click("保留手牌"))
    states = await sync("main", states[0].revision + 2)
    for turn in range(2):
        active = [i for i, s in enumerate(states) if s.can_act]
        assert len(active) == 2 and all(s.can_act == (s.team == s.active_team) for s in states), states
        await asyncio.gather(*(seats[i].consume() for i in active))
        states = await sync("main", states[0].revision + 2)
        if turn == 0:
            await asyncio.gather(*(seats[i].reload() for i in active))
            await sync("main", states[0].revision)
            idle = float(os.getenv("ARCANE_TEAM_IDLE_SECONDS", "95"))
            print("Idle", idle, flush=True)
            await asyncio.sleep(idle)
            await sync("main", states[0].revision)
        team = states[0].active_team
        await together(active, "结束出牌")
        states = await sync("main", states[0].revision + 2)
        assert team != states[0].active_team, states
    assert states[0].turn == 2, states
    for p in seats:
        assert p.actions == ["room_ready", "mulligan", "consume", "end_turn"], p.actions
    print("PASS", room, [p.joins for p in seats], flush=True)


async def match(browser, race):
    seats = []
    try:
        room = api("/api/room/create", {"mode": "2v2"})["room_id"]
        print("2v2 room", room, flush=True)
        for slot in range(4):
            page = await browser.new_page(viewport={"width": 1440, "height": 900})
            seats.append(Seat(slot, page))
        await play(seats, room, race)
    except Exception:
        for p in seats:
            print("seat", p.slot, list(p.frames), p.errors, flush=True)
        raise
    finally:
        for p in seats:
            p.current = None
        await asyncio.gather(*(p.page.close() for p in seats))


async def run():
    async with async_playwright() as pw:
        exe = os.getenv("ARCANE_CHROMIUM")
        if not exe and Path("/usr/bin/chromium").is_file():
            exe = "/usr/bin/chromium"
        browser = await pw.chromium.launch(executable_path=exe)
        try:
            await match(browser, race=True)
            await match(browser, race=False)
        finally:
            await browser.close()


if __name__ == "__main__":
    asyncio.run(run())
