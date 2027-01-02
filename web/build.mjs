// Builds the site into web/public from index.html, the application catalog,
// the recorded screens and the latest GitHub release. Needs Node 22 or later.
import { createHash } from "node:crypto";
import { cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";

const web = new URL("./", import.meta.url);
const read = (path) => readFileSync(new URL(path, web), "utf8");
const esc = (s) => s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

// The page offers the file of the latest release, with its own checksum.
async function latestRelease() {
  const latest = "https://github.com/cordya-ai/dots-rtx/releases/latest/download/dots-rtx.exe";
  const hop = await fetch(latest, { redirect: "manual" });
  const url = hop.headers.get("location") ?? "";
  const tag = url.match(/\/releases\/download\/([^/]+)\/dots-rtx\.exe$/)?.[1];
  const file = tag && (await fetch(url));
  if (!file?.ok) throw new Error(`The latest release has no dots-rtx.exe (${latest}). Attach it to the release and build again.`);
  const bytes = Buffer.from(await file.arrayBuffer());
  return {
    url,
    version: tag.replace(/^v/, ""),
    size: Math.round(bytes.length / 1048576),
    sha: createHash("sha256").update(bytes).digest("hex"),
  };
}

// Turns a recorded terminal screen into HTML with the same colors.
function screen(name) {
  let style = {};
  let html = "";
  for (const part of read(`screens/${name}.ansi`).trimEnd().split(/(\x1b\[[\d;]*m)/)) {
    const codes = part.match(/^\x1b\[([\d;]*)m$/)?.[1].split(";").map(Number);
    if (!codes) {
      if (!part) continue;
      const css = Object.entries(style).map(([k, v]) => `${k}:${v}`).join(";");
      // The font has no shape for these, so they get the width of one cell.
      const text = esc(part).replace(/[✓✗▶●○↑↓←→·…]/g, (c) => `<i>${c}</i>`);
      const solid = /^[▀▄█▌▉▊▋▍▎▏ ]+$/.test(part) && part.trim() ? ' class="solid"' : "";
      html += css && part.trim() + (style.background ?? "") ? `<span${solid} style="${css}">${text}</span>` : text;
      continue;
    }
    for (let i = 0; i < codes.length; i++) {
      const c = codes[i];
      if (c === 0) style = {};
      else if (c === 1) style["font-weight"] = 700;
      else if (c === 22) delete style["font-weight"];
      else if (c === 7) Object.assign(style, { color: "#0c0b16", background: "#f2f5ee" }); // the text cursor
      else if (c === 27) style = {};
      else if (c === 39) delete style.color;
      else if (c === 49) delete style.background;
      else if ((c === 38 || c === 48) && codes[i + 1] === 2) {
        const hex = codes.slice(i + 2, i + 5).map((n) => n.toString(16).padStart(2, "0")).join("");
        style[c === 38 ? "color" : "background"] = `#${hex}`;
        i += 4;
      } else throw new Error(`${name}: unknown terminal code ${c}`);
    }
  }
  return html;
}

const { groups, items } = JSON.parse(read("../internal/catalog/catalog.json"));
const label = { native: "Native ARM64", emulated: "Emulated", unverified: "Not verified" };
const count = (arch) => items.filter((it) => it.arch === arch).length;
const row = (it, name = it.name) =>
  `<li data-arch="${it.arch}"><span>${esc(name)}</span><span class="status ${it.arch}">${label[it.arch]}</span></li>`;

const byId = new Map(items.map((it) => [it.id, it]));
const pick = (ids) =>
  ids.map((id) => {
    if (!byId.has(id)) throw new Error(`index.html names ${id}, which is not in the catalog`);
    return row(byId.get(id));
  }).join("\n");

const catalog = groups.map((g) => {
  const own = items.filter((it) => it.group === g);
  return `<details><summary><span>${esc(g)}</span><span class="count">${own.length}</span></summary><ul class="apps">${own.map((it) => row(it)).join("")}</ul></details>`;
}).join("\n");

const release = await latestRelease();
const values = {
  VERSION: release.version, SIZE: release.size, SHA256: release.sha, URL: release.url,
  TOTAL: items.length, NATIVE: count("native"), EMULATED: count("emulated"), UNVERIFIED: count("unverified"),
  CATALOG: catalog,
};
const page = read("index.html")
  .replace(/\{\{screen ([\w-]+)\}\}/g, (_, n) => screen(n))
  .replace(/\{\{icon ([\w-]+)\}\}/g, (_, n) => read(`icons/${n}.svg`).trim())
  .replace(/\{\{pick ([\w -]+)\}\}/g, (_, ids) => pick(ids.trim().split(/\s+/)))
  .replace(/\{\{(\w+)\}\}/g, (all, k) => values[k] ?? (() => { throw new Error(`Unknown placeholder ${all}`); })());

const out = new URL("public/", web);
rmSync(out, { recursive: true, force: true });
mkdirSync(out);
// cordya.ai/dots-rtx shows this site, so everything lives under that path.
// The page is also at the root, for dots-rtx.vercel.app.
cpSync(new URL("static/", web), new URL("dots-rtx/", out), { recursive: true });
writeFileSync(new URL("dots-rtx/index.html", out), page);
writeFileSync(new URL("index.html", out), page);
console.log(`Site for Dots RTX ${release.version}, ${release.size} MB, sha256 ${release.sha}`);
