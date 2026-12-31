# Configuration

Everything lives in `~/.config/nzlauncher/`. Missing files are written on first
run, and every file is checked for changes on each query, so edits apply
right away. No rebuild, no reload.

```
~/.config/nzlauncher/
  config.toml           settings, every one commented with its default
  catalog.toml          your static actions
  icons/nerd.toml       built-in icon library (copy it to make your own)
  theme/nz-tui.toml     TUI colors
  theme/nz-gtk.css      GTK styling
  blocks/               what it can be asked for, see blocks.md
  added/                blocks from someone else, access.toml says what each may do
  providers.d/          your own providers, see plugins.md
```

`nzlauncher setup` does the common ones for you: pick the blocks, the face and the
theme from a list. It changes nothing until Enter, and then only the lines and
files for what you changed.

## Shipping a setup

A distro or a desktop setup puts its own version of this folder in
`/etc/xdg/nzlauncher/` (or any other folder in `$XDG_CONFIG_DIRS`):

```
/etc/xdg/nzlauncher/
  config.toml           defaults, the user's config.toml goes over them line by line
  blocks/               more blocks, or other versions of the built-in ones
  theme/                the look when the user has no theme/ of their own
  themes/<name>/        more to pick from, nz-tui.toml and nz-gtk.css in each
```

Users turn these blocks off like the built-in ones, or replace them with a
file of the same name. Blocks from here are not sandboxed: whoever writes to
`/etc` already runs the machine.

## config.toml

Every setting is optional. The first run writes the file with each line
commented out and showing its default, so it doubles as the reference.

```toml
interface = "tui"       # face `nzlauncher bar` opens: tui | gtk
gtk_mode = "overlay"    # GTK face: overlay | window
icon_library = "nerd"   # TUI glyphs: icons/<name>.toml
theme = ""              # a folder in themes/, "" is theme/
error_sound = "off"     # Backspace on an empty box: off | system | a sound file

[wallpaper]
dir = "~/Pictures/Wallpapers"
cmd = "swaybg -m fill -i"   # the image path is appended

[search]
url = "https://www.google.com/search?q=%s"

[ai]                    # a model on this machine, for sentences nothing fits
url = "http://127.0.0.1:11434/v1"   # any OpenAI style API, this is Ollama's
model = ""              # "" is the first one installed

[providers]             # false turns one off everywhere
emoji = false

[fallbacks]             # what an unmatched query turns into
run = false             # calc, url, run, search
```

`error_sound` is off by default. `"system"` lets GTK ring the desktop's
bell, a path plays that file with pw-play, paplay or canberra-gtk-play.

`gtk_mode = "overlay"` is a layer-shell surface above everything, including
fullscreen windows; compositor layer rules apply to it. `"window"` is a
normal window, so window rules and animations apply.

A provider turned off disappears from its prefix word, from sentences that
use it and from the first view. The providers are `apps`, `windows`,
`bluetooth`, `wifi`, `audio`, `volume`, `brightness`, `monitor`,
`workspace`, `wallpaper`, `clipboard`, `emoji`, `files`, `keys`, `kill`,
`transcode`, `plugins` (everything in `providers.d/`), the system tweaks
`power`, `dnd`, `nightlight` and `awake`, and the inline answers `units`,
`currency`, `time` and `dates`.

`currency` is the only part that touches the network: the daemon fetches
the European Central Bank's reference rates from
[Frankfurter](https://frankfurter.dev) (open source, no key) once a day
into `~/.cache/nzlauncher/rates.json`. A query only reads that file, so
conversions work offline with the last rates, and the hint says how old
they are. `currency = false` stops the fetching too.

### Backends

What drives each part of the system is found from the running services,
not guessed from the distro: a Wi-Fi service on the system bus (iwd,
NetworkManager), the compositor from its socket variables, the power
daemon, the notification daemon by the name it reports. `nzlauncher setup show`
prints what it found, here on Arch with Hyprland:

```
compositor     hyprland
wifi           iwd
power          none found
notifications  mako
nightlight     hyprsunset
idle           hypridle
               TLP is installed: its tlp-pd package adds power profile switching
distro         arch
```

A power daemon that starts on demand counts as found unless its unit is
masked, and is named by what really serves the API (power-profiles-daemon,
tlp-pd or tuned-ppd). `idle` is whatever serves
`org.freedesktop.ScreenSaver`, which is what keep awake talks to.

When NetworkManager runs it is the one used for Wi-Fi, even when it drives
iwd underneath. `compositor` decides how windows and workspaces are handled: `hyprland`,
`sway` or `niri`, each over its own socket. `[backends]` overrides any of
them:

```toml
[backends]
wifi = "networkmanager"
```

On NixOS and ostree systems (Fedora Silverblue and friends) the setup is
marked immutable, and tweaks stay runtime changes.

The look comes from `theme/nz-gtk.css` and `theme/nz-tui.toml` when they
exist, otherwise the built-in theme. nZlauncher never writes into `theme/`,
so a desktop theme can link the whole directory in. To keep several, give each
a folder in `themes/` and name one with `theme = "..."`.

Before config.toml, settings lived in a `[settings]` block in catalog.toml.
That block is still read, and anything in config.toml takes precedence.

## catalog.toml

### Actions

Each `[[action]]` is one entry you can search for and run:

```toml
[[action]]
id = "lock"
name = "Lock Screen"
icon = ""
group = "power"
keywords = ["screen", "afk"]
cmd = "loginctl lock-session"
```

| Field | Required | |
|---|---|---|
| `id` | yes | what learning is stored under. Keep it stable. You can rename `name` freely and the history stays |
| `name` | yes | what's shown and matched first |
| `cmd` | yes | shell command run with `sh -c` when picked |
| `icon` | no | a Nerd Font glyph |
| `group` | no | shown as the badge on the right. Typing the group name lists the whole group |
| `keywords` | no | extra words to match on |
| `requires` | no | programs the command needs besides its first word, like `["hyprpicker"]` for `pkill hyprpicker \|\| hyprpicker -a` |
| `unless` | no | hide the entry when one of these is installed, for a fallback that gives way to a better tool: `unless = ["screenshot"]` |

An entry whose programs aren't installed is hidden rather than failing
when picked: the first word of `cmd` (past any `VAR=value`) and everything
in `requires` have to be on PATH. That's checked as you type, so a tool
installed later shows up within a minute.

The defaults include entries for helper scripts some setups have
(`screenshot`, `ocr`, `screenrecord`, `battery-status`). Screenshots, OCR
and recording also have a second, plain version on grim and slurp,
tesseract and wf-recorder, marked `unless` the script exists, so either
way there is one entry. Screenshots land in `$XDG_PICTURES_DIR/Screenshots`
and on the clipboard. Point `cmd` at whatever your system uses.

### Commands

What the built-in results run (volume, brightness, terminals, reminders,
opening apps and files) is settled in three steps:

1. **Yours:** the `[commands]` table in config.toml.
2. **Detected:** neZha's scripts when they are there (`osd`, `brightness`,
   `launch-tui`, `reminder`), otherwise the first installed of
   swayosd-client, wpctl, pactl for volume; swayosd-client, brightnessctl
   for brightness; xdg-terminal-exec, `$TERMINAL` or a known terminal;
   a systemd user timer with notify-send for reminders; `uwsm-app` when
   uwsm is installed.
3. **Fallback:** the plain command, or nothing when it can't work (no
   terminal means no terminal results).

```toml
[commands]
terminal = "foot -e {cmd}"
volume_up = "pamixer --increase {n}"
volume_down = "pamixer --decrease {n}"
open = "handlr open {target}"
```

| Key | Placeholders |
|---|---|
| `app` | `{cmd}`: the app's command line |
| `open` | `{target}`: a file or URL, quoted for you |
| `terminal` | `{cmd}`: what to run in it |
| `volume`, `volume_up`, `volume_down` | `{n}`: percent, always positive |
| `mute`, `unmute` | none |
| `brightness`, `brightness_up`, `brightness_down` | `{n}`: percent, always positive |
| `remind` | `{minutes}`, `{text}` (quoted for you) |

`nzlauncher setup show` lists every command and what decided it: `config.toml`,
the program it found, or `fallback`.

### Encrypting the catalog

The catalog is plain TOML by default. If it holds commands you want to keep
private,
`nzlauncher catalog encrypt` turns it into `catalog.toml.enc`
(AES-256-GCM), which only nzlauncher opens; a changed or damaged file is
refused, not misread. `nzlauncher catalog edit` opens it in `$EDITOR`,
decrypted to `$XDG_RUNTIME_DIR` (memory), and encrypts it again on save.
`nzlauncher catalog decrypt` goes back to plain text, and `status` says
which it is. A catalog linked in from a dotfiles repo is left alone:
encrypting the link would leave the repo's copy in plain text, so replace
the link with a copy first, or keep that machine's catalog plain.

The key comes from `[catalog] key` in config.toml:

| key | Where the key lives | Prompts | Who can read the catalog |
|---|---|---|---|
| `"file"` (default) | a key nzlauncher makes, `~/.local/share/nzlauncher/catalog.key` | never | anything running as you; not a copy of your config, a synced folder or a repo without the key file |
| `"file:<path>"` | the same, where you say (a USB stick) | never | the same, and nothing while the stick is out |
| `"keyring"` | gnome-keyring, KWallet or KeePassXC | the keyring's own, if locked | the same as a key file |
| `"op://vault/item/field"` | any secret in 1Password | 1Password's approval, once per daemon start | only what you approve |
| `"passphrase"` | in your head | once per daemon start | only you |

The daemon asks once and keeps the key in memory, so after that the
encrypted catalog is as quick as a plain one. Keep a copy of a key file:
nothing opens the catalog without it.

What encryption cannot do on Linux: a program running as you can do
whatever nzlauncher does without asking you, including starting it and
asking the daemon for results. So a key that needs no prompt protects the
catalog at rest (copies, sync, backups, other users), and only a key that
needs you (op, passphrase) keeps it from your own programs, at one prompt
per login. It is safer to keep secrets out of the catalog and read them when
a command runs, for example
`cmd = "op run -- deploy"` or `secret-tool lookup ...`.

## Icon libraries

The TUI shows a glyph next to each app. The glyphs come from an icon
library, a TOML file in `~/.config/nzlauncher/icons/`.

The built-in one is `nerd.toml`. It maps about 250 common apps (plus
common web apps like YouTube or Notion) and every freedesktop category
to Nerd Font glyphs, all checked against the Nerd Fonts 3.4 glyph list.

To use your own, create `~/.config/nzlauncher/icons/<name>.toml` and set
`icon_library = "<name>"`. You only need the entries you want to
change. Everything else falls back to the built-in set:

```toml
[apps]
thunderbird = "󰇮"
"org.gnome.Nautilus" = "󰉋"
"yt music" = "󰎆"

[categories]
Game = "󰊗"

[default]
app = "󰣆"
```

For each app, `[apps]` keys are tried in this order:

1. the desktop file id (`org.mozilla.Thunderbird`)
2. the last part of that id after the final dot (`thunderbird`)
3. the `Icon=` value. If it's a file path, the file name without the
   extension is used (`/path/YT Music.png` becomes `yt music`)
4. `StartupWMClass=`
5. the binary name from `Exec=`

Matching ignores case. If nothing in `[apps]` matches, the app's
categories are checked against `[categories]`. More specific
categories are tried first, so an app in `Network;Email;` gets the
Email glyph. If that fails too, `[default] app` is used.

`nerd.toml` in your config dir is a copy of the built-in, written
there as a reference. Editing it works, but it won't get new entries
when nZlauncher updates. A separate file of your own changes is easier
to keep around.

The GTK face doesn't use any of this. It shows icons from your GTK icon
theme.

Glyph search: <https://www.nerdfonts.com/cheat-sheet>

## TUI theme

`theme/nz-tui.toml` changes the terminal version. Colors can be an ANSI index
(`"0"` to `"15"`, which follows your terminal's palette), a 256-color index
(`"212"`) or hex (`"#89b4fa"`). These are all the keys with their defaults;
keep only the ones you change:

```toml
accent = "4"             # prompt icon, cursor, selection marker
text = ""                # result names
muted = "8"              # placeholder, footer, badges
border = "8"             # every border
icon = ""                # result icons
background = ""          # behind everything
selection_fg = "0"
selection_bg = "4"
selection_bold = true

# The search box. Borders are "rounded", "square", "thick", "double", "ascii",
# "line" (only a line below) or "none".
box = "rounded"
search = "top"           # "bottom" puts the best result right above the box
prompt_icon = "󰍉"
placeholder_text = "Search anything…"
cursor = "█"

# Around everything: a border of the same kinds, with a title in it.
frame = "none"
title = ""
margin = 1               # columns left free on both sides
header = ""              # text or ASCII art on top, may have several lines

# A result: {marker}, {n} (its number), {icon}, {name}, {badge}, and {gap},
# which takes the room that is left.
row = "{marker} {icon}  {name}{gap}{badge} "
marker = "▌"             # on the selected row, a space on the others
spacing = 0              # empty lines between results
empty = "nothing here, keep typing or esc"
convert = true           # a conversion as two halves

# {count}, {gap} and {more} (how to see what else a result can do), or "" for
# no footer.
footer = "{count}{gap}{more}↑↓ navigate   ↵ run   esc close"

# Files and images beside the list: "right", "left", "bottom" or "off".
preview = "right"
preview_size = 45        # percent, 20 to 70, of the width or at the bottom the height
preview_from = 72        # columns the terminal needs for it at the side

# A color for a kind of result, by the word in its badge column:
# [group.audio]
# color = "5"

[keys]
up = ["up", "ctrl+p", "ctrl+k"]
down = ["down", "ctrl+n", "ctrl+j"]
page_up = ["pgup"]
page_down = ["pgdown"]
run = ["enter"]
more = ["tab"]
close = ["esc", "ctrl+c"]
clear = ["ctrl+u"]
delete_word = ["ctrl+w"]
```

`nzlauncher pick` takes its colors from the same file. If the file has a
mistake, the default look opens and the footer says what's wrong.

Three examples. They don't come with it.

![A framed theme in red and gold with nZ in block letters on top](images/tui-ember.webp)

![A theme with double borders and space between the results](images/tui-cards.webp)

![A theme without boxes, the search line at the bottom and the results numbered upward](images/tui-prompt.webp)

This is all of the last one:

```toml
accent = "2"
muted = "8"
selection_fg = "2"
selection_bg = ""
box = "none"
search = "bottom"
margin = 1
prompt_icon = "❯"
placeholder_text = "..."
cursor = "▏"
marker = "❯"
row = "{marker} {n}  {name}  {badge}"
footer = ""
```

## GTK theme

A window theme is one to five files in `theme/`, and each works without the
others:

| File | What it changes |
|---|---|
| `nz-gtk.css` | colors, fonts, spacing, animations |
| `nz-gtk.toml` | size, place on the screen, list or grid |
| `nz-gtk.ui` | what's in the window and where |
| `nz-gtk-row.ui` | what's in a result |
| `nz-gtk-convert.ui` | what's in a conversion |

Leave the launcher open while you work on one: it changes when you save a file.
If a file has a mistake, the default is used for that part, and the empty
search box says what's wrong.

### Style

`nz-gtk.css` is plain GTK4 CSS. The classes are:

| Selector | What |
|---|---|
| `window.nz` | the window |
| `.nz-entry` | search box |
| `.nz-list` | result list |
| `.nz-list row`, `.nz-list row:selected` | each row |
| `.nz-list flowboxchild` | each result, when they are a grid |
| `.nz-audio`, `.nz-app`, `.nz-conversion` | a result by its kind, the word at its right end |
| `.nz-icon`, `.nz-glyph` | an icon, and one that is a character |
| `.nz-name` | result name |
| `.nz-badge` | group badge |
| `.nz-convert` | a conversion, shown as two halves |
| `.nz-from`, `.nz-arrow`, `.nz-to` | what you asked, the arrow, the answer |
| `.nz-preview`, `.nz-preview-text` | the pane beside the list for images and text |
| `window.nz-on-audio` | the window while a result of that kind is selected |
| `window.nz-empty`, `window.nz-nothing` | nothing typed, nothing found |
| `window.nz-more` | Tab was pressed: the list is what one result can do |
| `window.nz-open` | the window while it's on the screen |

Transitions and `@keyframes` work.

With only that file it can look like another program. These four are the same launcher with a different `nz-gtk.css`. They're examples
and don't come with it.

Dark, with a conversion in two tiles:

![A dark launcher with 100 USD in one tile and 94.37 EUR in the other](images/theme-halves.webp)

Square and monospace, to match a tiling setup:

![A dark blue launcher with square corners and a monospace font](images/theme-tiling.webp)

Light, with a big search box:

![A white launcher with a thin 100 USD and a bold 94.37 EUR](images/theme-paper.webp)

neZha's colors:

![A jade launcher with thick dark outlines and a yellow selected row](images/theme-firewheel.webp)

This is all of the square one:

```css
window.nz {
  background: #1a1b26;
  color: #a9b1d6;
  border: 2px solid #7aa2f7;
  border-radius: 0;
  font-family: "JetBrainsMono Nerd Font", monospace;
}
.nz-entry {
  font-size: 16px;
  margin: 16px 16px 8px;
  padding: 8px 12px;
  border: 1px solid #3b4261;
  border-radius: 0;
  background: none;
  box-shadow: none;
  outline: none;
  color: #c0caf5;
}
.nz-entry image {
  color: #7aa2f7;
}
.nz-list {
  background: none;
  color: inherit;
  margin: 0 16px 16px;
}
.nz-list row {
  padding: 7px 12px;
  border-radius: 0;
  border-left: 3px solid transparent;
}
.nz-list row:selected {
  background: #24283b;
  color: #7aa2f7;
  border-left-color: #7aa2f7;
}
.nz-name {
  font-size: 14px;
}
.nz-badge {
  font-size: 12px;
  color: #565f89;
}
.nz-convert {
  padding: 14px 0;
}
.nz-from, .nz-to {
  font-size: 22px;
}
.nz-from {
  color: #a9b1d6;
}
.nz-arrow {
  color: #bb9af7;
  font-size: 22px;
}
.nz-to {
  color: #9ece6a;
}
```

### Size, place and grid

`nz-gtk.toml`, with its defaults:

```toml
width = 760              # 0 is the whole screen
height = 500
fit = false              # only as high as the results need
at = "center"            # or an edge or corner: "top", "left", "bottom right"
margin = 0               # from that edge
columns = 0              # results as a grid this wide, 0 is a list
icon_size = 22
preview_width = 300
placeholder = "Search anything…"
```

`at` and `margin` need a desktop with layer-shell and `gtk_mode = "overlay"`.
Elsewhere your desktop places the window.

This one has a few lines of CSS and:

```toml
width = 0
height = 0
columns = 6
icon_size = 64
placeholder = "Search"
```

![App icons in a grid over the whole screen, like on a phone](images/theme-apps.webp)

### Your own layout

`nz-gtk.ui` replaces what's in the window. It's a
[GtkBuilder](https://docs.gtk.org/gtk4/class.Builder.html) file, so any GTK
widget can be in it, and tools like [Cambalache](https://gitlab.gnome.org/jpu/cambalache)
can draw it. The launcher fills the parts it knows by their `id`:

| `id` | Widget | What goes in it |
|---|---|---|
| `window` | any | everything else is inside it, required |
| `entry` | `GtkSearchEntry`, `GtkEntry` or `GtkText` | what you type, required |
| `results` | `GtkListBox` or `GtkFlowBox` | the results, required |
| `preview` | `GtkBox` | the image or text of the selected result |
| `count` | `GtkLabel` | how many results |
| `selected_name`, `selected_badge`, `selected_group` | `GtkLabel` | the selected result |
| `selected_from`, `selected_to`, `selected_source` | `GtkLabel` | its two sides, if it's a conversion |
| `selected_icon` | `GtkBox` | its icon |

`{theme}` in the file is the folder it's in, for pictures.

![A panel on the left edge, with a large yellow card for the selected result and the search box at the bottom](images/theme-sidebar.webp)

The panel's layout:

```xml
<interface>
  <object class="GtkBox" id="window">
    <property name="orientation">vertical</property>
    <child><object class="GtkBox">
      <property name="orientation">vertical</property>
      <property name="spacing">6</property>
      <style><class name="hero"/></style>
      <child><object class="GtkBox" id="selected_icon"><property name="halign">center</property></object></child>
      <child><object class="GtkLabel" id="selected_name"><property name="wrap">1</property><property name="justify">center</property><style><class name="big"/></style></object></child>
      <child><object class="GtkLabel" id="selected_badge"><property name="ellipsize">start</property></object></child>
    </object></child>
    <child><object class="GtkScrolledWindow">
      <property name="vexpand">1</property><property name="hscrollbar-policy">never</property>
      <child><object class="GtkListBox" id="results"/></child>
    </object></child>
    <child><object class="GtkSearchEntry" id="entry"/></child>
  </object>
</interface>
```

`nz-gtk-row.ui` does the same for a result. Its outer widget has the id `row`,
and `name`, `badge`, `group`, `number` and `icon` are filled in.
`nz-gtk-convert.ui` is for conversions and has `from`, `to` and `source` too.

![neZha standing in front of the launcher, pointing at numbered results](images/theme-nezha.webp)

He's a `GtkPicture` over the list, and each number is a label with a round
border:

```xml
<interface>
  <object class="GtkBox" id="row">
    <property name="spacing">14</property>
    <child><object class="GtkLabel" id="number"><style><class name="ring"/></style></object></child>
    <child><object class="GtkLabel" id="name"><property name="xalign">0</property><property name="hexpand">1</property><property name="ellipsize">end</property></object></child>
    <child><object class="GtkBox" id="icon"/></child>
  </object>
</interface>
```

## Data

`~/.local/share/nzlauncher/events.jsonl` is the learning log, one line per
pick. See [How it works](how-it-works.md). Delete it to start
learning from scratch. Each line has what you typed, what you picked, the Wi-Fi
name and the window you came from, so only your user can read the file.

`nzlauncher learning encrypt` goes further and makes it `events.enc`, which only
nzlauncher opens. It uses the catalog's key, so the table in
[Encrypting the catalog](#encrypting-the-catalog) says who can still read it.
`decrypt` goes back, and `status` says which it is. Decrypt before you change
`[catalog] key`.
