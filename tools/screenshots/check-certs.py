"""Browser test of devices that speak HTTPS only (DECISIONS §46), under the real CSP.

Needs the HTTPS simulator (127.0.0.14, "Front door", self-signed, redirects like
enhanced_security):

    SIM_TLS=1 SCRIPT=check-certs.py sh tools/screenshots/run.sh

Exit 1 when the device is not reached over HTTPS and pinned on first contact,
Settings → Security does not list the pin, switching pin-on-first-contact off
and forgetting the pin does not put the device in status certificate, the
Devices page does not offer Certificate… with the fingerprint, trusting it does
not bring the device online, its row is not of normal height (a global .login
style once made status pills a screen high), or the browser refuses anything because of the CSP.

Screenshots: /shots/certs-settings.png, certs-device.png, certs-dialog.png.
"""
import json
import sys
import time
import urllib.request

from playwright.sync_api import sync_playwright

B = "http://127.0.0.1:3082/"
IP = "127.0.0.14"
problems, csp = [], []


def check(ok, text):
    print(("ok   " if ok else "FAIL ") + text)
    if not ok:
        problems.append(text)


def api(path):
    with urllib.request.urlopen(B + "api/v1" + path, timeout=10) as r:
        return json.load(r)


def device():
    return next((d for d in api("/devices") if d["ip"] == IP), None)


def wait_for(cond, secs=40):
    end = time.time() + secs
    while time.time() < end:
        d = device()
        if d and cond(d):
            return d
        time.sleep(1)
    return device()


d = wait_for(lambda d: d["status"] == "online")
check(d is not None and d["status"] == "online" and d.get("https"), f"HTTPS device online over HTTPS: {d and (d['status'], d.get('https'))}")
pins = api("/certificates")
check(any(p["ip"] == IP for p in pins), f"pinned on first contact: {[p['ip'] for p in pins]}")

with sync_playwright() as p:
    br = p.chromium.launch()
    ctx = br.new_context(color_scheme="dark", viewport={"width": 1280, "height": 900}, locale="en-GB")
    ctx.add_init_script("try { localStorage.setItem('sl_noauth_dismissed', '1'); localStorage.setItem('lang', 'en') } catch (e) {}")
    pg = ctx.new_page()
    pg.on("console", lambda m: csp.append(m.text) if "Content Security Policy" in m.text or "Refused" in m.text else None)

    # Settings → Security: the device certificates section and the pinned one.
    pg.goto(B + "#/settings"); pg.wait_for_timeout(1500)
    pg.get_by_role("tab", name="Security").click()
    pg.wait_for_selector("#certAuto")
    check(pg.is_checked("#certAuto"), "pin on first contact is on by default")
    row = pg.locator("table.certs tbody tr", has_text=IP)
    check(row.count() == 1 and "Front door" in row.inner_text(), "the pin is listed with its device")
    pg.locator(".certs-settings").screenshot(path="/shots/certs-settings.png")

    # A CA that is no certificate is refused with a message.
    pg.fill("#certCA", "not a certificate")
    pg.locator(".certs-settings").get_by_role("button", name="Save").click(); pg.wait_for_timeout(800)
    err = pg.locator(".certs-settings .sec-error").inner_text()
    check("PEM" in err or "certificate" in err, f"a bad CA is refused: {err!r}")
    pg.fill("#certCA", "")

    # Ask first, and forget the pin: the device waits for the user.
    pg.uncheck("#certAuto")
    pg.locator(".certs-settings").get_by_role("button", name="Save").click(); pg.wait_for_timeout(800)
    check(api("/settings").get("tls", {}).get("askFirst") is True, "ask-first saved")
    row.get_by_role("button", name="Forget").click()
    pg.locator(".modal").get_by_role("button", name="Forget").click(); pg.wait_for_timeout(1000)
    check(pg.locator("table.certs tbody tr", has_text=IP).count() == 0, "forgotten pin left the list")
    d = wait_for(lambda d: d["status"] == "certificate")
    check(d and d["status"] == "certificate" and d.get("cert", {}).get("sha256"), f"device waits for its certificate: {d and d['status']}")
    sha = (d or {}).get("cert", {}).get("sha256", "")

    # Devices page: status, the Certificate… button, the dialog with the fingerprint, trust.
    pg.goto(B + "#/devices"); pg.wait_for_timeout(2000)
    tr = pg.locator("table.devices tbody tr", has_text="Front door")
    check("certificate" in tr.inner_text(), "status certificate in the table")
    tr.locator("td").nth(2).click(); pg.wait_for_timeout(500)
    tr.scroll_into_view_if_needed()
    pg.screenshot(path="/shots/certs-device.png")
    h_row = tr.evaluate("r => r.offsetHeight")
    check(h_row < 120, f"the row has a normal height: {h_row}px")
    btn = pg.get_by_role("button", name="Certificate…")
    check(btn.count() == 1 and btn.is_enabled(), "Certificate… offered for the selected device")
    btn.click(); pg.wait_for_selector(".modal .cert")
    shown = pg.locator(".modal .cert").inner_text()
    check(sha and sha in shown and "Shelly simulator" in shown, "dialog shows the fingerprint and subject")
    pg.locator(".modal").screenshot(path="/shots/certs-dialog.png")
    pg.locator(".modal").get_by_role("button", name="Trust").click()
    d = wait_for(lambda d: d["status"] == "online", 20)
    check(d and d["status"] == "online", f"online after trusting: {d and d['status']}")
    check(any(p["ip"] == IP and p["sha256"] == sha for p in api("/certificates")), "pinned after trusting")
    br.close()

check(not csp, f"no CSP refusals: {csp}")
print("FAILED: " + "; ".join(problems) if problems else "all ok")
sys.exit(1 if problems else 0)
