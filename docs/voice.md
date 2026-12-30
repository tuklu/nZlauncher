# Voice

Experimental, and English only. Press a key, say it, and the words land in
the launcher's box as if you had typed them. Nothing runs until you press
Enter. Until you set it up it does nothing and downloads nothing.

Everything happens on your machine. The sound goes from the recorder to the
recogniser through a pipe and is never written to disk.

## Setting it up

1. Build the recogniser, `nzlauncher-voice`. It is a small Rust program apart
   from the rest, so it needs cargo and git. Put it next to `nzlauncher` or
   anywhere on PATH:

   ```sh
   git clone https://github.com/tuklu/nZlauncher && cd nZlauncher
   voice/build.sh
   install -Dm755 voice/target/release/nzlauncher-voice ~/.local/bin/nzlauncher-voice
   ```

2. Get the model, 35 MB:

   ```sh
   nzlauncher voice setup
   ```

3. Bind a key. The second bind, on release, is for holding the key while you
   talk; leave it out and it stops by itself when you do.

   ```lua
   hl.bind("SUPER + V", hl.dsp.exec_cmd("nzlauncher listen"), { desc = "Say it" })
   hl.bind("SUPER + V", hl.dsp.exec_cmd("pkill -INT -f 'nzlauncher listen'"), { release = true })
   ```

   ```conf
   bind = SUPER, V, exec, nzlauncher listen
   bindr = SUPER, V, exec, pkill -INT -f 'nzlauncher listen'
   ```

Recording uses `pw-record`, or `parecord` or `arecord` when that is missing,
from your default microphone. `nzlauncher listen --print` prints what it heard
instead of opening the launcher, which is the quick way to try it.

Pressing the key again while it listens ends it there. If the launcher is
open it closes first, so when a word came out wrong, press and say it again.
It gives up after 8 seconds of nothing and stops at 30.

## The model

[TinyASR](https://huggingface.co/TelegramMessenger/TinyASR) by Telegram, run
by [its own library](https://github.com/dkaraush/tinyasr). `voice setup` gets
two files, checks their sha256 and unpacks them into
`~/.local/share/nzlauncher/voice/`:

| File | Download | Unpacked | Licence |
|---|---|---|---|
| `en-ru-uk.tzf.gz`, the speech model | 33.4 MB | 38.3 MB | Apache 2.0 |
| `silero_vad.onnx.gz`, tells speech from silence | 1.9 MB | 2.2 MB | MIT ([Silero VAD](https://github.com/snakers4/silero-vad)) |

Several packs on the model page know English. This one made the fewest
mistakes on the recordings below.

By hand, take both from the
[models folder](https://huggingface.co/TelegramMessenger/TinyASR/tree/main/models)
and unpack them there:

```sh
mkdir -p ~/.local/share/nzlauncher/voice
gunzip -c en-ru-uk.tzf.gz > ~/.local/share/nzlauncher/voice/en-ru-uk.tzf
gunzip -c silero_vad.onnx.gz > ~/.local/share/nzlauncher/voice/silero_vad.onnx
```

To be rid of it, delete that folder and `nzlauncher-voice`.

## How well it works

Measured on an i5-11300H laptop with 141 short recordings of people talking to
a home assistant (the SLURP set), 84 of them things you could ask a launcher:

| | |
|---|---|
| words wrong, the 84 launcher commands | 16% |
| heard without a mistake | 50 of 84 |
| same first result as typing it | 46 of the 55 the launcher has an answer to |
| from the end of your voice to the text | 0.7 s, up to 1.6 s |
| loading the model | 0.2 s, and it records meanwhile |
| memory | 75 MB while listening, none after |

Expect it to get a common command right most of the time and to miss names
and the first word of something said quickly: "open pandora" became "Open ten
door", "mute please" became "Please". Look at the box before pressing Enter.
