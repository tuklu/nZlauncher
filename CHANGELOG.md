# Changelog

What changed for people who use it. Every release, with its files, is on the
[releases page](https://github.com/tuklu/nZlauncher/releases).

## 0.4.9, not out yet

- **More than one thing per result:** Tab shows what else the selected result
  can do, like copying a file's path or closing a window. Blocks and plugins can
  add their own.
- **For other frontends:** the socket has those too, says which protocol it
  speaks, and can tell a frontend when to ask again.

## 0.4.8, not out yet

Release candidates are out for testing.

- **Install from your package manager:** signed repositories for Debian, Ubuntu,
  Fedora, openSUSE, Alpine and Void, an overlay for Gentoo, a flake for Nix, and
  one install command that picks the right one.
- **Blocks:** everything it can do is now a small text file. Turn parts off,
  write your own, or add one from somebody else, which runs in a sandbox.
- **More than one thing at once:** several things in one sentence, for later or
  for a while, and `undo that`.
- **Fewer wrong guesses:** typos in file names are found, a sentence is learned
  from one pick, and what can't be undone has to be said clearly.
- **`nzlauncher setup`** picks the features, the window and the theme.
- **What it learns can be encrypted:** `nzlauncher learning encrypt`. Either way,
  only your user can read the file now.
- **Voice, experimental:** `nzlauncher listen` types what you say.
- **Any Wayland desktop:** the Arch packages no longer need Hyprland.
- **Keybinds:** the list shows binds made by keycode again.
- **Any terminal:** the terminal version and `nzlauncher pick` no longer need
  ghostty.
- **Typos in short words:** "trun of wifi", "trun on nite light" and "make it lowder"
  do what they meant. A misspelt sentence lands 90% of the time, up from 64%.
- **Safer added blocks:** a block from someone else could get its own script to
  run outside the sandbox, in the earlier release candidates. It can't now, nor
  pass for an app or take a sentence that is yours or built in.
- **Nothing hangs:** a slow list or plugin is stopped after 3 seconds, and a
  desktop service that doesn't answer no longer stops the launcher.
- **Half the memory:** with 680,000 files indexed, the daemon went from 245 MB to
  113 MB, just as fast.
- **GNOME search and KRunner:** type what you want in the search your desktop
  already has, and nZlauncher answers there too.
- **Terminal themes:** borders, the row, the search box at the top or bottom, a
  header, the preview, the keys and more.
- **Window themes without limits:** a theme can bring its own layout, show the
  results as a grid or fill the screen, and an open window changes as you save.
- **The window:** conversions show as two halves, the title bar is gone, and the
  text is readable when your GTK theme is a light one.

## 0.4.7, November 14, 2026

- Help for every command, clear usage errors, a manual and tab completion.
- The catalog can be encrypted, if you want that.

## 0.4.6, November 14, 2026

- Typos and other word forms still land, and a near miss suggests what it meant.
- Wifi passwords are asked for in a dialog and never reach a command line.
- Setting an exact volume shows it on screen.

## 0.4.5, November 14, 2026

- Keep awake for the screen, the machine or both, for a time or until turned off.
- "Back to Normal" lets go of everything it holds.
