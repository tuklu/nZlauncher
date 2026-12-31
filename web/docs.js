// The docs: a search over every heading, copy buttons, and the list of pages open where there is room.
const menu = document.querySelector(".menu");
if (menu) {
  const roomy = matchMedia("(min-width: 52.01rem)");
  const fit = () => { menu.open = roomy.matches; };
  roomy.addEventListener("change", fit);
  fit();
}

for (const block of document.querySelectorAll(".code")) {
  const button = Object.assign(document.createElement("button"), { type: "button", textContent: "Copy" });
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(block.querySelector("code").textContent);
      button.textContent = "Copied";
    } catch {
      getSelection().selectAllChildren(block.querySelector("code"));
      button.textContent = "Ctrl+C";
    }
    setTimeout(() => { button.textContent = "Copy"; }, 1800);
  });
  block.append(button);
}

const search = document.querySelector(".search");
if (search) {
  const input = search.querySelector("input"), hits = search.querySelector(".hits");
  let loading;
  const index = () => loading ??= fetch("search.json").then((reply) => {
    if (!reply.ok) throw new Error(`search.json: ${reply.status}`);
    return reply.json();
  }).catch((problem) => {
    loading = undefined; // the next keystroke tries again
    throw problem;
  });

  // every word has to be there; one in a title is worth more than one in the text
  const find = (sections, asked) => {
    const words = asked.toLowerCase().split(/\s+/).filter(Boolean);
    return sections.map((one) => {
      const title = `${one.page} ${one.title}`.toLowerCase(), text = one.text.toLowerCase();
      let score = 0;
      for (const word of words) {
        if (title.includes(word)) score += one.title.toLowerCase().startsWith(word) ? 12 : 8;
        else if (text.includes(word)) score += 1;
        else return { score: 0 };
      }
      return { one, score, at: Math.max(0, text.indexOf(words[0])) };
    }).filter((hit) => hit.score).sort((a, b) => b.score - a.score).slice(0, 8);
  };

  const show = async () => {
    const asked = input.value.trim();
    if (!asked) { hits.hidden = true; return; }
    const found = find(await index(), asked);
    if (asked !== input.value.trim()) return;
    hits.replaceChildren(...found.map(({ one, at }) => {
      const link = Object.assign(document.createElement("a"), { href: one.url });
      const from = at > 40 ? one.text.indexOf(" ", at - 40) + 1 : 0;
      link.append(Object.assign(document.createElement("b"), { textContent: one.title === one.page ? one.page : `${one.page}: ${one.title}` }),
        Object.assign(document.createElement("span"), { textContent: one.text.slice(from, from + 90) }));
      const row = document.createElement("li");
      row.append(link);
      return row;
    }));
    if (!found.length) {
      const row = document.createElement("li");
      row.append(Object.assign(document.createElement("p"), { textContent: "Nothing about that. Try another word." }));
      hits.append(row);
    }
    hits.hidden = false;
  };
  input.addEventListener("focus", () => index().catch(() => {}));
  input.addEventListener("input", show);
  search.addEventListener("keydown", (event) => {
    const links = [...hits.querySelectorAll("a")], here = links.indexOf(document.activeElement);
    if (event.key === "Escape") { hits.hidden = true; input.focus(); }
    else if (event.key === "Enter" && event.target === input && links[0] && !hits.hidden) links[0].click();
    else if (event.key === "ArrowDown") (links[here + 1] ?? links[0])?.focus();
    else if (event.key === "ArrowUp") (links[here - 1] ?? input).focus();
    else return;
    event.preventDefault();
  });
  document.addEventListener("click", (event) => { if (!search.contains(event.target)) hits.hidden = true; });
  hits.addEventListener("click", (event) => { if (event.target.closest("a")) hits.hidden = true; });
  document.addEventListener("keydown", (event) => {
    if (event.key === "/" && !event.target.closest("input, textarea")) { event.preventDefault(); if (menu) menu.open = true; input.focus(); }
  });
}
