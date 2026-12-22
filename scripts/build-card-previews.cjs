// Run with Node and Playwright. The game itself has no build-time dependency.
const fs = require("node:fs");
const path = require("node:path");
const { createHash } = require("node:crypto");

const root = path.resolve(__dirname, "..");
const remote = process.argv[2] === "--github";
const source = path.resolve(process.argv[2] || path.join(root, "../ArcaneImages"));
const github = "https://raw.githubusercontent.com/Yifeeeeei/ArcaneImages/main/";
const dest = path.join(root, "web/assets/card-previews");
const cards = require("../data/supported_card_infos.json");
const cacheFile = path.join(root, "agent-data/card-preview-hashes.json");
const hash = data => createHash("sha256").update(data).digest("hex");
const cache = fs.existsSync(cacheFile) ? JSON.parse(fs.readFileSync(cacheFile, "utf8")) : {};
// Use the same supported paths as the game, even on a fresh deployment.
global.window = {};
require("../web/assets/card-art-index.js");
const drawings = window.ArcaneArtworkIndex;
delete global.window;
const jobs = [];
for (const kind of ["drawings", "output"]) {
  fs.mkdirSync(path.join(dest, kind), { recursive: true });
  for (const { number, output_path } of cards) {
    const file = kind === "drawings" ? drawings[number] : output_path.replaceAll("\\", "/");
    if (!/^\d{7}$/.test(number) || !file?.startsWith(kind + "/") || file.includes("..") ||
        file.includes("\\") || path.parse(file).name !== number)
      throw new Error(`Invalid ${kind} for ${number}`);
    const key = kind + "/" + number + ".webp";
    const output = path.join(dest, key);
    const input = remote ? github + file : path.join(source, file);
    const digest = remote ? null : hash(fs.readFileSync(input));
    const valid = cache[key] && fs.existsSync(output) && cache[key].preview === hash(fs.readFileSync(output));
    if (valid && digest && cache[key].source === digest) continue;
    jobs.push({ input, output, kind, key, digest, valid });
  }
}

function saveCache() {
  fs.mkdirSync(path.dirname(cacheFile), { recursive: true });
  const temp = cacheFile + "." + process.pid + ".tmp";
  fs.writeFileSync(temp, JSON.stringify(cache));
  fs.renameSync(temp, cacheFile);
}

// A remote build can span many requests. Revalidate only intact previews,
// retry temporary network failures, and keep successful work across restarts.
async function download(request, job) {
  const prior = cache[job.key];
  const etag = job.valid && prior.url === job.input && prior.etag;
  for (let attempt = 0; ; attempt++) {
    let response;
    try {
      response = await request.get(job.input, {
        timeout: 45000, headers: etag ? { "If-None-Match": etag } : {}
      });
      if (etag && response.status() === 304) return null;
      if (!response.ok()) throw new Error(`HTTP ${response.status()}`);
      const body = await response.body();
      job.digest = hash(body);
      job.etag = response.headers().etag;
      return body;
    } catch (err) {
      if (attempt >= 2 || response?.status() === 404)
        throw new Error(`${job.input}: ${err.message}`);
    } finally {
      await response?.dispose();
    }
    await new Promise(resolve => setTimeout(resolve, 1000 * (attempt + 1)));
  }
}

async function build() {
  if (!jobs.length) return console.log("All local card previews are current.");
  const { chromium } = require("playwright");
  const browser = await chromium.launch({ executablePath: process.env.ARCANE_CHROMIUM });
  const bytes = { drawings: 0, output: 0 };
  let next = 0, built = 0;
  async function worker() {
    const page = await browser.newPage();
    let body;
    await page.route("**/*", async route => {
      const id = new URL(route.request().url()).pathname.slice(1);
      if (!id) return route.fulfill({ contentType: "text/html", body: "<canvas></canvas>" });
      if (!/^\d+$/.test(id) || !jobs[id]) return route.abort();
      return route.fulfill(remote ? { body } : { path: jobs[id].input });
    });
    await page.goto("http://preview.test/");
    while (next < jobs.length) {
      const id = next++;
      const job = jobs[id];
      const { kind, output } = job;
      if (remote) {
        body = await download(page.request, job);
        if (!body) continue;
      }
      const data = await page.evaluate(async ({ id, kind }) => {
        const img = new Image();
        img.src = "/" + id;
        await img.decode();
        // Preserve the original aspect ratio and focal coordinates. Printed
        // cards need more pixels than crops to keep the rules legible.
        const limit = kind === "drawings" ? 480 : 640;
        const ratio = Math.min(1, limit / Math.max(img.naturalWidth, img.naturalHeight));
        const canvas = document.querySelector("canvas");
        canvas.width = Math.round(img.naturalWidth * ratio);
        canvas.height = Math.round(img.naturalHeight * ratio);
        const ctx = canvas.getContext("2d");
        ctx.imageSmoothingQuality = "high";
        ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
        return canvas.toDataURL("image/webp", kind === "drawings" ? 0.74 : 0.80);
      }, { id, kind });
      if (!data.startsWith("data:image/webp;base64,")) throw new Error("WebP encoder unavailable");
      const buf = Buffer.from(data.split(",")[1], "base64");
      bytes[kind] += buf.length;
      if (!fs.existsSync(output) || !fs.readFileSync(output).equals(buf)) {
        const temp = output + "." + process.pid + ".tmp";
        fs.writeFileSync(temp, buf);
        fs.renameSync(temp, output);
      }
      cache[job.key] = { source: job.digest, preview: hash(buf) };
      if (remote) Object.assign(cache[job.key], { url: job.input, etag: job.etag });
      built++;
      if (remote && built % 25 === 0) saveCache();
    }
  }
  try {
    await Promise.all(Array.from({ length: 4 }, worker));
    console.log(`${cards.length} cards, ${built} previews (bytes)`, bytes);
  } finally {
    await browser.close();
    saveCache();
  }
}

build().catch(error => { console.error(error); process.exitCode = 1; });
