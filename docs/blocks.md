# Blocks

A block teaches nZlauncher something new to be asked for. It's a TOML file
with the things it can do and the ways people say them. The engine only
works out which one you meant.

nZlauncher ships with blocks for power, appearance, screen, sound, network,
system, files, the desktop and AI. Yours go in `~/.config/nzlauncher/blocks/`
and are read on the next keystroke, no restart.

```toml
# ~/.config/nzlauncher/blocks/coffee.toml
[[action]]
id = "coffee"
name = "Start the Coffee Machine"
icon = "󰅶"
cmd = "curl -fsS http://coffee.lan/on"
say = ["make coffee", "brew a coffee", "i need coffee"]
```

Now `could you make me a coffe pls` finds it.

It's the same `[[action]]` as in the [catalog](configuration.md#catalogtoml),
so `say` works there too. A block has a few fields more:

| Field | |
|---|---|
| `say` | phrases people use for it. Write a few real ones, not every variation |
| `open` | a query whose results answer it, instead of `cmd`: `open = "wifi"` |
| `terminal` | `true` runs `cmd` as a bash script in a terminal that waits at the end |
| `requires` | programs that have to be installed, or the entry is hidden |
| `desktop` | only on these: `["hyprland", "sway", "niri", "gnome", "kde"]` |

## Phrases

Word order, small typos and filler (`how do i`, `please`, `my`) don't
matter. Words that mean the same are one word: `laptop` and `computer`,
`display` and `screen`, `font` and `text`. Rare words count more than
common ones, and a word like `next` or `left` never decides on its own.

A phrase can take a value, which the command gets back:

```toml
say = ["shut down in {minutes}"]    # "turn it off in half an hour" gives 30
cmd = "shutdown +{minutes}"

say = ["install {rest}"]            # whatever is left of the sentence
cmd = "yay {rest}"                  # quoted for you, don't add quotes
```

## When nothing fits

`fallback = true` puts an entry below the web search for every sentence, with
what was typed as `{query}`:

```toml
[[action]]
id = "ask-notes"
name = "Search my notes: {query}"
cmd = "rg -i {query} ~/notes"
terminal = true
fallback = true
```

The built-in `ai` block does this for Claude, Codex or Gemini, whichever is
installed. Nothing is sent until you pick it. `nzlauncher blocks off ai`
drops it.

## The same thing on another machine

Give several entries one `id`. The first one that fits the machine is used:

```toml
[[action]]
id = "update"
name = "Update the System"
cmd = "sudo pacman -Syu"
requires = ["pacman"]
terminal = true
say = ["update the system", "install updates"]

[[action]]
id = "update"
name = "Update the System"
cmd = "sudo dnf upgrade"
requires = ["dnf"]
terminal = true
```

An action in your catalog wins over a block's with the same `id`, and the
block's phrases then lead to yours.

## Changing or removing a built-in block

A file with the same name replaces it. An empty one turns it off, which is
what this does:

```sh
nzlauncher blocks            # every block and whose it is
nzlauncher blocks off power
nzlauncher blocks on power
```

The built-in ones are in
[internal/blocks/builtin](../internal/blocks/builtin), copy one to start from.

A block with a mistake in it is left out, and `nzlauncher blocks` says what is
wrong. To see how close a sentence comes to each entry:

```sh
nzlauncher blocks try my screen is too bright
```

A block runs commands as you, so read one before you take it from someone
else.

For results that come from a program (a list of hosts, notes, containers),
write a [plugin](plugins.md) and point a block at it with
`open = "ssh {rest}"`.
