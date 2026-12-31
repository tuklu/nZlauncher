# The legal bit

Short, because there isn't much. nZlauncher is free, made for fun, and nobody
is selling you anything.

## What you may do

Nearly anything. nZlauncher is under the
[MIT license](../LICENSE): use it, change it, share it, put it in your distro,
even sell it. Keep the copyright line with it.

It comes as it is, with no warranty. If it breaks something, we're sorry and we
want to hear about it, but we can't be held responsible.

There are no terms of service, since there is no service. It's a program on
your computer.

## What we know about you

Nothing. There are no accounts, no ads, no analytics and no crash reports.

- **What it learns stays with you.** The launcher remembers what you pick in
  `~/.local/share/nzlauncher/events.jsonl` on your own disk. Delete the file and
  it starts over.
- **Your voice stays with you.** Speech is turned into text on your machine and
  is never saved.
- **Files are only looked at, not sent.** The file index lives on your machine.

It goes online by itself for one thing: once a day it downloads exchange rates
from [Frankfurter](https://frankfurter.dev), so it can convert money. What you
convert is never sent, and you can [turn it off](docs/configuration.html#configtoml).

The rest happens when you ask for it:

- searching the web opens your browser, and the search engine sees what you
  searched for
- asking an AI hands your question to the AI program you have set up
- asking for your public IP address asks icanhazip.com
- setting up voice downloads the speech model from Hugging Face
- a block you add can go online if you allow it to, and it asks first

This website sets no cookies and has no trackers. GitHub hosts it, and the
packages too, so GitHub sees your IP address, as any web host does. Their
[privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement)
says what they do with it.

## Blocks from other people

A community block belongs to whoever wrote it, under the license they picked. We
look at each one before listing it, but that isn't a promise that it's safe.
Added blocks run in a sandbox and show you what they want before they get it.

## neZha

neZha is a boy god of old legend. The one here is our own model, drawn for this
project by a lifelong fan of the director behind the two neZha films. The films
and their characters belong to the people who made them. This project has no tie
to them and isn't approved by them.

If something here is yours and you want it changed or gone, write to
[ssh@tuklu.dev](mailto:ssh@tuklu.dev) or
[open an issue](https://github.com/tuklu/nZlauncher/issues), and we'll sort it out.

## Fonts

- The headlines are in [Knewave](https://github.com/google/fonts/tree/main/ofl/knewave)
  by Tyler Finck, cut down to the letters we use and renamed, as its license asks.
- The text is in [Radio Canada Big](https://github.com/google/fonts/tree/main/ofl/radiocanadabig).

Both are under the [SIL Open Font License](https://openfontlicense.org).
