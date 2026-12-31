# Security

Found a way to make nZlauncher do something it shouldn't? Please don't open a
public issue. Report it privately instead:

- [Report it on GitHub](https://github.com/tuklu/nZlauncher/security/advisories/new), or
- write to [ssh@tuklu.dev](mailto:ssh@tuklu.dev)

Say what you did, what happened and which version you have
(`nzlauncher --version`). This is a hobby project, so expect an answer within a
week rather than an hour. You get the credit when the fix is out, unless you'd
rather not.

## What gets fixes

The newest release, and the newest release candidate if there is one.

## What counts

Above all:

- a block getting out of its sandbox, or getting more than it was allowed
- a sentence, file name or web answer running a command nobody asked for
- the encrypted catalog or a password being readable by others
- a package or the install script being swapped for another

A block you wrote yourself, or one you gave `all`, can do anything you can. That
is how it's meant to work.
