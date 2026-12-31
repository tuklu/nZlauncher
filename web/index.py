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


def phrases(action: dict) -> list[str]:
    starts = [f"{word} ..." for word in action.get("words", []) if action.get("list", "").startswith("printf")]
    said = [re.sub(r"\{(\w+)\|\w+.*?\}", r"\1", say) for say in action.get("say", [])]
    return starts + [re.sub(r"\{.*?\}", "...", say) for say in said]


def built_in() -> list[dict]:
    found: dict[str, dict] = {}
    for file in sorted((web / "../internal/blocks/builtin").glob("*.toml")):
        for action in tomllib.loads(file.read_text())["action"]:
            entry = found.setdefault(action["id"], {"name": "", "say": [], "in": file.stem})
            entry["name"] = entry["name"] or action.get("name", "")
            entry["say"] += [p for p in phrases(action) if p not in entry["say"]]
    for entry in found.values():
        name = entry["name"] or re.sub(r" on$", "", (entry["say"] or [""])[0]).capitalize()
        entry["name"] = re.sub(r"\{.*?\}", "...", name)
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
