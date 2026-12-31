#!/usr/bin/env python3
"""Puts the website together: index.py <out> [--strict].

blocks.json is what the finder searches: what is built in, the blocks in
blocks/, and those in community.toml, fetched at their commit. In a block to
add, the first two comment lines are the title and what it does. A community
block that cannot be fetched is left out, or with --strict stops the build.
docs/ and legal.html are made from Markdown, see docs.py.
"""
import html
import json
import re
import shutil
import sys
import tomllib
import urllib.request
from pathlib import Path

import docs

web = Path(__file__).parent
site = "https://tuklu.github.io/nZlauncher"

# Entries that open a list have no name of their own. The first phrases are
# the ones shown, the rest come from the block.
lists = {
    "ask:undo": ("Undo", ["undo that", "put it back"]),
    "ask:again": ("Do it again", ["do that again", "a bit more"]),
    "ask:planned": ("What is planned", []),
    "ask:wallpaper": ("Wallpaper", []),
    "ask:shortcuts": ("Keyboard shortcuts", []),
    "ask:dnd": ("Do not disturb", ["do not disturb", "turn off notifications"]),
    "ask:workspace": ("Workspaces", ["go to workspace 3", "ws move 2"]),
    "ask:clipboard": ("Clipboard history", []),
    "ask:emoji": ("Emoji", ["emoji fire"]),
    "ask:files": ("Find files", ["pdfs from last week", "images in downloads", "videos bigger than 1gb"]),
    "ask:wifi": ("Wifi", ["wifi off"]),
    "ask:bluetooth": ("Bluetooth", ["bluetooth on"]),
    "ask:profile": ("Power profile", ["performance mode", "balanced power"]),
    "ask:brightness": ("Brightness", ["brightness 40%"]),
    "ask:nightlight": ("Nightlight", ["night light on"]),
    "ask:awake": ("Keep the screen on", ["keep awake for 2 hours"]),
    "ask:monitor": ("Monitor profiles", ["monitor"]),
    "ask:volume": ("Volume", ["volume 40%", "louder"]),
    "ask:audio": ("Sound output", []),
    "ask:processes": ("Kill a program", ["kill chrome"]),
    "ask:remind": ("Reminders and timers", ["remind me to call mom in 1h", "timer 5m"]),
}


def phrases(action: dict) -> list[str]:
    starts = [f"{word} ..." for word in action.get("words", []) if action.get("list", "").startswith("printf")]
    said = [re.sub(r"\{(\w+)\|\w+.*?\}", r"\1", say).replace("{minutes}", "30 minutes") for say in action.get("say", [])]
    return starts + [re.sub(r"\{.*?\}", "...", say) for say in said]


def built_in() -> list[dict]:
    found: dict[str, dict] = {}
    for file in sorted((web / "../internal/blocks/builtin").glob("*.toml")):
        for action in tomllib.loads(file.read_text())["action"]:
            title, first = lists.get(action["id"], (action.get("name"), []))
            if not title and action["id"].startswith("ask:"):
                continue
            title = title or phrases(action)[0].capitalize()
            entry = found.setdefault(action["id"], {"name": re.sub(r"\{.*?\}", "...", title), "say": [*first]})
            # "not turn off the screen" is how the engine reads "don't turn off the screen"
            said = [p.replace("not ", "don't ", 1) if p.startswith("not ") else p for p in phrases(action)]
            entry["say"] += [p for p in said if p not in entry["say"] and not (first and "..." in p)]
    return [entry for entry in found.values() if entry["say"]]


def to_add(text: str, file: str, url: str, **more: str) -> dict:
    lines = text.splitlines()[:2]
    if len(lines) < 2 or not all(line.startswith("# ") for line in lines):
        raise SystemExit(f"{file}: the first two lines have to be '# title' and '# what it does'")
    block = tomllib.loads(text)
    return {
        "name": lines[0][2:],
        "about": lines[1][2:],
        "file": file,
        "url": url,
        "needs": block.get("needs", []),
        "say": [p for action in block["action"] for p in phrases(action)],
        "code": text,
        **more,
    }


def included() -> list[dict]:
    return [to_add(file.read_text(), file.name, f"{site}/blocks/{file.name}") for file in sorted((web / "blocks").glob("*.toml"))]


def listed(copies: Path) -> list[dict]:
    copies.mkdir(exist_ok=True)
    entries = []
    taken = {file.name for file in (web / "blocks").glob("*.toml")}
    for block in tomllib.loads((web / "community.toml").read_text()).get("block", []):
        repo, commit, path = block["repo"], block["commit"], block["path"]
        if not (re.fullmatch(r"[\w.-]+/[\w.-]+", repo) and re.fullmatch(r"[0-9a-f]{40}", commit) and re.fullmatch(r"([\w-][\w.-]*/)*[a-z0-9_-]+\.toml", path)):
            raise SystemExit(f"community.toml: {repo}: needs owner/name, a full commit and the path of a .toml file")
        url = f"https://raw.githubusercontent.com/{repo}/{commit}/{path}"
        file = path.rsplit("/", 1)[-1]
        if file == "block.toml":
            raise SystemExit(f"community.toml: {repo}: only blocks that are one file can be listed, not a folder")
        if file in taken:
            raise SystemExit(f"community.toml: there is a block called {file} already")
        try:
            with urllib.request.urlopen(url, timeout=30) as reply:
                text = reply.read().decode()
        except OSError as problem:
            if "--strict" in sys.argv:
                raise SystemExit(f"community.toml: {url}: {problem}")
            print(f"left out {url}: {problem}", file=sys.stderr)
            continue
        taken.add(file)
        (copies / file).write_text(text)
        entries.append(to_add(text, file, url, repo=repo))
    return entries


def projects() -> str:
    return "\n".join(
        f'<li><h3><a href="{html.escape(p["url"])}">{html.escape(p["name"])}</a></h3><p>{html.escape(p["about"])}</p></li>'
        for p in tomllib.loads((web / "projects.toml").read_text())["project"])


out = Path(sys.argv[1])
shutil.copytree(web, out, dirs_exist_ok=True, ignore=shutil.ignore_patterns("*.py", "*.sh", "projects.toml", "community.toml", ".gitignore", "out", "page.html", "legal.md", "__pycache__"))
(out / "blocks.json").write_text(json.dumps(included() + listed(out / "listed") + built_in(), ensure_ascii=False))
page = out / "projects.html"
page.write_text(page.read_text().replace("<!-- projects.toml -->", projects()))

frame = (web / "page.html").read_text()
docs.build(out / "docs", frame)
legal = docs.render((web / "legal.md").read_text().splitlines(), "web")
(out / "legal.html").write_text(docs.fill(frame, "", "The legal bit, nZlauncher", "License, privacy and credits of nZlauncher.", f'<main id="main" class="docs alone"><article>{legal}</article></main>'))
