// Renders every route of the app on the server (no browser available here)
// and reports render errors plus React warnings such as unknown DOM props.
// Usage: node ssr-smoke.mjs <frontend dir>
import path from "node:path";
import { createRequire } from "node:module";
import fs from "node:fs";

const root = path.resolve(process.argv[2]);
const require = createRequire(path.join(root, "package.json"));
const { createServer } = require("vite");

const store = new Map([["token", "x.y.z"]]);
globalThis.localStorage = {
  getItem: (k) => (store.has(k) ? store.get(k) : null),
  setItem: (k, v) => store.set(k, String(v)),
  removeItem: (k) => store.delete(k),
};

const problems = [];
const origError = console.error;
const origWarn = console.warn;
let current = "";
console.error = (...a) => problems.push(`[${current}] error: ${a.map(String).join(" ").slice(0, 400)}`);
console.warn = (...a) => problems.push(`[${current}] warn: ${a.map(String).join(" ").slice(0, 400)}`);

const entry = path.join(root, "src", "__ssr_smoke_entry.jsx");
const vite = await createServer({ root, configFile: path.join(root, "vite.config.js"), server: { middlewareMode: true }, appType: "custom", logLevel: "error" });
try {
  fs.writeFileSync(entry, `
import { createElement as h } from "react";
import { renderToString } from "react-dom/server";
import { MemoryRouter } from "react-router";
import App from "App";
import { AuthContextProvider, MaterialUIControllerProvider } from "context";
export const render = (url) => renderToString(
  h(MemoryRouter, { initialEntries: [url] }, h(AuthContextProvider, null, h(MaterialUIControllerProvider, null, h(App))))
);
`);
  const { render } = await vite.ssrLoadModule(entry);
  const routes = ["/dashboard", "/tables", "/billing", "/rtl", "/notifications", "/profile", "/user-profile", "/user-management",
    "/authentication/sign-in", "/authentication/sign-up", "/auth/login", "/auth/register", "/auth/forgot-password", "/auth/reset-password"];
  for (const r of routes) {
    current = r;
    try {
      const html = render(r);
      origError(`${r}: ok (${html.length} bytes)`);
    } catch (e) {
      problems.push(`[${r}] THROW: ${e.stack?.split("\n").slice(0, 14).join(" | ")}`);
    }
  }
} finally {
  fs.rmSync(entry, { force: true });
  await vite.close();
}
const uniq = [...new Set(problems)];
origError(`\n${uniq.length} distinct problems`);
for (const p of uniq) origError(p);
