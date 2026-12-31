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
| `words` | open it when a query starts with one: `words = ["ssh"]` answers `ssh pi` |
| `list` | where the rows come from, see [below](#a-list-of-results) |
| `undo` | a sentence that takes it back: `undo = "lamp off"`. `undo that` and `until 6` need it |
| `actions` | what else it can do, shown on Tab: `actions = [{ name = "Copy", cmd = "..." }]`. They get the same slots as `cmd` |
| `tells` | a shell command whose first line is shown as the answer when the entry comes first. It gets a second at most |
| `steps` | sentences to do in order, instead of `cmd`, see [below](#a-routine) |
| `careful` | `true` for what can't be taken back: it only comes first when the sentence really says it |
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

Three more slots are worked out for you, wherever they are in the sentence:

| Slot | From | The command gets |
|---|---|---|
| `{level}` | `up`, `down 10`, `40%`, `half`, `mute` | `+5`, `-10`, `40`, `50`, `mute` |
| `{on\|off}` | `turn the lamp off`, `enable the lamp` | `on` or `off`, as `{choice}` |
| `{sentence}` | anything with the word in it | the whole sentence |

The choices can be any words, not only on and off:

```toml
[[action]]
id = "lamp"
name = "Lamp {choice}"
cmd = "lamp {choice}"
say = ["lamp {on|off}", "lamp {red|warm|white}"]
```

A phrase takes one slot.

## A list of results

`list` is a shell command that prints one result per line: an id, the command
to run and the text to show, with tabs between them. What follows the word is
`$1`. It runs in the blocks folder, so a script can sit beside its block. A line
without an id is [something else](plugins.md#contract) the row above it can do.

```toml
[[action]]
id = "hosts"
words = ["ssh"]
list = "./hosts.sh \"$1\""
say = ["log in to {rest}", "connect to the server {rest}"]
```

The format is the one [plugins](plugins.md) use. It runs on every keystroke,
so keep it fast: after 3 seconds it is stopped.

A name with an `@` is a list nZlauncher has: `@audio`, `@awake`, `@bluetooth`,
`@brightness`, `@clipboard`, `@dnd`, `@emoji`, `@files`, `@keys`, `@kill`,
`@monitor`, `@nightlight`, `@normal`, `@planned`, `@powermode`, `@remind`,
`@transcode`, `@volume`, `@wallpaper`, `@wifi`, `@workspace`, and `@undo` and
`@again` for what you ran last. The built-in blocks give them
their words, so yours can change those:

```toml
[[action]]
id = "net"
words = ["net", "internet"]
list = "@wifi"
say = ["internet {on|off}", "get me online"]
```

If two blocks have the same word, yours wins.

## A routine

`steps` are sentences, the same ones you would type:

```toml
[[action]]
id = "work"
name = "Work Mode"
steps = ["dnd on", "volume 20", "open thunderbird", "go to workspace 2"]
say = ["work mode", "time to work"]
undo = "dnd off and volume 50"
```

A block from someone else cannot have `steps` or `undo`: they would run
outside its sandbox.

Each step has to mean exactly one thing. A step that is only a guess stops the
routine there. `nzlauncher do "dnd on" "volume 20"` does the same from a
script or a keybind.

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

**Experimental:** with [Ollama](https://ollama.com) installed there is one more entry, `Work out
what this means`. A model on your machine rewords the sentence into one the
blocks know, and the launcher opens again with that. It
never writes a command and nothing runs until you press Enter. What you pick
is remembered, so the next time the model isn't needed. It never suggests what
can't be taken back, like a shutdown. It still guesses wrong at
times. Use a model of 4B or more, like [Qwen3 4B](https://ollama.com/library/qwen3)
(`ollama pull qwen3:4b`, about 5 GB of memory in use). A 1.5B one was wrong
too often. Another server or
model goes in `config.toml` under `[ai]`.

## Blocks to add

The [website](https://tuklu.github.io/nZlauncher/blocks.html) has a search over
what is built in and the blocks you can add. To share yours, start the file with
two comment lines, its title and what it does, and send a pull request that
does one of these:

- **Adds the file to [web/blocks](../web/blocks).** We look after it from there,
  and one that most people want can become built in.
- **Lists it in [web/community.toml](../web/community.toml).** The block stays in
  your repo, and we keep the link and the commit we looked at. For a new
  version, send the new commit.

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

`nzlauncher setup` has the same switches in a list. Blocks your distro ships
work the same way, see [Shipping a setup](configuration.md#shipping-a-setup).

The built-in ones are in
[internal/blocks/builtin](../internal/blocks/builtin), copy one to start from.

A block with a mistake in it is left out, and `nzlauncher blocks` says what is
wrong. To see how close a sentence comes to each entry:

```sh
nzlauncher blocks try my screen is too bright
```

A phrase with `{level}`, `{on|off}` or `{sentence}` shows as `fills`, with the
value it got.

## A block from someone else

A file you put in `blocks/` runs as you, with everything you can do. For one
you did not write:

```sh
nzlauncher blocks add ~/Downloads/weather        # a folder, or one .toml file
nzlauncher blocks allow weather network          # change your mind later
nzlauncher blocks remove weather
```

`add` prints every command it runs and asks for each thing it needs. It then
runs in a [bubblewrap](https://github.com/containers/bubblewrap) sandbox: it
sees installed programs and its own folder, not your files, your session, the
network or your environment variables. Without `bwrap` installed it doesn't
run.

| Permission | Opens |
|---|---|
| `network` | the internet, and servers on this computer |
| `files` | reading your home folder, private keys included. Never writing |
| `desktop` | windows, clipboard, notifications |
| `power` | system services: shut down, sleep, mounts |
| `all` | no sandbox |

`desktop` can start programs outside the sandbox through your session, so
give it only to a block you trust. `sudo` works only with `all`.

An added block can't take a word, a sentence or an entry from yours or the
built-in ones, and its results say which block they are from. It can fill the
search box only with one of its own words.
Adding it again installs the new version and asks again.

To make one to share, put a `block.toml` in a folder with the scripts it runs,
and say what it needs at the top:

```toml
needs = ["network"]

[[action]]
id = "weather"
words = ["weather"]
list = "./forecast.sh \"$1\""
```

A [plugin](plugins.md) you already have works too: point a block at it with
`open = "ssh {rest}"`.
