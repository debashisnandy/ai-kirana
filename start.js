#!/usr/bin/env node
/**
 * Voice Book Keeper — Docker launcher (root)
 *
 * Spins up BOTH containers (backend + frontend) via docker compose
 * and waits until their localhost ports answer.
 *
 * Usage:
 *   node start.js              # build (cached) + up + wait healthy
 *   node start.js --build      # force rebuild before up
 *   node start.js --fresh      # docker compose down -v first, then up
 *   node start.js down         # stop containers (keep data volume)
 *   node start.js down --fresh # stop + delete data volume
 *   node start.js logs         # tail logs (Ctrl-C to stop)
 *   node start.js ps           # show container status
 *   node start.js test         # run backend + frontend tests in Docker
 *
 * Exposed on localhost:
 *   Frontend  http://localhost:5173
 *   Backend   http://localhost:8080  (/healthz, /graphql, /api/upload/chunk)
 *   Sign-in   no default account: scripts/dev-signup.sh <email> "<shop name>"
 *
 * No dependencies — Node 18+ only. Docker with Compose v2 required.
 */
"use strict";

const { spawn, spawnSync } = require("child_process");
const http = require("http");
const path = require("path");

const ROOT = __dirname;
const FRONTEND_URL = "http://localhost:5173";
const BACKEND_URL = "http://localhost:8080";
const TIMEOUT_MS = Number(process.env.START_TIMEOUT_MS || 120_000);

const args = process.argv.slice(2);
const cmd = ["down", "logs", "ps", "test"].includes(args[0]) ? args[0] : "up";
const forceBuild = args.includes("--build");
const fresh = args.includes("--fresh");

function run(command, argv, opts = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, argv, { cwd: ROOT, stdio: "inherit", ...opts });
    child.on("error", reject);
    child.on("close", (code) =>
      code === 0 ? resolve() : reject(new Error(`${command} ${argv.join(" ")} exited ${code}`)),
    );
  });
}

function compose(argv) {
  return run("docker", ["compose", ...argv]);
}

function checkDocker() {
  const v = spawnSync("docker", ["compose", "version"], { cwd: ROOT, encoding: "utf8" });
  if (v.status !== 0) {
    console.error("Docker Compose v2 not found. Install Docker Desktop / Docker Engine, then re-run: node start.js");
    process.exit(1);
  }
  console.log(`✔ ${String(v.stdout || "docker compose").trim()}`);
}

function get(url) {
  return new Promise((resolve) => {
    const req = http.get(url, (res) => {
      res.resume();
      resolve(res.statusCode >= 200 && res.statusCode < 400);
    });
    req.on("error", () => resolve(false));
    req.setTimeout(3000, () => { req.destroy(); resolve(false); });
  });
}

async function waitHealthy(label, url) {
  const deadline = Date.now() + TIMEOUT_MS;
  process.stdout.write(`Waiting for ${label} ${url} `);
  while (Date.now() < deadline) {
    if (await get(`${url}/healthz`)) { console.log(" ✔ healthy"); return; }
    process.stdout.write(".");
    await new Promise((r) => setTimeout(r, 2000));
  }
  console.log("");
  throw new Error(`${label} did not become healthy within ${TIMEOUT_MS / 1000}s — check: docker compose logs`);
}

async function up() {
  checkDocker();
  if (fresh) { console.log("Fresh start: removing containers + data volume…"); await compose(["down", "-v"]); }
  if (forceBuild) { console.log("Building images…"); await compose(["build"]); }
  console.log("Starting backend (:8080) + frontend (:5173)…");
  await compose(forceBuild ? ["up", "-d"] : ["up", "-d", "--build"]);
  await compose(["ps"]);
  await waitHealthy("backend", BACKEND_URL);
  await waitHealthy("frontend", FRONTEND_URL);
  console.log("\nVoice Book Keeper is up (Docker):");
  console.log(`  Frontend  ${FRONTEND_URL}   ← open this in your browser`);
  console.log(`  Backend   ${BACKEND_URL}/graphql`);
  console.log('  Sign-in   no default account: scripts/dev-signup.sh <email> "<shop name>"');
  console.log("\nStop:  node start.js down    Logs:  node start.js logs    Tests:  node start.js test");
}

async function main() {
  if (cmd === "down") { checkDocker(); await compose(fresh ? ["down", "-v"] : ["down"]); return; }
  if (cmd === "logs") { checkDocker(); await compose(["logs", "-f"]); return; }
  if (cmd === "ps") { checkDocker(); await compose(["ps"]); return; }
  if (cmd === "test") {
    checkDocker();
    await compose(["--profile", "test", "run", "--rm", "backend-test"]);
    await compose(["--profile", "test", "run", "--rm", "frontend-test"]);
    console.log("✔ All Docker tests passed");
    return;
  }
  await up();
}

main().catch((err) => { console.error(`\n✖ ${err.message}`); process.exit(1); });
