# Protocol

`nzlauncher serve` keeps the engine resident and answers on a unix socket.
Any frontend can drive it: the built-in faces, a Quickshell or AGS widget, a
dmenu-style script, a bar module.

```sh
systemctl --user enable --now nzlauncher
```

## Socket

`$XDG_RUNTIME_DIR/nzlauncher.sock`, mode `0600`, so only your user can talk
to it. One JSON object per line in each direction. A connection can carry
any number of requests.

## Requests

```json
{"op": "query", "q": "set volume 40", "focused": "firefox"}
{"op": "ping"}
{"op": "awake", "q": "3600"}
{"op": "subscribe"}
```

- `q` is the text in the input box, empty for the first view.
- `focused` is the class of the window the user came from. It feeds the
  context ranking; leave it out if you don't know it.
- `awake` takes or lets go of the keep-awake holds. `q` is one of:
  - `off`: let go of every hold.
  - a number of seconds: hold the screen for that long, `0` for until
    turned off.
  - `<hold>:<seconds>` or `<hold>:off`, where the hold is `screen` (an
    org.freedesktop.ScreenSaver inhibit: no lock, no blanking), `sleep` (a
    logind block inhibitor on sleep and the lid switch: the screen may lock,
    the machine never suspends) or `all` (both).

  The daemon holds the inhibitors, because some services drop them when the
  caller disconnects and the logind one lives as long as its file
  descriptor. `nzlauncher tweak awake` and `nzlauncher tweak normal` send
  this.

- `subscribe` is for a list that stays open, see
  [Knowing when to ask again](#knowing-when-to-ask-again).

## Responses

```json
{"ok": true, "results": [
  {"id": "vol:40", "name": "Volume 40%", "icon": "󰕾", "group": "volume",
   "cmd": "wpctl set-volume @DEFAULT_AUDIO_SINK@ 0.40", "display": "󰕾  Volume 40%"}
]}
{"ok": true, "version": "v0.4.8", "protocol": 1}
{"ok": false, "error": "catalog: action 3 missing id, name, or cmd"}
```

Results are already ranked. `display` is `icon` and `name` joined the way
the built-in faces show them. `icon` is a character from a Nerd Font, and
`icon_name`, when present, is an app's own icon by its name in the icon theme or
its path. `hint` is the short text for a right-hand
column (a key combo, a size, a date; show `group` when it is missing), and
`preview`, when present, is a file worth showing beside the list: an image
or a text file. `from` and `to`, when present, are the two sides of a
conversion, for a frontend that shows them apart. `undo`, when present, is a query that takes it back. `fill`, when present, is a query to put in the box instead
of running anything. To run a result, run `cmd` with `sh -c`.

`actions`, when present, is what else the result can do: `[{"name": "Copy
path", "cmd": "..."}]`. Run one the same way. The built-in windows list them on
Tab. `cmd` is always what Enter does, so a frontend that ignores `actions`
loses nothing else.

`ping` answers with the version of nzlauncher and of the protocol. New fields
and new requests don't change `protocol`, so ignore fields you don't know. It
goes up when something a frontend relies on works differently. Before 0.4.9 it
is missing.

## Knowing when to ask again

After `{"op": "subscribe"}` the connection answers `{"ok": true}`, and then
sends a line each time a query may have other results than before:

```json
{"ok": true, "changed": true}
```

Ask your query again when it comes. It covers windows that open, close or change
their title, the file index, installed apps, blocks, settings and what was
picked. It doesn't cover what is looked up per query, like Wi-Fi networks,
Bluetooth devices or the output of a list or plugin.

Windows and files are reported within a quarter of a second, the rest within
about two. Changes that come close together are one line. This connection takes
no more requests, so send those over another one, and close it to stop.

## Learning

Picks are learned from `~/.local/share/nzlauncher/events.jsonl`, one JSON
object per line: `{"id": "...", "ts": 1793137111, "q": "what was typed"}`.
Add `"undo"` when the result had one, so `undo that` works. `{"q": "...",
"ts": ..., "miss": true}` says that a wording was given up for another one.
Append a line when the user runs something and the daemon picks it up on
the next query.

The log can also be encrypted (`events.enc`), so it's better to let the daemon
write it. It works either way:

```json
{"op": "learn", "id": "vol:40", "q": "set volume 40", "focused": "firefox", "undo": "volume 30"}
{"op": "learn", "miss": true, "q": "make it quieter"}
```

The built-in faces do this themselves.

## Over D-Bus

The daemon owns `dev.tuklu.nzlauncher.Search` on the session bus. The object
`/dev/tuklu/nzlauncher/Search` speaks `org.gnome.Shell.SearchProvider2` and
`org.kde.krunner1`, for
[GNOME's search and KRunner](desktops.md#gnome-search-and-krunner).

## Without the daemon

`nzlauncher query <text>` asks the daemon when it runs and falls back to
running the engine in-process, printing `id<TAB>cmd<TAB>display` lines.

## The GTK face

With `interface = "gtk"`, the first `nzlauncher bar` starts a resident
`nzlauncher-gtk --resident`. It hides instead of quitting, and every later
press only toggles it, so it shows in a few tens of milliseconds. It listens
on `$XDG_RUNTIME_DIR/nzlauncher-gtk.sock` (mode `0600`) for one request:

```json
{"op": "toggle", "q": "prefilled query", "focused": "firefox"}
```

It shows with that query when hidden and hides when shown.
