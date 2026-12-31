#!/usr/bin/env python3
"""Writes blocks.json, what the website searches: index.py <out>.

The built-in blocks come from the engine's own files, the ones to add from
blocks/, where the first two comment lines are the title and what it does.
"""
import json
import re
import sys
import tomllib
from pathlib import Path

web = Path(__file__).parent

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


def to_add() -> list[dict]:
    entries = []
    for file in sorted((web / "blocks").glob("*.toml")):
        text = file.read_text()
        title, about = (line.removeprefix("# ") for line in text.splitlines()[:2])
        block = tomllib.loads(text)
        entries.append({
            "name": title,
            "about": about,
            "file": file.name,
            "needs": block.get("needs", []),
            "say": [p for action in block["action"] for p in phrases(action)],
        })
    return entries


Path(sys.argv[1]).write_text(json.dumps(to_add() + built_in(), ensure_ascii=False))
