// Tabs
const tabs = [...document.querySelectorAll("[role=tab]")];
function show(tab) {
  for (const t of tabs) {
    const on = t === tab;
    t.setAttribute("aria-selected", on);
    t.tabIndex = on ? 0 : -1;
    document.getElementById(t.getAttribute("aria-controls")).hidden = !on;
  }
}
show(tabs[0]);
tabs.forEach((t, i) => {
  t.addEventListener("click", () => show(t));
  t.addEventListener("keydown", (e) => {
    const to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    const next = tabs[(to + tabs.length) % tabs.length];
    show(next);
    next.focus();
  });
});

// Application search
const search = document.getElementById("search");
const chips = [...document.querySelectorAll("[data-filter]")];
const groups = [...document.querySelectorAll("#catalog details")];
function find() {
  const words = search.value.toLowerCase().split(/\s+/).filter(Boolean);
  const arch = chips.find((c) => c.getAttribute("aria-pressed") === "true").dataset.filter;
  const active = words.length > 0 || arch !== "";
  let total = 0;
  for (const g of groups) {
    const name = g.querySelector("summary span").textContent.toLowerCase();
    let n = 0;
    for (const li of g.querySelectorAll("li")) {
      const text = name + " " + li.firstElementChild.textContent.toLowerCase();
      li.hidden = !((!arch || li.dataset.arch === arch) && words.every((w) => text.includes(w)));
      if (!li.hidden) n++;
    }
    g.hidden = n === 0;
    g.open = active && n > 0;
    g.querySelector(".count").textContent = n;
    total += n;
  }
  document.getElementById("none").hidden = total > 0;
  document.getElementById("found").textContent = active ? `${total} found` : "";
}
search.addEventListener("input", find);
chips.forEach((c) => c.addEventListener("click", () => {
  chips.forEach((o) => o.setAttribute("aria-pressed", o === c));
  find();
}));

// Copy buttons
document.querySelectorAll("[data-copy]").forEach((b) => b.addEventListener("click", async () => {
  const label = b.getAttribute("aria-label");
  try {
    await navigator.clipboard.writeText(b.previousElementSibling.textContent);
    b.dataset.copied = "Copied";
  } catch {
    b.dataset.copied = "Press Ctrl+C";
    getSelection().selectAllChildren(b.previousElementSibling);
  }
  b.setAttribute("aria-label", b.dataset.copied);
  setTimeout(() => { delete b.dataset.copied; b.setAttribute("aria-label", label); }, 2000);
}));

// A release published after this page was built replaces the version, the link
// and the checksum together. Without an answer the page keeps what it has.
fetch("https://api.github.com/repos/cordya-ai/dots-rtx/releases/latest")
  .then((r) => (r.ok ? r.json() : Promise.reject()))
  .then((rel) => {
    const file = rel.assets.find((a) => a.name === "dots-rtx.exe");
    const sha = file?.digest?.match(/^sha256:([0-9a-f]{64})$/)?.[1];
    if (!sha) return;
    const put = (sel, text) => document.querySelectorAll(sel).forEach((el) => { el.textContent = text; });
    document.querySelectorAll("[data-download]").forEach((a) => { a.href = file.browser_download_url; });
    put("[data-version]", rel.tag_name.replace(/^v/, ""));
    put("[data-size]", Math.round(file.size / 1048576));
    put("[data-sha]", sha);
  })
  .catch(() => {});
