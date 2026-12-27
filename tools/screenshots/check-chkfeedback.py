"""Browser test of the feedback of a checklist action (roadmap 3.1).

    SCRIPT=check-chkfeedback.py sh tools/screenshots/run.sh

Two devices with the same access point state, then AP: a confirmation names the
action and the devices; Cancel sends nothing; Apply sends one request, the
action buttons wait with a spinner while it runs (a second click sends nothing),
and a toast gives the result. Exit 1 on a problem or a console error (CSP).

Screenshots: /shots/chk-confirm.png, /shots/chk-busy.png, /shots/chk-done.png.
"""
import sys

from playwright.sync_api import sync_playwright

B = "http://127.0.0.1:3082/"
AP_COL = 8  # select, status, device, IP, then eco, led, logs, ble, ap
problems = []


def check(ok, text):
    print(("ok   " if ok else "FAIL ") + text)
    if not ok:
        problems.append(text)


with sync_playwright() as p:
    br = p.chromium.launch()
    ctx = br.new_context(color_scheme="dark", viewport={"width": 1920, "height": 1000})
    ctx.add_init_script("try { localStorage.setItem('sl_noauth_dismissed', '1'); localStorage.setItem('sl_lang', 'en') } catch (e) {}")
    pg = ctx.new_page()
    errors = []
    pg.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
    sent = []

    def slow(route):  # the action takes a while, as on real devices
        sent.append(route.request.post_data)
        pg.wait_for_timeout(1500)
        route.continue_()

    pg.route("**/api/v1/checklist/action", slow)

    pg.goto(B + "#/checklist")
    pg.wait_for_selector("table.checklist tbody tr", timeout=30000)
    pg.wait_for_function("() => !document.querySelector('table.checklist .spinner')", timeout=30000)
    if pg.locator(".banner.scope button").count():
        pg.locator(".banner.scope button").first.click()
        pg.wait_for_function("() => !document.querySelector('table.checklist .spinner')", timeout=30000)
    rows = pg.locator("table.checklist tbody tr")
    by_ap = {}
    for i in range(rows.count()):
        v = rows.nth(i).locator("td").nth(AP_COL).inner_text().strip()
        if v in ("✓", "✗"):
            by_ap.setdefault(v, []).append(i)
    pair = next((v for v in by_ap.values() if len(v) >= 2), None)
    check(pair is not None, f"two devices with the same AP state {by_ap}")
    if pair:
        rows.nth(pair[0]).locator("td").nth(2).click()
        rows.nth(pair[1]).locator("td").nth(2).click(modifiers=["Control"])
        ap = pg.locator(".toolbar button", has_text="AP").first

        ap.click()
        dlg = pg.locator(".modal").last
        dlg.wait_for(timeout=5000)
        text = dlg.inner_text()
        check("Access point" in text and "2 device" in text, f"confirmation names the action and the count: {text!r}")
        pg.screenshot(path="/shots/chk-confirm.png")
        dlg.locator("button", has_text="Cancel").click()
        pg.wait_for_timeout(500)
        check(not sent, "Cancel sends nothing")

        ap.click()
        dlg = pg.locator(".modal").last
        dlg.wait_for(timeout=5000)
        dlg.locator("button", has_text="Apply").click()
        pg.wait_for_selector(".toolbar button[aria-busy=true] .spinner", timeout=3000)
        check(pg.locator(".toolbar button", has_text="AP").first.is_disabled(), "AP waits while the action runs")
        check(pg.locator(".toolbar button", has_text="Eco").first.is_disabled(), "the other actions wait too")
        pg.screenshot(path="/shots/chk-busy.png")
        pg.locator(".toolbar button", has_text="AP").first.click(force=True)  # a second click on the waiting button
        toast = pg.locator(".toast.info")
        toast.wait_for(timeout=10000)
        check("2 ok, 0 failed" in toast.inner_text(), f"result toast: {toast.inner_text()!r}")
        pg.screenshot(path="/shots/chk-done.png")
        check(len(sent) == 1, f"one request ({len(sent)})")
        check(pg.locator(".toolbar button[aria-busy=true]").count() == 0, "the buttons are free again")

    check(not errors, f"no console errors (CSP): {errors}")
    br.close()

if problems:
    print("FAILED:", *problems, sep="\n  ")
    sys.exit(1)
print("all ok")
