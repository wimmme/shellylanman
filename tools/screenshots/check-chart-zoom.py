"""Browser test of zooming and panning on the Charts page (chartjs-plugin-zoom), under the real CSP.

    SCRIPT=check-chart-zoom.py sh tools/screenshots/run.sh

Exit 1 when dragging does not zoom and pause, the wheel zooms while live or does not while
paused, resume does not go back to the whole range, or a finger does not move the chart on a phone.

The range is read from the times under the chart, as the canvas draws them.
Screenshots: /shots/chart-live.png, chart-zoomed.png, chart-phone-moved.png.
"""
import sys

from playwright.sync_api import sync_playwright

B = "http://127.0.0.1:3082/"
problems = []

# Keeps the times (the ticks of the x axis) of the last frame of every canvas.
RECORD = """
try { localStorage.setItem('sl_noauth_dismissed', '1') } catch (e) {}
const P = CanvasRenderingContext2D.prototype, clear = P.clearRect, fill = P.fillText;
P.clearRect = function (...a) { if (a[2] >= this.canvas.clientWidth) this.canvas.__times = []; return clear.apply(this, a); };
P.fillText = function (s, ...a) { if (/^\\d+:\\d\\d:\\d\\d/.test(s)) (this.canvas.__times ||= []).push(s); return fill.call(this, s, ...a); };
"""


def check(ok, text):
    print(("ok   " if ok else "FAIL ") + text)
    if not ok:
        problems.append(text)


def secs(s):
    h, m, x = s.split(":")
    return int(h) * 3600 + int(m) * 60 + float(x)


class Charts:
    def __init__(self, pg, dev):
        self.pg = pg
        pg.goto(B + "#/charts?ids=" + dev)
        self.canvas = pg.locator(".chart-box canvas")
        self.canvas.wait_for(timeout=10000)
        self.pause = pg.locator(".chart-toolbar button[aria-pressed]").nth(1)
        pg.wait_for_timeout(5000)
        self.canvas.scroll_into_view_if_needed()
        self.box = self.canvas.bounding_box()

    def at(self, fx, fy=0.4):
        return self.box["x"] + self.box["width"] * fx, self.box["y"] + self.box["height"] * fy

    def times(self):
        self.pg.wait_for_timeout(600)
        return self.canvas.evaluate("c => c.__times || []")

    def span(self):
        t = self.times()
        return (secs(t[-1]) - secs(t[0])) % 86400 if len(t) > 1 else 0

    def paused(self):
        return self.pause.get_attribute("aria-pressed") == "true"


with sync_playwright() as p:
    br = p.chromium.launch()
    errors = []

    def context(**kw):
        ctx = br.new_context(color_scheme="dark", locale="nl-BE", **kw)  # 24-hour times
        ctx.add_init_script(RECORD)
        pg = ctx.new_page()
        pg.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
        pg.on("pageerror", lambda e: errors.append(str(e)))
        pg.goto(B + "#/devices")
        pg.wait_for_timeout(1500)
        return ctx, pg

    ctx, pg = context(viewport={"width": 1440, "height": 900})
    dev = pg.evaluate("fetch('api/v1/devices').then(r => r.json()).then(l => l.find(d => d.status === 'online' && (d.meters || []).length)?.id)")
    pg.wait_for_timeout(45000)  # enough readings for a range to zoom into
    c = Charts(pg, dev)
    live = c.span()
    check(live > 20 and not c.paused(), f"live, {live:.0f} s shown")
    pg.screenshot(path="/shots/chart-live.png")

    # Live: the wheel does nothing.
    pg.mouse.move(*c.at(0.5))
    pg.mouse.wheel(0, -300)
    s = c.span()
    check(s >= live - 1 and not c.paused(), f"live: the wheel does not zoom ({s:.0f} s)")

    # Dragging zooms to the dragged part and pauses.
    pg.mouse.move(*c.at(0.4))
    pg.mouse.down()
    for i in range(1, 11):
        pg.mouse.move(*c.at(0.4 + 0.03 * i))
        pg.wait_for_timeout(20)
    pg.mouse.up()
    dragged = c.span()
    check(0 < dragged < live * 0.6, f"dragging zooms in ({live:.0f} -> {dragged:.1f} s)")
    check(c.paused(), "and pauses")
    before = c.times()
    pg.wait_for_timeout(5000)
    check(c.times() == before, "the zoomed part holds still while readings come in")
    pg.screenshot(path="/shots/chart-zoomed.png")

    # Paused: the wheel zooms out and in.
    pg.mouse.move(*c.at(0.5))
    for _ in range(3):
        pg.mouse.wheel(0, 120)
        pg.wait_for_timeout(100)
    out = c.span()
    check(out > dragged, f"paused: the wheel zooms out ({dragged:.1f} -> {out:.1f} s)")
    for _ in range(3):
        pg.mouse.wheel(0, -120)
        pg.wait_for_timeout(100)
    s = c.span()
    check(0 < s < out, f"paused: and in ({out:.1f} -> {s:.1f} s)")

    # Resume: the whole range, live again.
    c.pause.click()
    s = c.span()
    check(not c.paused() and s >= live - 1, f"resume shows the whole range ({s:.0f} s)")
    first = c.times()
    pg.wait_for_timeout(8000)
    check(not c.paused() and c.span() >= s, f"and the chart runs on ({first[-1:]} -> {c.times()[-1:]})")

    # Another page and back: no errors from a destroyed chart.
    pg.click(".nav a[href='#/devices']")
    pg.wait_for_timeout(3000)
    ctx.close()

    # Phone: one finger sideways moves the chart back in time and pauses.
    ctx, pg = context(viewport={"width": 390, "height": 844}, has_touch=True, is_mobile=True)
    c = Charts(pg, dev)
    cdp = ctx.new_cdp_session(pg)

    def swipe(x0, y0, x1, y1):
        for i in range(11):
            x, y = c.at(x0 + (x1 - x0) * i / 10, y0 + (y1 - y0) * i / 10)
            cdp.send("Input.dispatchTouchEvent", {"type": "touchMove" if i else "touchStart", "touchPoints": [{"x": x, "y": y}]})
            pg.wait_for_timeout(30)
        cdp.send("Input.dispatchTouchEvent", {"type": "touchEnd", "touchPoints": []})

    first, width = c.times(), c.span()
    swipe(0.35, 0.4, 0.85, 0.4)
    moved = c.times()
    check(secs(moved[0]) < secs(first[0]), f"phone: one finger moves the chart back ({first[0]} -> {moved[0]})")
    check(c.paused() and c.span() <= width * 1.3, "phone: and pauses")
    pg.screenshot(path="/shots/chart-phone-moved.png")

    check(not errors, f"no errors in the console (CSP included) {errors}")
    br.close()

if problems:
    print("FAILED:", *problems, sep="\n  ")
    sys.exit(1)
print("all ok")
