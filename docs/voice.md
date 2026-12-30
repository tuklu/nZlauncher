# Voice

Say what you want instead of typing it. The words appear in the launcher's
box, and nothing runs until you press Enter.

This is experimental and English only. It is off until you set it up. Your
voice stays on your machine and is never saved.

## Setting it up

1. Build `nzlauncher-voice`, the part that turns speech into text. It needs
   cargo and git:

   ```sh
   git clone https://github.com/tuklu/nZlauncher && cd nZlauncher
   voice/build.sh
   install -Dm755 voice/target/release/nzlauncher-voice ~/.local/bin/nzlauncher-voice
   ```

2. Get the model, 35 MB:

   ```sh
   nzlauncher voice setup
   ```

3. Try it. This prints what it heard:

   ```sh
   nzlauncher listen --print
   ```

4. Give `nzlauncher listen` a key, the same way as the launcher's own.
   [Desktops](desktops.md#set-a-key) shows how on yours.

## Using it

Press the key and talk. It stops when you do, or when you press the key again.
If a word came out wrong, press the key and say it again. It gives up after 8
seconds of silence and stops at 30 seconds.

To talk only while a key is held, have the key's release run
`pkill -INT -f 'nzlauncher listen'`. Hyprland (`bindr`) and sway
(`bindsym --release`) can do that.

It records from your default microphone with `pw-record`, `parecord` or
`arecord`, whichever you have.

## The model

[TinyASR](https://huggingface.co/TelegramMessenger/TinyASR) by Telegram, run
by [its own library](https://github.com/dkaraush/tinyasr). `voice setup` gets
two files, checks their sha256 and unpacks them into
`~/.local/share/nzlauncher/voice/`:

| File | Download | Unpacked | License |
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

To remove it, delete that folder and `nzlauncher-voice`.

## How well it works

Measured on an i5-11300H laptop with 141 short recordings of people talking to
a home assistant (the SLURP set), 84 of them things you could ask a launcher:

| | |
|---|---|
| words wrong, the 84 launcher commands | 16% |
| heard without a mistake | 50 of 84 |
| same first result as typing it | 46 of the 55 the launcher has an answer to |
| from the end of your voice to the text | 0.7 s, up to 1.6 s |
| loading the model | 0.2 s, already recording |
| memory | 75 MB while listening, none after |

It gets most common commands right. It often misses names, and the first word
of something said quickly: "open pandora" became "Open ten
door", "mute please" became "Please".
Check the box before you press Enter.
