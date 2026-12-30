//! Speech to text for nzlauncher: 16 kHz mono s16le on stdin, JSON lines on
//! stdout, {"partial": "..."} while someone speaks and {"final": "..."} once
//! they have finished.

use std::io::{self, Read, Write};
use std::process::exit;

use tinyasr::{Event, Models, Options, SAMPLE_RATE, Session, Word};

const GIVE_UP_SECONDS: f32 = 8.0;
const LONGEST_SECONDS: usize = 30;
// tinyasr waits 3 s when a sentence sounds unfinished, long for a command
const LONGEST_PAUSE_SECONDS: f32 = 1.5;

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let [model, vad, language] = args.as_slice() else {
        eprintln!("usage: nzlauncher-voice <model.tzf> <silero_vad.onnx> <language> < audio.s16le");
        exit(2);
    };
    if let Err(reason) = listen(model, vad, language) {
        eprintln!("nzlauncher-voice: {reason}");
        exit(1);
    }
}

fn listen(model: &str, vad: &str, language: &str) -> Result<(), String> {
    let models = Models::load_file(model, vad)?;
    let mut session = Session::new(&models, language, Options::default())?;

    let mut heard = Heard::default();
    let mut microphone = io::stdin().lock();
    let mut frame = [0u8; SAMPLE_RATE as usize * 2 / 25];
    for sample in (0..LONGEST_SECONDS * SAMPLE_RATE as usize).step_by(frame.len() / 2) {
        let filled = fill(&mut microphone, &mut frame).map_err(|e| e.to_string())?;
        if heard.take(session.push(&floats(&frame[..filled]))) && !heard.text().is_empty() {
            say("partial", &heard.text());
        }
        if filled < frame.len() || heard.finished(sample as f32 / SAMPLE_RATE as f32) {
            break;
        }
    }
    heard.take(session.finish());
    say("final", &heard.text());
    Ok(())
}

#[derive(Default)]
struct Heard {
    certain: Vec<Word>,
    open: Vec<Word>,
}

impl Heard {
    fn take(&mut self, events: Vec<Event>) -> bool {
        let mut changed = false;
        for event in events {
            match event {
                Event::Commit(words) => self.certain.extend(words),
                Event::Replace(words) => self.certain = words,
                Event::Partial { open, tail } => self.open = [open, tail].concat(),
                Event::Eou { .. } => continue,
            }
            changed = true;
        }
        changed
    }

    fn finished(&self, now: f32) -> bool {
        match (self.open.last(), self.certain.last()) {
            (Some(word), _) => now - word.end > LONGEST_PAUSE_SECONDS,
            // tinyasr commits the last open words when the speaker has finished
            (None, Some(_)) => true,
            (None, None) => now > GIVE_UP_SECONDS,
        }
    }

    fn text(&self) -> String {
        let mut text = String::new();
        for word in self.certain.iter().chain(&self.open) {
            if !word.join && !text.is_empty() {
                text.push(' ');
            }
            text.push_str(&word.text);
        }
        text
    }
}

fn fill(from: &mut impl Read, frame: &mut [u8]) -> io::Result<usize> {
    let mut filled = 0;
    while filled < frame.len() {
        match from.read(&mut frame[filled..]) {
            Ok(0) => break,
            Ok(n) => filled += n,
            Err(e) if e.kind() == io::ErrorKind::Interrupted => {}
            Err(e) => return Err(e),
        }
    }
    Ok(filled)
}

fn floats(pcm: &[u8]) -> Vec<f32> {
    pcm.chunks_exact(2).map(|b| i16::from_le_bytes([b[0], b[1]]) as f32 / 32768.0).collect()
}

fn say(kind: &str, text: &str) {
    let mut quoted = String::new();
    for c in text.chars() {
        match c {
            '"' | '\\' => quoted.extend(['\\', c]),
            c if c.is_control() => quoted.push(' '),
            c => quoted.push(c),
        }
    }
    let mut out = io::stdout().lock();
    // the reader has gone: nobody is waiting for the rest
    if writeln!(out, "{{\"{kind}\":\"{quoted}\"}}").and_then(|()| out.flush()).is_err() {
        exit(0);
    }
}
