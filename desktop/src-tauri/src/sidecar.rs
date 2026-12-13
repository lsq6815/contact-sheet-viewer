use std::io::{BufRead, BufReader, Read, Write};
use std::net::TcpStream;
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::mpsc;
use std::sync::Mutex;
use std::time::Duration;

use serde::{Deserialize, Serialize};

const HANDSHAKE_TIMEOUT: Duration = Duration::from_secs(20);
const READY_TIMEOUT: Duration = Duration::from_secs(15);

#[derive(Clone, Debug, Deserialize, Serialize)]
pub struct Handshake {
    pub port: u16,
    pub token: String,
    pub version: String,
}

pub struct Sidecar {
    child: Mutex<Option<Child>>,
    handshake: Handshake,
}

impl Sidecar {
    pub fn start() -> Result<Self, String> {
        let (child, handshake) = spawn()?;
        Ok(Self {
            child: Mutex::new(Some(child)),
            handshake,
        })
    }

    pub fn port(&self) -> u16 {
        self.handshake.port
    }

    pub fn stop(&self) {
        if let Ok(mut guard) = self.child.lock() {
            if let Some(child) = guard.take() {
                stop_child(child);
            }
        }
    }
}

impl Drop for Sidecar {
    fn drop(&mut self) {
        self.stop();
    }
}

fn spawn() -> Result<(Child, Handshake), String> {
    let path = sidecar_path()?;
    let mut command = Command::new(&path);
    command
        .args(["serve", "--port", "0", "--open=false"])
        .env("CSVIEWER_DESKTOP", "1")
        .stdout(Stdio::piped())
        .stderr(Stdio::inherit());

    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        command.creation_flags(CREATE_NO_WINDOW);
    }

    let mut child = command
        .spawn()
        .map_err(|error| format!("start sidecar {}: {error}", path.display()))?;

    let stdout = match child.stdout.take() {
        Some(stdout) => stdout,
        None => {
            stop_child(child);
            return Err("sidecar stdout is unavailable".to_string());
        }
    };

    let (sender, receiver) = mpsc::channel();
    std::thread::spawn(move || {
        let mut line = String::new();
        let result = BufReader::new(stdout).read_line(&mut line).map(|_| line);
        let _ = sender.send(result);
    });

    let line = match receiver.recv_timeout(HANDSHAKE_TIMEOUT) {
        Ok(Ok(line)) => line,
        Ok(Err(error)) => {
            stop_child(child);
            return Err(format!("read sidecar handshake: {error}"));
        }
        Err(_) => {
            stop_child(child);
            return Err("timed out waiting for the sidecar handshake".to_string());
        }
    };

    let handshake = parse_handshake(&line)?;

    Ok((child, handshake))
}

fn parse_handshake(line: &str) -> Result<Handshake, String> {
    let handshake: Handshake = serde_json::from_str(line.trim())
        .map_err(|error| format!("parse sidecar handshake {line:?}: {error}"))?;
    if handshake.port == 0 {
        return Err("sidecar reported port 0".to_string());
    }
    Ok(handshake)
}

fn sidecar_path() -> Result<PathBuf, String> {
    if let Ok(path) = std::env::var("CSVIEWER_SIDECAR") {
        if !path.is_empty() {
            return Ok(PathBuf::from(path));
        }
    }

    let executable =
        std::env::current_exe().map_err(|error| format!("locate desktop executable: {error}"))?;
    let dir = executable
        .parent()
        .ok_or_else(|| "desktop executable has no parent directory".to_string())?;
    let name = if cfg!(windows) {
        "csviewer.exe"
    } else {
        "csviewer"
    };

    let candidates = [dir.join(name), dir.join("binaries").join(name)];
    for candidate in &candidates {
        if candidate.is_file() {
            return Ok(candidate.clone());
        }
    }

    #[cfg(windows)]
    if let Ok(entries) = std::fs::read_dir(dir) {
        for entry in entries.flatten() {
            let path = entry.path();
            let file_name = path
                .file_name()
                .and_then(|value| value.to_str())
                .unwrap_or_default();
            if file_name.starts_with("csviewer")
                && file_name.ends_with(".exe")
                && file_name != "csviewer-desktop.exe"
                && path.is_file()
            {
                return Ok(path);
            }
        }
    }

    Err(format!(
        "csviewer sidecar not found; looked in {}",
        candidates
            .iter()
            .map(|path| path.display().to_string())
            .collect::<Vec<_>>()
            .join(", ")
    ))
}

fn stop_child(mut child: Child) {
    #[cfg(windows)]
    {
        let _ = Command::new("taskkill")
            .args(["/PID", &child.id().to_string(), "/T", "/F"])
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status();
    }
    let _ = child.kill();
    let _ = child.wait();
}

pub fn selftest() -> Result<String, String> {
    let (child, handshake) = spawn()?;
    let result = run_selftest(&handshake);
    stop_child(child);
    result
}

fn run_selftest(handshake: &Handshake) -> Result<String, String> {
    let health = wait_for_http(handshake.port, "/healthz", "200")?;
    if !health.contains("\"status\"") && !health.contains("ok") {
        return Err(format!("unexpected /healthz body: {health}"));
    }

    let ui = wait_for_http(handshake.port, "/", "200")?;
    if !ui.contains("id=\"root\"") && !ui.to_lowercase().contains("<html") {
        return Err(format!("unexpected UI body: {ui}"));
    }

    serde_json::to_string(&serde_json::json!({
        "ok": true,
        "port": handshake.port,
        "version": handshake.version,
        "health": true,
        "ui": true,
    }))
    .map_err(|error| error.to_string())
}

fn wait_for_http(port: u16, path: &str, expected_status: &str) -> Result<String, String> {
    let deadline = std::time::Instant::now() + READY_TIMEOUT;
    let mut last_error = String::new();
    while std::time::Instant::now() < deadline {
        match http_get(port, path) {
            Ok((status, body)) if status == expected_status => return Ok(body),
            Ok((status, body)) => {
                last_error = format!("{path} returned {status}: {body}");
            }
            Err(error) => last_error = error,
        }
        std::thread::sleep(Duration::from_millis(100));
    }
    Err(format!(
        "sidecar did not become ready on port {port}: {last_error}"
    ))
}

fn http_get(port: u16, path: &str) -> Result<(String, String), String> {
    let mut stream = TcpStream::connect(("127.0.0.1", port))
        .map_err(|error| format!("connect to sidecar: {error}"))?;
    stream
        .set_read_timeout(Some(Duration::from_secs(5)))
        .map_err(|error| format!("set read timeout: {error}"))?;

    write!(
        stream,
        "GET {path} HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nConnection: close\r\n\r\n"
    )
    .map_err(|error| format!("write request: {error}"))?;

    let mut response = String::new();
    stream
        .read_to_string(&mut response)
        .map_err(|error| format!("read response: {error}"))?;

    let status = response
        .lines()
        .next()
        .and_then(|line| line.split_whitespace().nth(1))
        .ok_or_else(|| "missing HTTP status line".to_string())?
        .to_string();

    let body = response
        .split_once("\r\n\r\n")
        .map(|(_, body)| body.to_string())
        .unwrap_or_default();

    Ok((status, body))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_a_sidecar_handshake() {
        let handshake =
            parse_handshake(r#"{"port":54321,"token":"secret-token","version":"0.2.0"}"#)
                .expect("valid handshake");

        assert_eq!(handshake.port, 54321);
        assert_eq!(handshake.token, "secret-token");
        assert_eq!(handshake.version, "0.2.0");
    }

    #[test]
    fn ignores_surrounding_whitespace() {
        let handshake =
            parse_handshake("  {\"port\":8787,\"token\":\"t\",\"version\":\"dev\"}\r\n")
                .expect("valid handshake");

        assert_eq!(handshake.port, 8787);
        assert_eq!(handshake.version, "dev");
    }

    #[test]
    fn rejects_malformed_handshakes() {
        assert!(parse_handshake("not-json").is_err());
        assert!(parse_handshake(r#"{"port":0,"token":"t","version":"dev"}"#).is_err());
        assert!(parse_handshake(r#"{"token":"t","version":"dev"}"#).is_err());
    }
}
