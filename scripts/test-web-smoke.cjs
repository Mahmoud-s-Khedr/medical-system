// Requires two raw devices populated by nominal/fault MQTT replay and a running web app.
// PLAYWRIGHT_MODULE can point at a separately installed Playwright package.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || "playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const url = process.env.WEB_SMOKE_URL || "http://localhost:5173";
const api = process.env.WEB_SMOKE_API_URL || "http://localhost:8080";

(async () => {
  const browser = await chromium.launch({
    headless: true,
    ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {}),
    args: ["--no-sandbox"],
  });
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    const errors = [];
    page.on("pageerror", (e) => errors.push(String(e)));
    await page.addInitScript(() => {
      const Original = window.WebSocket;
      window.__testSockets = [];
      window.WebSocket = class extends Original {
        constructor(...args) { super(...args); window.__testSockets.push(this); }
      };
    });
    await page.goto(url);
    await page.getByRole("heading", { name: "Raw-derived monitoring", exact: true }).waitFor();
    await page.waitForFunction(() => document.querySelectorAll("select option").length >= 3);
    const loaded = () => page.waitForFunction(() =>
      [...document.querySelectorAll("svg path")].length === 3 &&
      [...document.querySelectorAll("svg path")].every(p => p.getAttribute("d")?.length > 5));
    await loaded();
    assert.match(await page.locator("main").innerText(), /History/);
    assert.equal(await page.getByText("Clinical Alerts", { exact: true }).count(), 0);
    assert.equal(await page.getByText("Blood Oxygen (SpO2)", { exact: true }).count(), 0);
    const ids = await page.locator("select option").evaluateAll(options => options.map(o => o.value).filter(Boolean));
    const current = await page.locator("select").inputValue();
    const selected = ids.find(id => id !== current);
    await page.selectOption("select", selected);
    const devices = await (await fetch(`${api}/api/v1/derived/devices`)).json();
    const session = devices.find(d => d.device_id === selected).session_id;
    await page.waitForFunction(s => document.querySelector("main").innerText.includes(s), session);
    await loaded();
    const disconnect = () => page.evaluate(() => window.__testSockets.forEach(s => s.close()));
    await disconnect();
    await page.waitForFunction(() => document.querySelector("main").innerText.includes("closed"));
    await page.waitForFunction(() => window.__testSockets.some(s => s.readyState === WebSocket.OPEN));
    await loaded();

    // The wire contract supports trustworthy observation time. Exercise source-age
    // and invalid-signal display without assigning an invented clock to real raw data.
    let fixture = "stale";
    await page.route(`${api}/api/v1/derived/devices`, async route => {
      const data = devices.map(d => ({ ...d, latest: d.latest.map(r => ({
        ...r, observed_at: new Date(Date.now() - (fixture === "stale" ? 6000 : 0)).toISOString(),
        state: fixture === "stale" ? "usable" : "unavailable",
        reasons: fixture === "stale" ? [] : ["leads_off"],
      })) }));
      await route.fulfill({ json: data });
    });
    await disconnect();
    await page.waitForFunction(() => document.querySelector("main").innerText.includes("stale"));
    assert.ok((await page.locator("main article").allTextContents()).every(text => text.includes("--")));
    fixture = "invalid";
    await disconnect();
    await page.waitForFunction(() => document.querySelector("main").innerText.includes("leads_off"));
    assert.ok((await page.locator("main article").allTextContents()).every(text => text.includes("--")));
    await page.getByRole("button", { name: "Supplied vitals", exact: true }).click();
    await page.getByText("Blood Oxygen (SpO2)", { exact: true }).waitFor();
    await page.getByRole("button", { name: "Raw-derived monitoring", exact: true }).click();
    await loaded();
    await page.setViewportSize({ width: 390, height: 844 });
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "horizontal overflow");
    if (process.env.WEB_SMOKE_SCREENSHOT_DIR) {
      fs.mkdirSync(process.env.WEB_SMOKE_SCREENSHOT_DIR, { recursive: true });
      await page.screenshot({ path: path.join(process.env.WEB_SMOKE_SCREENSHOT_DIR, "raw-monitor-narrow.png"), fullPage: true });
    }
    assert.deepEqual(errors, []);
    console.log("PASS: raw default, REST loading, traces, device/session isolation, reconnect, source-age staleness, invalid signal, supplied-vitals separation, narrow layout, no runtime errors");
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
