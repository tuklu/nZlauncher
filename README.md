# nZlauncher

A launcher for Linux. Type what you want in plain English and press Enter. It
finds apps, windows and files, answers questions, controls the system, and
learns what you use.

It runs on your machine and works offline. The only thing it downloads by
itself is currency rates, once a day, and you can turn that off. It doesn't
need AI. Voice and a local model are optional and experimental.

It is alpha software for Wayland: GNOME, KDE, COSMIC, Hyprland, sway, niri and
others. Some features need a certain desktop,
[see which](docs/desktops.md#what-works-where).

```
 ╭────────────────────────────────────────────────────────╮
 │ 󰍉  pdfs from last week bigger than 1mb                 │
 ╰────────────────────────────────────────────────────────╯
  ▌ 󰈦  invoice-march.pdf        ~/Downloads · 6d · 2.1 MiB
    󰈦  tax-2025.pdf             ~/Documents · 3d · 1.4 MiB
```

## What you can type

| | |
|---|---|
| Open things | `firefox`, `open github.com`, `go to my youtube window` |
| Find files | `pdfs from last week`, `invoice docs bigger than 5mb`, `images in downloads` |
| Change settings | `wifi off`, `louder`, `turn up the volume`, `my screen is too bright` |
| Do several things | `turn off wifi and lock the screen` |
| Do it later | `lock the screen in 10 minutes`, `mute for an hour` |
| Take it back | `undo that` |
| Get reminded | `remind me to call mom in 1h` |
| Get answers | `5 km to miles`, `100 usd to eur`, `time in tokyo`, `days until christmas`, `2+2` |

Word order doesn't matter and typos are fine. [Usage](docs/usage.md) has the
rest.

## What else it does

- With an empty box it lists what you are likely to open next. It goes by how
  often and how recently you used things, the time of day, the wifi you are on
  and the app you came from.
- You can teach it more. A [block](docs/blocks.md) is a small TOML file with a
  command and the ways people ask for it. The built-in features are blocks too,
  so you can change them or turn them off.
- It works with what you have: iwd or NetworkManager, mako or swaync or dunst,
  and so on. `nzlauncher setup show` prints what it found, and `config.toml`
  overrides it.
- It comes as a GTK4 window or a terminal UI, both with previews. Your own
  frontend can use it over a [socket](docs/protocol.md).

## Install

Arch:

```sh
paru -S nzlauncher-bin
systemctl --user enable --now nzlauncher
```

Other distros, with the prebuilt binaries:

```sh
curl -fsSL https://raw.githubusercontent.com/tuklu/nZlauncher/dev/install.sh | bash
```

Or build it. You need go, and the gtk4 and gtk4-layer-shell development files
for the GTK window:

```sh
git clone https://github.com/tuklu/nZlauncher && cd nZlauncher
CGO_ENABLED=0 go build -o ~/.local/bin/nzlauncher ./cmd/nzlauncher
go build -o ~/.local/bin/nzlauncher-gtk ./cmd/nzlauncher-gtk
```

Then:

1. Set a key that runs `nzlauncher bar`.
   [Desktops](docs/desktops.md#set-a-key) shows where on GNOME, KDE, COSMIC,
   Hyprland, sway and niri.
2. Without the Arch package, have `nzlauncher serve` start when you log in.
3. Run `nzlauncher setup` to pick the features, the window and the theme. The
   terminal UI needs ghostty, so choose GTK if you don't have it.

Some features need another program: cliphist and wl-clipboard for clipboard
history, power-profiles-daemon or tlp-pd for power profiles, grim and slurp for
screenshots.

## How it compares

| | nZlauncher | Vicinae | Walker | rofi, fuzzel |
|---|---|---|---|---|
| Learns your habits | time of day, wifi, the app you came from | launch history | launch history | launch history (drun) |
| Plain sentences | yes, any order, typos | no | no | no |
| File search | own index, sentences | indexed, full text | browser | no |
| System controls | wifi, bt, audio, power, dnd, nightlight | through extensions | a few providers | no |
| Extensions | scripts in any language | React, Raycast store | Elephant providers, menus | scripts, dmenu |
| Written in | Go | C++, Qt | Rust, GTK4 | C |

If you want Raycast's extensions, use Vicinae.

## Docs

| | |
|---|---|
| [Usage](docs/usage.md) | searching, prefix words, sentences, files, answers, fallbacks |
| [Configuration](docs/configuration.md) | config.toml, backends, commands, catalog, themes |
| [Desktops](docs/desktops.md) | setting a key, what works where, window rules |
| [Blocks](docs/blocks.md) | teaching it new things to be asked for |
| [Voice](docs/voice.md) | speaking instead of typing, experimental |
| [Plugins](docs/plugins.md) | writing your own providers |
| [How it works](docs/how-it-works.md) | routing, ranking, the file index, the learning model, speed |
| [Protocol](docs/protocol.md) | the daemon socket, for writing your own frontend |
| [Development](docs/development.md) | building, code layout, tests, releases |

## License

MIT
