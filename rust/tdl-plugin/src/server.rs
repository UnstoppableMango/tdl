use std::collections::HashSet;
use std::ffi::OsStr;
use std::io::{self, Read, Write};
use std::path::Path;
use std::process::ExitCode;

use crate::conn::{FRAMING_VERSION, IR_VERSION};
use crate::protocol::{Handshake, HandshakeReply, ImportRequest, Mode, Request};
use crate::{Backend, Conn, Error};

/// Runs a backend over standard input and output, reading requests until
/// the stream ends, and returns the process's exit status. A plugin's
/// `main` is this, or [`run_all`], and nothing else.
pub fn run(backend: &impl Backend) -> ExitCode {
    run_all(&[backend])
}

/// [`run`] for a plugin serving several backends. Each connection is
/// served by the one its handshake names (see [`serve_all`]).
pub fn run_all(backends: &[&dyn Backend]) -> ExitCode {
    let conn = Conn::new(io::stdin().lock(), io::stdout().lock());
    match serve_all(backends, conn) {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            // A backend that fails cannot answer; tdl reports what it wrote.
            eprintln!("plugin: {e}");
            ExitCode::FAILURE
        }
    }
}

/// Serves one connection: the handshake, then requests until the stream
/// ends. A refused handshake is answered and then returned as an error.
pub fn serve<R: Read, W: Write>(backend: &impl Backend, conn: Conn<R, W>) -> Result<(), Error> {
    serve_all(&[backend], conn)
}

/// [`serve`] for several backends, chosen once, at the handshake: the one
/// whose [`Description::name`](crate::Description::name) is the
/// handshake's target; with no target, from a host built before the field,
/// the only backend, or the one named by the executable, `tdl-gen-<name>`.
/// Any other target is refused, naming the targets served. The rest of the
/// connection is that backend's alone.
pub fn serve_all<R: Read, W: Write>(
    backends: &[&dyn Backend],
    mut conn: Conn<R, W>,
) -> Result<(), Error> {
    distinct(backends)?;
    let hello: Handshake = conn.recv()?.ok_or_else(|| {
        Error::Io(io::Error::new(
            io::ErrorKind::UnexpectedEof,
            "the stream ended before the handshake",
        ))
    })?;

    // argv[0], never current_exe(), which resolves the link naming the target.
    let executable = std::env::args_os().next().unwrap_or_default();
    let import = hello.mode == Mode::MODE_IMPORT;
    let chosen = match incompatible(&hello) {
        Some(refusal) => Err(refusal),
        None => choose(backends, &hello.target, &executable),
    }
    .and_then(|b| {
        let desc = b.describe();
        if import && !desc.reverse {
            return Err(format!("{} does not import; it generates only", desc.name));
        }
        Ok((b, desc))
    });
    let (backend, desc) = match chosen {
        Ok(chosen) => chosen,
        Err(refusal) => {
            conn.send(&HandshakeReply {
                accepted: false,
                refusal: refusal.clone(),
                ..Default::default()
            })?;
            return Err(Error::Protocol(refusal));
        }
    };

    conn.send(&desc.reply())?;

    if import {
        while let Some(req) = conn.recv::<ImportRequest>()? {
            conn.send(&backend.import(&req)?)?;
        }
        return Ok(());
    }

    // Several requests arrive only in a watch session with a backend that
    // declared reuse.
    while let Some(req) = conn.recv::<Request>()? {
        conn.send(&backend.generate(&req)?)?;
    }
    Ok(())
}

// Refuses a plugin serving no backend, or two under one name, since the
// handshake could never choose between them.
fn distinct(backends: &[&dyn Backend]) -> Result<(), Error> {
    if backends.is_empty() {
        return Err(Error::protocol("no backend to serve"));
    }
    let mut seen = HashSet::new();
    for b in backends {
        let name = b.describe().name;
        if !seen.insert(name.clone()) {
            return Err(Error::protocol(format!("two backends are named {name}")));
        }
    }
    Ok(())
}

// Picks the backend a connection serves: the one named target, or with no
// target the only one, or the one the executable is named for. It says
// which targets it serves when none fits.
fn choose<'b>(
    backends: &[&'b dyn Backend],
    target: &str,
    executable: &OsStr,
) -> Result<&'b dyn Backend, String> {
    if let ([only], "") = (backends, target) {
        return Ok(*only);
    }
    let want = if !target.is_empty() {
        target.to_owned()
    } else {
        let path = Path::new(executable);
        let base = if cfg!(windows) {
            path.file_stem()
        } else {
            path.file_name()
        };
        let base = base.unwrap_or_default().to_string_lossy();
        base.strip_prefix("tdl-gen-").unwrap_or(&base).to_owned()
    };

    let mut names = Vec::with_capacity(backends.len());
    for b in backends {
        let name = b.describe().name;
        if name == want {
            return Ok(*b);
        }
        names.push(name);
    }
    names.sort();
    Err(format!("serves {}; asked for {want}", names.join(", ")))
}

// Says what a plugin needed when it cannot read what the host is about to
// send, or returns None when it can.
fn incompatible(h: &Handshake) -> Option<String> {
    if h.framing_version != FRAMING_VERSION {
        return Some(format!(
            "framing version {} is not supported; this plugin speaks {FRAMING_VERSION}",
            h.framing_version
        ));
    }
    if h.ir_version != IR_VERSION {
        return Some(format!(
            "model version \"{}\" is not supported; this plugin reads \"{IR_VERSION}\"",
            h.ir_version
        ));
    }
    None
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::Description;
    use crate::protocol::{File, Response};

    struct Echo {
        reverse: bool,
    }

    impl Backend for Echo {
        fn describe(&self) -> Description {
            Description {
                reverse: self.reverse,
                ..Description::new("echo", "0.0.1")
            }
        }

        fn generate(&self, request: &Request) -> Result<Response, Error> {
            Ok(Response {
                files: vec![File {
                    path: request.target.clone(),
                    ..Default::default()
                }],
                ..Default::default()
            })
        }
    }

    fn hello() -> Handshake {
        Handshake {
            framing_version: FRAMING_VERSION,
            ir_version: IR_VERSION.into(),
            ..Default::default()
        }
    }

    fn framed(write: impl FnOnce(&mut Conn<io::Empty, &mut Vec<u8>>)) -> Vec<u8> {
        let mut out = Vec::new();
        write(&mut Conn::new(io::empty(), &mut out));
        out
    }

    fn exchange(backend: &Echo, input: &[u8]) -> (Result<(), Error>, Vec<u8>) {
        let mut out = Vec::new();
        let result = serve(backend, Conn::new(input, &mut out));
        (result, out)
    }

    fn reply(out: &[u8]) -> HandshakeReply {
        Conn::new(out, io::sink()).recv().unwrap().unwrap()
    }

    #[test]
    fn answers_each_request_after_the_handshake() {
        let input = framed(|c| {
            c.send(&hello()).unwrap();
            for target in ["a", "b"] {
                c.send(&Request {
                    target: target.into(),
                    ..Default::default()
                })
                .unwrap();
            }
        });

        let (result, out) = exchange(&Echo { reverse: false }, &input);

        result.unwrap();
        let mut conn = Conn::new(out.as_slice(), io::sink());
        let got: HandshakeReply = conn.recv().unwrap().unwrap();
        assert_eq!(got, Echo { reverse: false }.describe().reply());
        for target in ["a", "b"] {
            let resp: Response = conn.recv().unwrap().unwrap();
            assert_eq!(resp.files[0].path, target);
        }
        assert_eq!(conn.recv::<Response>().unwrap(), None);
    }

    #[test]
    fn refuses_another_framing_version() {
        let input = framed(|c| {
            c.send(&Handshake {
                framing_version: 2,
                ..hello()
            })
            .unwrap()
        });

        let (result, out) = exchange(&Echo { reverse: false }, &input);

        let got = reply(&out);
        assert!(!got.accepted);
        assert!(got.refusal.contains("framing version 2"), "{}", got.refusal);
        assert!(matches!(result, Err(Error::Protocol(m)) if m == got.refusal));
    }

    #[test]
    fn refuses_another_model_version() {
        let input = framed(|c| {
            c.send(&Handshake {
                ir_version: "tdl.ir.v2".into(),
                ..hello()
            })
            .unwrap()
        });

        let (result, out) = exchange(&Echo { reverse: false }, &input);

        assert!(reply(&out).refusal.contains("\"tdl.ir.v2\""));
        assert!(result.is_err());
    }

    #[test]
    fn refuses_import_to_a_backend_that_only_generates() {
        let input = framed(|c| {
            c.send(&Handshake {
                mode: Mode::MODE_IMPORT.into(),
                ..hello()
            })
            .unwrap()
        });

        let (result, out) = exchange(&Echo { reverse: false }, &input);

        assert_eq!(
            reply(&out).refusal,
            "echo does not import; it generates only"
        );
        assert!(result.is_err());
    }

    struct Named(&'static str);

    impl Backend for Named {
        fn describe(&self) -> Description {
            Description::new(self.0, "0.0.1")
        }

        fn generate(&self, _: &Request) -> Result<Response, Error> {
            Ok(Response {
                files: vec![File {
                    path: self.0.into(),
                    ..Default::default()
                }],
                ..Default::default()
            })
        }
    }

    #[test]
    fn chooses_the_backend_a_connection_serves() {
        let (fsharp, csharp) = (Named("fsharp"), Named("csharp"));
        let pair: [&dyn Backend; 2] = [&fsharp, &csharp];
        type Case<'a> = (
            &'a str,
            &'a [&'a dyn Backend],
            &'a str,
            &'a str,
            Result<&'a str, &'a str>,
        );
        let tests: [Case; 6] = [
            (
                "the handshake's target",
                &pair,
                "fsharp",
                "/bin/tdl-gen-csharp",
                Ok("fsharp"),
            ),
            (
                "the executable's name, with no target",
                &pair,
                "",
                "/bin/tdl-gen-csharp",
                Ok("csharp"),
            ),
            (
                "the shared executable's own name",
                &pair,
                "",
                "/bin/tdl-gen-dotnet",
                Err("serves csharp, fsharp; asked for dotnet"),
            ),
            (
                "an unserved target",
                &pair,
                "vb",
                "/bin/tdl-gen-csharp",
                Err("serves csharp, fsharp; asked for vb"),
            ),
            (
                "one backend, no target",
                &pair[..1],
                "",
                "/bin/main",
                Ok("fsharp"),
            ),
            (
                "one backend, another target",
                &pair[..1],
                "csharp",
                "/bin/tdl-gen-fsharp",
                Err("serves fsharp; asked for csharp"),
            ),
        ];
        for (name, backends, target, executable, want) in tests {
            let got = choose(backends, target, OsStr::new(executable)).map(|b| b.describe().name);
            assert_eq!(
                got.as_deref(),
                want.map_err(String::from).as_deref(),
                "{name}"
            );
        }
    }

    // Serves a csharp and fsharp pair a handshake naming target and one
    // request, returning the reply and the path the response names.
    fn serve_pair(target: &str) -> (Result<(), Error>, HandshakeReply, Option<String>) {
        let (fsharp, csharp) = (Named("fsharp"), Named("csharp"));
        let input = framed(|c| {
            c.send(&Handshake {
                target: target.into(),
                ..hello()
            })
            .unwrap();
            c.send(&Request::default()).unwrap();
        });
        let mut out = Vec::new();
        let result = serve_all(&[&fsharp, &csharp], Conn::new(input.as_slice(), &mut out));
        let mut conn = Conn::new(out.as_slice(), io::sink());
        let got: HandshakeReply = conn.recv().unwrap().unwrap();
        let path = conn
            .recv::<Response>()
            .unwrap()
            .map(|r| r.files[0].path.clone());
        (result, got, path)
    }

    #[test]
    fn serves_the_backend_the_handshake_names() {
        let (result, got, path) = serve_pair("csharp");

        result.unwrap();
        assert_eq!(got, Named("csharp").describe().reply());
        assert_eq!(path.as_deref(), Some("csharp"));
    }

    #[test]
    fn refuses_an_unserved_target() {
        let (result, got, _) = serve_pair("vb");

        assert_eq!(got.refusal, "serves csharp, fsharp; asked for vb");
        assert!(result.is_err());
    }

    #[test]
    fn refuses_two_backends_under_one_name() {
        let (a, b) = (Named("csharp"), Named("csharp"));
        let mut out = Vec::new();
        let result = serve_all(&[&a, &b], Conn::new(io::empty(), &mut out));

        assert!(matches!(result, Err(Error::Protocol(m)) if m == "two backends are named csharp"));
        assert!(out.is_empty());
    }

    #[test]
    fn an_empty_stream_is_an_unexpected_eof() {
        let (result, out) = exchange(&Echo { reverse: false }, &[]);

        assert!(out.is_empty());
        assert!(matches!(result, Err(Error::Io(e)) if e.kind() == io::ErrorKind::UnexpectedEof));
    }
}
