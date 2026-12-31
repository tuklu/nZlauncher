"""Turns ../docs into web pages, for index.py.

The README's table of docs gives the order, the names and what each page is for.
Reads the Markdown the docs use: headings, paragraphs, lists, tables, code, links.
"""
import html
import json
import re
import shutil
from pathlib import Path

root = Path(__file__).parent.parent
repo = "https://github.com/tuklu/nZlauncher"


def slug(title: str) -> str:
    """The anchor GitHub gives a heading."""
    return re.sub(r"[^\w\- ]", "", title.lower()).replace(" ", "-")


def link(target: str, home: str) -> str:
    if re.match(r"https?:|mailto:|#", target):
        return target
    path, _, anchor = target.partition("#")
    if path.endswith(".html"):
        return target
    if path.endswith(".md") and "/" not in path:
        return path[:-3] + ".html" + (anchor and "#" + anchor)
    place = (root / home / path).resolve()
    if not place.exists():
        raise SystemExit(f"{home}: {target} is not there")
    return f"{repo}/{'tree' if place.is_dir() else 'blob'}/dev/{place.relative_to(root)}"


def inline(text: str, home: str) -> str:
    made = []
    for part in re.split(r"(`[^`]+`)", text):
        if part.startswith("`") and len(part) > 1:
            made.append(f"<code>{html.escape(part[1:-1])}</code>")
        else:
            made.append(html.escape(part, quote=False))
    text = "".join(made)
    text = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", text, flags=re.S)
    text = re.sub(r"!\[([^\]]*)\]\((images/[^)\s]+)\)", r'<img src="\2" alt="\1" loading="lazy">', text)
    text = re.sub(r"\[([^\]]+)\]\(([^)\s]+)\)", lambda m: f'<a href="{link(m[2], home)}">{m[1]}</a>', text)
    return re.sub(r"&lt;(https?://[^\s&]+)&gt;", r'<a href="\1">\1</a>', text)


def code(lines: list[str]) -> str:
    said = "\n".join(html.escape(line, quote=False) for line in lines)
    said = re.sub(r"(?m)^(\s*#.*)$", r"<i>\1</i>", said)
    return f'<div class="code"><pre tabindex="0"><code>{said}</code></pre></div>'


def cells(row: str) -> list[str]:
    return [cell.strip().replace(r"\|", "|") for cell in re.split(r"(?<!\\)\|", row.strip().strip("|"))]


MARKER = re.compile(r"(- |\d+\. )")


def render(lines: list[str], home: str, tight: bool = False) -> str:
    made, i = [], 0
    while i < len(lines):
        line = lines[i]
        if not line.strip():
            i += 1
        elif line.startswith("```"):
            end = next(j for j in range(i + 1, len(lines)) if lines[j].startswith("```"))
            made.append(code(lines[i + 1:end]))
            i = end + 1
        elif heading := re.match(r"(#+) (.+)", line):
            level, title = len(heading[1]), heading[2]
            made.append(f'<h{level} id="{slug(title)}">{inline(title, home)}</h{level}>')
            i += 1
        elif line.startswith("|"):
            end = next((j for j in range(i, len(lines)) if not lines[j].startswith("|")), len(lines))
            head, body = cells(line), [cells(row) for row in lines[i + 2:end]]
            top = "<thead><tr>" + "".join(f"<th>{inline(c, home)}</th>" for c in head) + "</tr></thead>" if any(head) else ""
            rows = "".join("<tr>" + "".join(f"<td>{inline(c, home)}</td>" for c in row) + "</tr>" for row in body)
            made.append(f'<div class="table" tabindex="0"><table>{top}<tbody>{rows}</tbody></table></div>')
            i = end
        elif marker := MARKER.match(line):
            kind = "ul" if marker[0] == "- " else "ol"
            items: list[list[str]] = []
            while i < len(lines):
                start = MARKER.match(lines[i])
                if start and (start[0] == "- ") == (kind == "ul"):
                    deep = len(start[0])
                    items.append([lines[i][deep:]])
                elif lines[i].startswith(" " * deep) or (not lines[i].strip() and i + 1 < len(lines) and (lines[i + 1].startswith(" " * deep) or MARKER.match(lines[i + 1]))):
                    items[-1].append(lines[i][deep:])
                else:
                    break
                i += 1
            loose = any(not one.strip() for item in items for one in item)
            made.append(f"<{kind}>" + "".join(f"<li>{render(item, home, not loose)}</li>" for item in items) + f"</{kind}>")
        else:
            end = i + 1
            while end < len(lines) and lines[end].strip() and not re.match(r"```|#+ |\||- |\d+\. ", lines[end]):
                end += 1
            text = inline("\n".join(lines[i:end]), home)
            made.append(text if tight else f"<p>{text}</p>")
            i = end
    return "\n".join(made)


def pages() -> list[tuple[str, str, str]]:
    """(file, name, what it is for), as the README lists them."""
    found = re.findall(r"^\| \[(.+?)\]\(docs/(.+?)\.md\) \| (.+?) \|$", (root / "README.md").read_text(), re.M)
    missing = {file.stem for file in (root / "docs").glob("*.md")} ^ {file for _, file, _ in found}
    if missing:
        raise SystemExit(f"the README's table of docs and docs/ differ: {', '.join(sorted(missing))}")
    return [(file, name, about) for name, file, about in found]


def sections(file: str, name: str, body: str) -> list[dict]:
    """What the search looks through: a heading, and the words under it."""
    parts = re.split(r'<h[123] id="(.+?)">(.+?)</h[123]>', body)

    def plain(part: str) -> str:
        spaced = re.sub(r"</?(?:p|li|td|th|div|ul|ol)\b[^>]*>", " ", part)
        return html.unescape(re.sub(r"\s+", " ", re.sub(r"<[^>]+>", "", spaced))).strip()

    return [{"page": name, "title": plain(title), "url": f"{file}.html#{anchor}", "text": plain(text)}
            for anchor, title, text in zip(parts[1::3], parts[2::3], parts[3::3])]


def sentence(about: str) -> str:
    """Starts with a capital, unless it starts with a file name."""
    return about[0].upper() + about[1:] if about.split(",")[0].replace(" ", "").isalpha() else about


def fill(page: str, home: str, title: str, about: str, body: str) -> str:
    for name, text in (("title", html.escape(title)), ("about", html.escape(about)), ("body", body), ("home", home)):
        page = page.replace(f"<!-- {name} -->", text)
    return page


def build(out: Path, page: str) -> None:
    """page is the frame every page sits in."""
    out.mkdir(exist_ok=True)
    listed, index = pages(), []
    for i, (file, name, about) in enumerate(listed):
        body = render((root / "docs" / f"{file}.md").read_text().splitlines(), "docs")
        index += sections(file, name, body)
        side = "".join(f'<li><a href="{f}.html"{" aria-current=page" if f == file else ""}>{n}</a></li>' for f, n, _ in listed)
        inner = re.findall(r'<h2 id="(.+?)">(.+?)</h2>', body)
        on_page = "".join(f'<li><a href="#{a}">{re.sub("<[^>]+>", "", t)}</a></li>' for a, t in inner)
        before, after = listed[i - 1] if i else None, listed[i + 1] if i + 1 < len(listed) else None
        ways = (f'<a class="before" href="{before[0]}.html"><small>Before</small>{before[1]}</a>' if before else "") + (f'<a class="after" href="{after[0]}.html"><small>Next</small>{after[1]}</a>' if after else "")
        (out / f"{file}.html").write_text(fill(page, "../", f"{name}, nZlauncher docs", f"{name}: {about}.", f'''<div class="docs">
<aside><details class="menu" open><summary>All pages</summary>
<div class="search"><input type="search" placeholder="Search the docs" aria-label="Search the docs" autocomplete="off"><ul class="hits" hidden></ul></div>
<nav aria-label="Docs"><ul>{side}</ul></nav></details></aside>
<main id="main"><article>{body}</article>
<nav class="ways" aria-label="Next and before">{ways}</nav>
<p class="edit"><a href="{repo}/edit/dev/docs/{file}.md">Improve this page</a></p></main>
<nav class="toc" aria-label="On this page"><b>On this page</b><ul>{on_page}</ul></nav></div>'''))
    cards = "".join(f'<li><a href="{f}.html"><b>{n}</b><span>{html.escape(sentence(a))}</span></a></li>' for f, n, a in listed)
    (out / "index.html").write_text(fill(page, "../", "Docs, nZlauncher", "How to install, use and extend nZlauncher.", f'''<main id="main" class="docs-top"><div class="wrap">
<h1>Ask him how</h1>
<div class="search"><input type="search" placeholder="Search the docs" aria-label="Search the docs" autocomplete="off"><ul class="hits" hidden></ul></div>
<ul class="shelf">{cards}</ul></div></main>'''))
    shutil.copytree(root / "docs" / "images", out / "images", dirs_exist_ok=True)
    (out / "search.json").write_text(json.dumps(index, ensure_ascii=False))
