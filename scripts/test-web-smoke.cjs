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
    const deviceSelect = page.getByRole("combobox", { name: "Device", exact: true });
    await deviceSelect.getByRole("option", { name: "smoke-nominal", exact: true }).waitFor({ state: "attached" });
    await deviceSelect.getByRole("option", { name: "smoke-faults", exact: true }).waitFor({ state: "attached" });
    const loaded = async () => {
      for (const channel of ["ECG", "PPG IR"]) {
        const chart = page.getByRole("img", { name: new RegExp(`^${channel} · baseline-removed counts,`) });
        await chart.waitFor();
        await page.waitForFunction(svg => svg.querySelector("path")?.getAttribute("d")?.length > 5,
          await chart.elementHandle());
      }
    };
    await loaded();
    await page.getByRole("heading", { name: "Five-minute acquisition trends", exact: true }).waitFor();
    assert.equal(await page.getByText("Latest recorded", { exact: true }).count(), 3);
    assert.equal(await page.getByText("Clinical Alerts", { exact: true }).count(), 0);
    assert.equal(await page.getByText("Blood Oxygen (SpO2)", { exact: true }).count(), 0);
    const ids = await deviceSelect.locator("option").evaluateAll(options => options.map(o => o.value).filter(Boolean));
    const current = await deviceSelect.inputValue();
    const selected = ids.find(id => id !== current);
    await deviceSelect.selectOption(selected);
    const devices = await (await fetch(`${api}/api/v1/derived/devices`)).json();
    const session = devices.find(d => d.device_id === selected).session_id;
    await page.waitForFunction(s => document.querySelector("main").innerText.includes(s), session);
    await loaded();
    const disconnect = () => page.evaluate(() => window.__testSockets.forEach(s => s.close()));
    await disconnect();
    await page.waitForFunction(() => document.querySelector("main").innerText.includes("closed"));
    await page.waitForFunction(() => window.__testSockets.some(s => s.readyState === WebSocket.OPEN));
    await loaded();

    // Old recorded measurements stay visible; invalid signals hide their values.
    let fixture = "recorded";
    const observedAt = "2000-01-01T00:00:00Z";
    await page.route(`${api}/api/v1/derived/devices`, async route => {
      const data = devices.map(d => ({ ...d, latest: d.latest.map(r => ({
        ...r, observed_at: observedAt, value: 72,
        state: fixture === "recorded" ? "usable" : "unavailable",
        reasons: fixture === "recorded" ? [] : ["leads_off"],
      })) }));
      await route.fulfill({ json: data });
    });
    await disconnect();
    await page.waitForFunction(timestamp => {
      const cards = [...document.querySelectorAll("main article")];
      return cards.length === 3 && cards.every(card => card.textContent.includes(timestamp) && card.querySelector("p.text-3xl")?.textContent.trim().startsWith("72"));
    }, observedAt);
    fixture = "invalid";
    await disconnect();
    await page.waitForFunction(() => {
      const cards = [...document.querySelectorAll("main article")];
      return cards.length === 3 && cards.every(card => card.textContent.includes("leads off") && card.querySelector("p.text-3xl")?.textContent.trim().startsWith("--"));
    });
    await page.getByRole("button", { name: "Pause charts", exact: true }).click();
    const paths = await page.locator('svg[role="img"] path').evaluateAll(ps => ps.map(p => p.getAttribute("d")));
    await disconnect();
    await page.waitForFunction(() => window.__testSockets.some(s => s.readyState === WebSocket.OPEN));
    assert.deepEqual(await page.locator('svg[role="img"] path').evaluateAll(ps => ps.map(p => p.getAttribute("d"))), paths);
    await page.getByRole("button", { name: "Resume charts", exact: true }).click();
    await page.getByRole("button", { name: "Diagnostics", exact: true }).click();
    await page.getByRole("button", { name: "Fit visible data", exact: true }).click();
    assert.equal(await page.getByRole("img", { name: /^PPG RED · original counts,/ }).count(), 1);
    await page.getByRole("button", { name: "Monitoring", exact: true }).click();
    await loaded();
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
    console.log("PASS: raw default, REST loading, traces, device/session isolation, reconnect, recorded measurement age, invalid signal, pause/resume, diagnostics, supplied-vitals separation, narrow layout, no runtime errors");
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
