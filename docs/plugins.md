# Plugins

A plugin is any executable in `~/.config/nzlauncher/providers.d/`. The file
name is the prefix word. Type `pass github` and nZlauncher runs
`providers.d/pass github`.

To ship one with phrases of its own, put the command in a
[block](blocks.md#a-list-of-results) instead.

## Contract

- Input: everything after the prefix word comes in as `$1`. It's an
  empty string when you've only typed the word.
- Output: one result per line on stdout, three tab-separated fields:

  ```
  id<TAB>command<TAB>display text
  ```

  `id` is what learning is stored under, so keep it stable for the same
  thing. `command` runs with `sh -c` when picked. `display text` is
  shown as is, so put a glyph at the start if you want an icon.
- A line with an empty `id` is something else the result above it can do. Tab
  shows those in the launcher:

  ```
  pass:mail<TAB>pass -c mail<TAB>mail
  <TAB>xdg-terminal-exec pass edit mail<TAB>Edit
  ```
- Lines with fewer than three fields are skipped.
- A non-zero exit shows no results, and neither does taking over 3 seconds.
- The file has to be executable (`chmod +x`). Directories and
  non-executable files are ignored.

Built-in prefix words and sentence verbs (`open`, `set`, `find`, ...)
are checked first, so a plugin called `wifi` or `find` never runs.

Picks from a plugin are logged and learned like everything else. The
usual fallbacks (calculator, web search, ...) are added after your
results.

The script runs on every keystroke, so keep it fast. If the data is
slow to get, cache it.

## Examples

pass entries, pick to copy the password:

```sh
#!/usr/bin/env bash
# ~/.config/nzlauncher/providers.d/pass
set -euo pipefail
cd "${PASSWORD_STORE_DIR:-$HOME/.password-store}"
find . -name '*.gpg' | sed 's|^\./||; s|\.gpg$||' | grep -i -- "${1:-}" | head -30 |
while read -r entry; do
    printf 'pass:%s\tpass -c %q\t󰌾  %s\n' "$entry" "$entry" "$entry"
done
```

SSH hosts from your config, pick to open one in a terminal:

```sh
#!/usr/bin/env bash
# ~/.config/nzlauncher/providers.d/ssh
set -euo pipefail
awk '/^Host / && $2 !~ /[*?]/ { print $2 }' ~/.ssh/config | grep -i -- "${1:-}" |
while read -r host; do
    printf 'ssh:%s\txdg-terminal-exec ssh %q\t󰣀  %s\n' "$host" "$host" "$host"
done
```

Not bash only. Same thing in Python:

```python
#!/usr/bin/env python3
# ~/.config/nzlauncher/providers.d/proj
import pathlib, sys

query = sys.argv[1].lower() if len(sys.argv) > 1 else ""
for d in sorted((pathlib.Path.home() / "Development").iterdir()):
    if d.is_dir() and query in d.name.lower():
        print(f"proj:{d.name}\txdg-open {d}\t  {d.name}")
```

## Test it without the launcher

```sh
~/.config/nzlauncher/providers.d/ssh prod      # raw plugin output
nzlauncher query ssh prod                         # what the launcher will show
```

## When to write a built-in instead

To reach a plugin with a sentence, point a [block](blocks.md) at it. If it
should ship with nZlauncher, or needs to be part of the sentence
grammar (`turn off ...`, `set ...`), it has to be Go code. See
[Development](development.md).
