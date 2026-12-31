import { lookAt } from "./kid.js";

const means = {
  network: "use the internet", files: "read your home folder", desktop: "use your windows, clipboard and notifications",
  power: "use system services", all: "run without the sandbox",
};
const filler = new Set("a an the my me i is it to of for in on do does can could would you please pls how what and with this that".split(" "));

const kid = document.querySelector(".kid");
const input = document.getElementById("ask");
const search = document.querySelector(".search");
const list = document.querySelector(".found");
const count = document.querySelector(".count");
const one = document.querySelector(".one");
const reply = await fetch("blocks.json");
const everything = (await reply.json()).map((entry) => ({ ...entry, texts: [entry.name, ...entry.say].map(words) }));
const kinds = {
  all: () => true, add: (entry) => entry.file, listed: (entry) => entry.repo, built: (entry) => !entry.file,
};

function words(text) {
  return text.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter((word) => word && !filler.has(word));
}

// one slip a word, two in a long one: missing, extra, wrong or swapped letters
function near(a, b) {
  const allowed = a.length < 4 ? 0 : a.length < 8 ? 1 : 2;
  if (!allowed || Math.abs(a.length - b.length) > allowed) return false;
  let before = [], row = Array.from({ length: b.length + 1 }, (_, j) => j);
  for (let i = 1; i <= a.length; i++) {
    const next = [i];
    for (let j = 1; j <= b.length; j++) {
      next[j] = Math.min(row[j] + 1, next[j - 1] + 1, row[j - 1] + (a[i - 1] !== b[j - 1]));
      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) next[j] = Math.min(next[j], before[j - 2] + 1);
    }
    before = row;
    row = next;
  }
  return row[b.length] <= allowed;
}

function score(asked, entry) {
  let best = 0;
  for (const text of entry.texts) {
    let hits = 0;
    for (const word of asked) {
      if (text.includes(word)) hits += 1;
      else if (text.some((other) => other.startsWith(word))) hits += .8;
      else if (text.some((other) => near(word, other))) hits += .7;
    }
    if (hits) best = Math.max(best, hits / asked.length + hits / (text.length + asked.length));
  }
  return best;
}

function element(name, props, ...children) {
  const made = Object.assign(document.createElement(name), props);
  made.append(...children);
  return made;
}


function mood(name) { kid.dataset.mood = name; }

function command(line) {
  return element("div", { className: "command" }, element("code", { tabIndex: 0 }, line), element("button", { type: "button" }, "Copy"));
}

const slug = (entry) => (entry.file ?? entry.name).replace(/\.toml$/, "").toLowerCase().replace(/[^a-z0-9]+/g, "-");

function row(entry) {
  const tag = entry.file ? element("span", { className: "add" }, "Add") : element("span", {}, "built in");
  const link = element("a", { className: "row", href: `#${slug(entry)}` }, element("b", {}, entry.name));
  if (entry.repo) link.append(element("span", {}, entry.repo.split("/")[0]));
  link.append(tag);
  return element("li", {}, link);
}

function details(entry) {
  const back = element("button", { type: "button", className: "back" }, "Back to the search");
  back.onclick = () => { location.hash = ""; show(); input.focus(); };
  const parts = [back, element("h2", { tabIndex: -1 }, entry.name)];
  if (entry.about) parts.push(element("p", {}, entry.about));
  parts.push(element("h3", {}, "Ways to ask"), element("ul", {}, ...entry.say.slice(0, 8).map((say) => element("li", {}, say))));
  if (!entry.file) return [...parts, element("p", {}, "This one comes with nZlauncher.")];
  const needs = entry.needs.map((need) => means[need]);
  parts.push(element("p", {}, needs.length ? `It will ask to ${needs.join(" and ")}.` : "It needs no permissions."));
  if (entry.repo) {
    parts.push(element("p", {}, "It lives in ", element("a", { href: `https://github.com/${entry.repo}` }, entry.repo), ", and this is the version we looked at."));
  }
  parts.push(command(`curl -fsSLO ${entry.url} && nzlauncher blocks add ${entry.file}`));
  parts.push(element("h3", {}, "What it runs"), element("pre", { tabIndex: 0 }, entry.code));
  return parts;
}

function find() {
  const asked = words(input.value);
  const kind = document.querySelector(".kinds :checked").value;
  const pool = everything.filter(kinds[kind]);
  const found = asked.length
    ? pool.map((entry) => [score(asked, entry), entry]).filter(([points]) => points >= .6).sort((a, b) => b[0] - a[0]).map(([, entry]) => entry)
    : pool;
  list.replaceChildren(...found.map(row));
  count.textContent = found.length === 1 ? "1 block" : `${found.length} blocks`;
  if (!found.length) {
    count.textContent = kind === "listed" && !asked.length ? "No one has listed a block yet. Yours could be first." : "Nothing here does that yet.";
    list.append(element("li", { className: "none" }, "You can teach him. ", element("a", { href: "#share" }, "Share a block"), " when it works."));
  }
  mood(!asked.length ? "calm" : found.length ? "grin" : "lost");
}

function show() {
  const name = location.hash.slice(1);
  if (name && document.getElementById(name)) return; // a link within the page
  const entry = everything.find((candidate) => slug(candidate) === name);
  search.hidden = Boolean(entry);
  one.hidden = !entry;
  if (!entry) return;
  one.replaceChildren(...details(entry));
  one.querySelector("h2").focus({ preventScroll: true });
  scrollTo(0, 0);
  mood("grin");
}

const pen = document.createElement("canvas").getContext("2d");
input.oninput = () => {
  find();
  const box = input.getBoundingClientRect();
  pen.font = getComputedStyle(input).font;
  lookAt(kid, box.left + 24 + Math.min(pen.measureText(input.value).width, box.width - 48), box.bottom);
};
for (const kind of document.querySelectorAll(".kinds input")) kind.onchange = find;
addEventListener("hashchange", show);
find();
show();
