# Desktops

nZlauncher runs on any Wayland desktop. You need a key that runs
`nzlauncher bar`, and how you set one depends on the desktop. Running it
again closes the launcher, so one key does both.

## Set a key

| Desktop | Where |
|---|---|
| GNOME | Settings, Keyboard, View and Customize Shortcuts, Custom Shortcuts |
| KDE Plasma | System Settings, Keyboard, Shortcuts, Add New, Command or Script |
| COSMIC | Settings, the keyboard shortcuts page, add a custom one |
| Hyprland, sway, niri | the config file, see below |
| anything else | wherever it lets a key run a command |

Pick any key that is free. GNOME uses Super+Space to switch keyboard layouts,
so change that one first if you want it here.

Hyprland, `~/.config/hypr/hyprland.conf`:

```conf
bind = SUPER, SPACE, exec, nzlauncher bar
```

Hyprland with a Lua config, `~/.config/hypr/hyprland.lua`:

```lua
hl.bind("SUPER + SPACE", hl.dsp.exec_cmd("nzlauncher bar"), { desc = "nZlauncher" })
```

sway, `~/.config/sway/config`:

```conf
bindsym $mod+space exec nzlauncher bar
```

niri, inside `binds { }` in `~/.config/niri/config.kdl`:

```kdl
Mod+Space hotkey-overlay-title="nZlauncher" { spawn "nzlauncher" "bar"; }
```

If your distro's config already uses the key, remove that bind first.

### Commands worth a key

| Command | Opens |
|---|---|
| `nzlauncher bar` | the launcher |
| `nzlauncher bar "clip "` | clipboard history |
| `nzlauncher bar "emoji "` | emoji |
| `nzlauncher bar "capture "` | screenshots, OCR, recording |
| `nzlauncher bar "power "` | lock, log out, reboot, shut down |
| `nzlauncher listen` | the launcher with what you say, see [Voice](voice.md) |

Keep the space at the end. It puts the cursor after the word, ready for you
to type.

### If the key does nothing

The desktop may not look in the same folders as your shell. Use the full
path, which `which nzlauncher` prints. `which -a nzlauncher` shows whether an
older copy is in the way.

## Start the daemon

The packages for systemd distros have a user service, which the installer turns
on:

```sh
systemctl --user enable --now nzlauncher
```

It starts with `graphical-session.target`. GNOME, KDE and COSMIC reach that
by themselves. If yours doesn't, or your distro has no systemd, add
`nzlauncher serve` to your desktop's autostart (`exec nzlauncher serve` in
sway, `spawn-at-startup "nzlauncher" "serve"` in niri).

## Pick a face

```toml
# ~/.config/nzlauncher/config.toml
interface = "tui"      # or "gtk"
```

The terminal face opens in ghostty, kitty, foot, alacritty, wezterm, konsole,
Ptyxis, GNOME Terminal or xterm. It takes the one in `$TERMINAL`, or the first
of those it finds. To choose another, or one that isn't in the list:

```toml
terminal = "foot"
terminal = "st -c {class} -e {cmd}"    # any other: how it runs a command
```

Konsole, Ptyxis and GNOME Terminal can't give a window its own class, so the
window rules below don't reach them. On a tiling desktop pick one of the others.

The GTK face opens above everything where the desktop supports layer-shell,
which Hyprland, sway, niri, KDE and COSMIC do. GNOME doesn't, so there it
opens as a normal window.

## GNOME search and KRunner

The daemon also answers in the search your desktop has. Press Super on GNOME, or
open KRunner on KDE, and type `volume 40` or `my eyes hurt`. Picks made there are
learned like any other. Apps and the web are left to the desktop's own results,
except an app name with a typo in it.

![GNOME's overview with volume 40 typed and Volume 40% as the answer](images/gnome-search.webp)

It comes with the packages. Log out and in once after installing. To turn it off,
change these in the config:

```toml
# ~/.config/nzlauncher/config.toml
[search_in]
gnome = false
krunner = false
```

On GNOME, Settings, Search puts it higher or lower in the results. On KDE it's
under System Settings, Search, KRunner.

## What works where

Apps, files, answers, wifi, bluetooth, volume, brightness, power, reminders
and blocks don't depend on the desktop. These do:

| | Works on |
|---|---|
| finding and switching windows, workspaces | Hyprland, sway, niri |
| close or fullscreen a window | Hyprland, sway, niri |
| listing your keybinds with `keys` | Hyprland |
| nightlight | Hyprland, with hyprsunset |
| do not disturb | anywhere mako, swaync or dunst shows the notifications |

What isn't supported on yours stays hidden or says why. `nzlauncher setup
show` lists what it found.

A [block](blocks.md) can fill a gap. This one adds do not disturb on GNOME:

```toml
# ~/.config/nzlauncher/blocks/dnd-gnome.toml
[[action]]
id = "gnome-quiet"
name = "Hide Notifications"
desktop = ["gnome"]
cmd = "gsettings set org.gnome.desktop.notifications show-banners false"
say = ["hide notifications", "quiet mode"]
undo = "show notifications again"

[[action]]
id = "gnome-loud"
name = "Show Notifications"
desktop = ["gnome"]
cmd = "gsettings set org.gnome.desktop.notifications show-banners true"
say = ["show notifications again"]
```

Setting a wallpaper uses swaybg. For KDE, change the command:

```toml
[wallpaper]
cmd = "plasma-apply-wallpaperimage"
```

Hyprland gets daily use and sway is tested on every push. niri is only tested
against a stand-in, and GNOME, KDE and COSMIC have had little testing.
[Reports](https://github.com/tuklu/nZlauncher/issues) are welcome.

## Window rules

| Window | App id |
|---|---|
| terminal face | `dev.tuklu.nzlauncher.tui` |
| GTK face, when it is a normal window | `dev.tuklu.nzlauncher` |
| `nzlauncher pick` | `dev.tuklu.nzlauncher.pick` |

The GTK face as an overlay is a layer surface called `nzlauncher`, which
window rules don't reach.

### sway

```conf
for_window [app_id="^dev\.tuklu\.nzlauncher"] floating enable, resize set 720 420, move position center
```

### niri

```kdl
window-rule {
    match app-id=r#"^dev\.tuklu\.nzlauncher"#
    open-floating true
    default-column-width { fixed 720; }
    default-window-height { fixed 420; }
}
```

### Hyprland

```lua
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher\\.tui$" }, float = true })
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher\\.tui$" }, center = true })
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher\\.tui$" }, size = "720 420" })

hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher\\.pick$" }, float = true })
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher\\.pick$" }, center = true })
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher\\.pick$" }, size = "620 360" })

hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher$" }, float = true })
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher$" }, center = true })
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher$" }, size = "760 500" })
```

```conf
windowrule = float, class:^dev\.tuklu\.nzlauncher\.tui$
windowrule = center, class:^dev\.tuklu\.nzlauncher\.tui$
windowrule = size 720 420, class:^dev\.tuklu\.nzlauncher\.tui$

windowrule = float, class:^dev\.tuklu\.nzlauncher\.pick$
windowrule = center, class:^dev\.tuklu\.nzlauncher\.pick$
windowrule = size 620 360, class:^dev\.tuklu\.nzlauncher\.pick$

windowrule = float, class:^dev\.tuklu\.nzlauncher$
windowrule = center, class:^dev\.tuklu\.nzlauncher$
windowrule = size 760 500, class:^dev\.tuklu\.nzlauncher$
```

Blur behind the overlay:

```lua
hl.layer_rule({ match = { namespace = "^nzlauncher$" }, blur = true })
hl.layer_rule({ match = { namespace = "^nzlauncher$" }, ignore_alpha = 0.1 })
```

```conf
layerrule = blur, nzlauncher
layerrule = ignorealpha 0.1, nzlauncher
```

A picked command waits until the launcher is gone, so it doesn't end up in a
screenshot. If a long close animation still does, turn it off:

```lua
hl.window_rule({ match = { class = "^dev\\.tuklu\\.nzlauncher\\.tui$" }, no_anim = true })
```

```conf
windowrule = noanim, class:^dev\.tuklu\.nzlauncher\.tui$
```

## Keybinds on Hyprland

`keys` lists every bind from `hyprctl binds`, and Enter runs it. Each shows
its description if it has one, otherwise what it runs.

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

## Upgrading from the old names

The ids used to be `nz.launcher`, `nz.pick` and `dev.tuklu.nz`, and the layer
was `nz-bar`. Rules for those no longer match, use the ones above. The binary
was `nz`; for typing it, `alias nz=nzlauncher` works, but keybinds don't see
aliases.
