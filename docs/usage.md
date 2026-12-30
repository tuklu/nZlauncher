# Usage

## Opening it

`nzlauncher bar` toggles the launcher. If it's already open, running it again
closes it. You can prefill the query, which is handy for dedicated keys:

```sh
nzlauncher bar "power "
nzlauncher bar "clip "
nzlauncher bar "keys "
```

Other commands:

| Command | What it does |
|---|---|
| `nzlauncher bar [query]` | toggle the launcher with the face set in the config |
| `nzlauncher tui [query]` | run the terminal face in the current terminal |
| `nzlauncher gtk [query]` | open the GTK face directly |
| `nzlauncher query [text]` | print results as TSV (`id`, `cmd`, `display`), for scripts |
| `nzlauncher listen [--print]` | experimental: open it with what you say typed in, see [Voice](voice.md) |
| `nzlauncher voice setup` | download the speech model for that |
| `nzlauncher pick [-p prompt] [-i]` | dmenu replacement, see below |
| `nzlauncher dmenu [dmenu flags]` | drop-in for dmenu, rofi `-dmenu`, walker `--dmenu` |
| `nzlauncher wifi connect\|join\|disconnect\|list` | drive Wi-Fi from scripts |
| `nzlauncher tweak <setting> <value>` | power profile, do not disturb, nightlight, keep awake |

Every command takes `-h` or `--help`, and `nzlauncher help <command>` shows
the same. `nzlauncher --version` (`-V`) prints the version. The full
reference is the manual page, `man nzlauncher`.

## Command line

The command line follows the usual conventions, so it scripts like any
other tool:

- help goes to standard output and exits 0; a usage error prints what was
  wrong, the command's synopsis and a hint to standard error, and exits 2;
  a failure exits 1. `wifi join` adds 3 (cannot ask for a passphrase here)
  and 4 (the dialog was closed).
- `--` ends the options: `nzlauncher query -- --help` searches for "--help".
- `nzlauncher query` prints plain tab-separated lines, nothing else, so it
  pipes: `nzlauncher query volume 40 | head -1 | cut -f2 | sh`.

Tab completion comes for zsh, bash and fish, with the packages installing
them. It knows the commands, their arguments, power profiles, keep awake
holds and the Wi-Fi networks in range. Without a package:

```sh
nzlauncher completion zsh > ~/.local/share/zsh/site-functions/_nzlauncher
source <(nzlauncher completion bash)
nzlauncher completion fish > ~/.config/fish/completions/nzlauncher.fish
nzlauncher man | man -l -          # read the manual
```

## Keys

| Key | TUI | GTK |
|---|---|---|
| move | up/down, ctrl+p/n, ctrl+k/j | up/down |
| run | enter | enter, or click |
| clear | ctrl+u | |
| close | esc, ctrl+c | esc |

When you pick something, the launcher closes first and the command runs
after the window is gone. That keeps it out of screenshots, OCR and
color pickers, and actions that send keys to the active window hit the
right window.

## Empty query

The first screen shows 8 items: the ones you're most likely to want
right now, based on frequency, recency, time of day, what you just
launched, your network and the app you came from. On a fresh install
it's padded out with defaults.

## Searching

Typing ranks the catalog, installed apps and open windows together.
Every word you type has to match somewhere (name, keywords or group),
so `lib cal` finds LibreOffice Calc. Typos are forgiven, so `chromuim`
still finds Chromium (how much, see Sentences).

Apps are also searchable by what they are, not only their name.
Generic names, desktop keywords and categories are all indexed, so
`email` finds Thunderbird and `browser` finds Firefox.

Open windows show up next to the app, so typing `ghostty` gives you
both "switch to it" and "open another one".

Windows are found by what is in them: the title, short names for what it
shows (`yt` for YouTube, `gh` for GitHub, `vim` for nvim) and, for a
window with a process of its own, the programs running inside it. So
`switch to the workspace with my nvim`, `go to my yt window`, `take me to
youtube` or `where is nvim` focus that window, which takes you to its
workspace; the hint says which one. `ws 3` is still workspace 3.

An app that is already open lists its window first: picking it switches
there, and the app itself, one row down, opens another. A browser only
shows its visible tab in the window title, so a YouTube tab in the
background cannot be found.

Windows and the `ws` results work on Hyprland, sway and niri, through each
one's own socket. From a script: `nzlauncher ws 3` switches to workspace
3, `nzlauncher ws move 3` sends the focused window there, `nzlauncher focus
<id>` focuses a window by the id the compositor gives it.

Files show up too, without a prefix, when one matches strongly: its name
or a word in it starts with what you typed, or it's a file you open
often. At most two, and strong app matches keep the first places, so a
file comes first when nothing else fits and second or third when an app
does. Every word needs three letters for this, and the daemon has to be
running.

Type a group name to list it: `power`, `toggle`, `capture`, `info`, or
`apps` for every application.

## Prefix words

The first word can send the query to one provider:

| Type | You get |
|---|---|
| `wifi`, `net` | networks in range with signal, the radio toggle; known and open ones connect directly, a new secured one asks for the passphrase in a dialog (iwd, with zenity or kdialog; nzlauncher answers iwd as its agent, so the passphrase never reaches a command line), otherwise a terminal with the service's own tool asks. Works with iwd and NetworkManager |
| `bt`, `bluetooth` | paired devices and their connection state, power toggle |
| `audio`, `output` | output devices, current one marked |
| `vol 40`, `vol +10`, `volume` | set volume directly or by a step, presets, mute and unmute |
| `bright 60`, `bright -10`, `brightness` | backlight directly or by a step, presets |
| `ws 3`, `ws move 3` | jump to a workspace, or move the active window there |
| `monitor`, `display` | hyprmoncfg profiles and auto-detect |
| `kill chrom` | your processes sorted by CPU, pick to kill |
| `clip` | clipboard history, pick to copy again |
| `emoji fire` | 1,784 emoji, pick to copy |
| `file notes`, `f` | file search, reads the rest as a sentence (see below), recent files when empty; nothing found as typed tries one slip a word (`f invocie`), then the letters in order (`f cfgtoml`) |
| `keys vol`, `keybinds`, `keyboard shortcuts` | every Hyprland keybind, pick to run it |
| `wallpaper`, `wp` | images in the `wallpaper_dir` setting, pick to set |
| `transcode` | pick a media file, then a format and resolution |
| `dnd` | do not disturb on or off (mako, swaync, dunst) |
| `nightlight 3500`, `night` | warm the screen, or pick the temperature (hyprsunset) |
| `awake`, `caffeine` | keep awake in three strengths, for a while or until turned off: screen on (no lock, no blanking), no sleep (may lock, never suspends, lid included), everything on. `awake sleep 2h`, `awake all until 18:30`, `awake screen forever`; `awake off` shows what is held and lets it go |
| `profile`, `powermode` | power profiles, the current one marked (power-profiles-daemon, tlp-pd, tuned-ppd) |

A tweak that can't work on this machine says why instead of doing
nothing, for example power profiles with TLP but no `tlp-pd`. Keep awake
is held by the daemon, so it needs `nzlauncher serve` running. Screen on
needs something serving org.freedesktop.ScreenSaver (hypridle, KDE,
GNOME); no sleep needs logind. **Back to Normal** lets go of every hold and
picks the balanced power profile.

If a full TUI for that area is installed (impala, bluetui, wiremix,
btop, hyprmoncfg), the last entry opens it.

## Keybinds

`keys` lists every bind from `hyprctl binds`. Each one is labelled with
its `desc` if it has one, otherwise with what it runs.

Lua configs need extra work, because Hyprland reports every Lua bind as
an opaque callback. nZlauncher reads the `hl.bind(...)` calls in
`~/.config/hypr/*.lua` and matches them up by key combo:

- `hl.dsp.exec_cmd("brightness +5%")` shows and runs `brightness +5%`
- `hl.dsp.window.fullscreen(0)` shows `window.fullscreen(0)` and runs
  through `hyprctl eval`
- `function() actions.window_pop() end` shows `actions.window_pop()`
  and runs through `hyprctl eval`, with the file's `local x = require(...)`
  lines in scope

Two kinds can't be resolved, and you get a notification if you pick one:

- binds made in a loop, like `"SUPER + code:" .. i`
- functions that use a local helper defined in the same file

## Sentences

A fixed grammar, no AI involved, so the same words always do the same
thing in well under a millisecond. Word order doesn't matter, filler
words like `the`, `to`, `my` and `please` are dropped, common synonyms
mean the same (`disable` is `off`, `launch` is `open`, `louder` is
`volume up`), and typos in known words are fixed (`bluetoth`,
`brigthness`, `yesterdy`, `celcius`).

Typos are measured on a keyboard: a slip onto a neighbouring key
counts half an edit, a swap of two letters one. Words of 5 to 7 letters
may carry one edit, from 8 letters two, shorter words none (too many real
words sit one letter from `wifi` or `file`).

| Verb | Example |
|---|---|
| `set`, `change`, `make` | `set volume to 40%`, `set wallpaper to beach`, `set brightness 60` |
| volume, brightness | `volume up`, `volume down 10`, `brightness 40 percent`, `louder`, `dimmer`, `mute`, `unmute` |
| `open`, `launch`, `start` | `open thunderbird`, `open github.com` |
| on and off | `wifi off`, `turn bluetooth on`, `disable bluetooth`, `enable nightlight` |
| `connect`, `disconnect` | `connect mx master`, `disconnect home-5g` |
| `switch`, `go`, `focus` | `switch to workspace 3`, `go to firefox` |
| `find` | `find catalog` (file search) |
| `search`, `google` | `search rust traits` |
| `kill`, `stop`, `quit` | `kill chrome` |
| system | `turn on do not disturb`, `night light off`, `night light 3500`, `keep awake for 2 hours`, `keep the screen on`, `stay unlocked`, `don't sleep until 6pm`, `lock but don't sleep`, `keep the laptop on for 3h`, `keep everything on forever`, `allow sleep`, `back to normal`, `performance mode`, `power saver` |
| `remind`, `timer` | `remind me in 20 minutes to stretch`, `remind me to call mum in 1h`, `timer 5m`, `set a timer for half an hour` |

### Several things, and later

Join things with `and`, `then` or a comma, and one Enter does them in order.
Each part has to be clear on its own, or nothing is offered:

- `turn off wifi and lock the screen`, `volume 40, brightness 60`
- `turn off wifi and bluetooth`, `wifi and bluetooth off`

Add a time to do it later or for a while. This needs `systemd-run`:

| | |
|---|---|
| `lock the screen in 10 minutes`, `shut down at 11pm` | once, then |
| `dnd until 6`, `mute for an hour` | now, and back after. Only for what can be undone |
| `power saver when the battery is under 20` | looks at the battery every minute |

A bare `6` is the next six o'clock. `what is planned` lists what is waiting,
and Enter on one cancels it. Plans don't survive logging out.

`undo that` takes back the last thing that has a way back, for an hour after.
`do that again` and `a bit more` repeat the last one.

### Missing and extra spaces

`turnoff wifi`, `wi fi off` and `blue tooth` are read as meant. This only
happens when nothing is called what you typed. A word you have only started
works too: `turn off wi`, `how much disk sp`.

### Files

A sentence about files becomes a search of the file index, no syntax
to remember:

- `pdfs from last week`, `screenshots today`, `invoice docs bigger than 5mb`
- `images in downloads`, `go files in projects`, `big videos`, `small pngs from october`
- `report pdf since monday`, `music older than 1 year`, `tax pdf from 2025`, `recent files`

What it understands:

| Kind | Words |
|---|---|
| type | `pdf`, `docs`, `images`/`photos`/`pictures`, `screenshots` (also only in ~/Pictures/Screenshots), `videos`, `music`/`songs`/`audio`, `spreadsheets`, `slides`, `archives`, `ebooks`, `code`, `configs`, `fonts`, or an extension: `pngs`, `.go`, `go files` |
| when | `today`, `yesterday`, `this week`, `last month`, `last year`, `past week`, `past 3 days`, `september 2025`, `from june to august`, `between march and may 2025`, `2024 to 2025`, `2 weeks ago`, `monday`, `october`, `2026-10-01`, `in 2025`, `since ...`, `before ...`, `older than 1 year`, `newer than 3 days`, `recent` |
| size | `bigger than 5mb`, `over 1gb`, `> 200kb`, `under 1mb`, `between 1mb and 5mb`, `1-5gb`, `1 to 5 mb`, `big` (100 MB+), `huge` (1 GB+), `small` (under 1 MB) |
| where | `in downloads`, `on desktop`, `in documents`, `in <any folder in home>`, `in ~/some/path` |

Every other word has to appear in the file name, or in its folder path as
long as one of them is in the name: `f nzlauncher config` finds
config.toml under a nzlauncher folder. Ranking works like fzf: a word at
the start of the name beats one at a word start (after `-`, `_`, `.` or
at a capital), which beats one in the middle, and a name that is exactly
the word plus an extension beats them all. Files you open often, through
nzlauncher or any app that records recent files, rank above better
spelled ones. Then newest first, with your own files before those in
hidden folders and in build or vendor trees (`build`, `vendor`,
`third_party`, `dist`). "Last
week", "last month" and "last year" are the calendar period before this
one; "past week" and "past 3 days" count back from now. A search that
finds nothing says what it looked for, so you can tell a typo from an
empty month.

A type word on its own only counts in the plural: `screenshot` still
takes a screenshot, `screenshots` lists them. Words that are as often
part of a name only count as a type in the plural: `configs`, `books`,
`fonts` are types, `config`, `book`, `font` are words to find. An app whose name starts
with what you typed stays on top, so an app called Docs is still the
first hit for `docs`.

## Answers

Some queries are answered right away, as the first result. Enter copies
the value.

| Kind | Examples |
|---|---|
| units | `5 km to miles`, `72f in c`, `44 degrees celsius in fahrenheit`, `44 degrees`, `6 ft in cm`, `how many cm in 6 ft`, `1.5 gb to mib`, `2 cups to ml`, `100 kmh to mph` |
| currency | `100 usd to inr`, `$100 in inr`, `100$ in inr`, `100 dollars in rupees`, `50 euros to usd`, `100 usd inr` |
| time | `time in tokyo`, `tokyo time`, `time in japan`, `3pm in london`, `3pm london to new york`, `15:00 utc in ist` |
| dates | `days until christmas`, `days since 2026-01-01`, `in 30 days`, `10 days ago`, `today + 2 weeks`, `what day is 2026-12-25`, `week number`, a unix timestamp |

Degrees without a unit are the local one: Fahrenheit in the US and the
few other places that use it, Celsius elsewhere. That comes from
`LC_MEASUREMENT` when set, then the country of the system time zone,
then `LANG`, since plenty of people outside the US run en_US.

Units cover length, mass, volume, temperature, data (`gb` is 1000³,
`gib` 1024³), time, speed and area. Currencies are the ~30 the European
Central Bank publishes, by code or by name (`dollars`, `rupees`, `yen`);
the rates are refreshed by the daemon once a day and work offline. Places
are every city with its own time zone, every country, the common
abbreviations (`ist`, `pst`, `cet`) and a few big cities without a zone
(`delhi`, `san francisco`, `beijing`).

Some entries answer in place too: `how much battery is left`, `free disk
space`, `uptime`, `my ip`. Enter still does what the entry does.

## Fallbacks

When the query doesn't match anything well, these are added at the end:

- `5*8+2` gives `= 42`, enter copies it
- `github.com` opens in the browser
- `btop` (anything that's a binary on PATH) runs in a floating terminal
- anything else becomes a web search

## nzlauncher pick

A dmenu replacement for your own scripts. It reads lines from stdin,
shows them in fzf inside a floating ghostty window, and prints the
pick.

```sh
choice=$(printf 'one\ntwo\nthree\n' | nzlauncher pick -p "Number")
name=$(nzlauncher pick -i -p "Name" < /dev/null)    # -i returns typed text if nothing matches
```

The window class is `dev.tuklu.nzlauncher.pick`, so you can give it its own rules.

### dmenu mode

`nzlauncher dmenu` takes dmenu's flags, so scripts written for dmenu, rofi
`-dmenu` or walker `--dmenu` work unchanged. `-p` sets the prompt; look and
layout flags (`-l`, `-fn`, `-nb`, ...) are accepted and ignored. Enter prints
the selection, or what you typed when nothing matches, and cancelling exits 1.
Linked as `dmenu`, the binary behaves this way without the subcommand:

```sh
ln -s /usr/bin/nzlauncher ~/.local/bin/dmenu
```
