# GPU HUD

Multi-host GPU / CPU / memory monitor for Linux desktops. Rust sampling core + Go native UI (no webview), built on [egoist/mygo](https://github.com/egoist/mygo).

- **Multi-host dashboard** — one block per host (local always first), remote hosts sampled over SSH (`hud --sample-once` + JSON contract), offline after 2 consecutive failures.
- **Per-host process & port tables** — GPU processes + system processes (tree/flat toggle), listening ports with LLM/web/proxy classification, three-state column sorting, header-sorted by default CPU-desc.
- **Compact meters** — `46/122GiB` style integers, semantic-color trend graphs (green/orange/red at 60/85%).
- **Settings as an independent OS window** — draggable anywhere; dark mode, EN/中文 i18n, window transparency, background image (in-app file picker + drag-drop), font size, sampling interval, remote host management, port classification; persisted to `~/.config/gpu-hud-mygo/config.json`.
- **Lucide icon set** (ISC), monochrome PNGs embedded and tinted at draw time.

## Architecture

```
core/hudcore/          Rust cdylib (NVML + /proc sampling)  <- FFI ->  hudcore.go
*.go                   mygo UI: dashboard / ports / settings / remote ssh supervisor
CONTRACT.md            C ABI + JSON snapshot contract (append-only extensions)
```

Sampling lives in Rust (`hudcore_sample`), the Go side only draws and supervises remote hosts over SSH. The contract is append-only: new fields are added, never reshaped.

## Build

Rust core (arm64 example; adjust target dir):

```sh
cd core/hudcore/rust
CARGO_TARGET_DIR=../../../work/rust-target cargo build --release
```

Go UI (mygo replaces to a local checkout):

```sh
go build -trimpath -ldflags '-s -w' -o bin/hud .
```

## Run

```sh
LD_LIBRARY_PATH=. MYGO_NATIVE_HUDCORE=libhudcore.so MYGO_GPU=1 ./bin/hud
```

Remote hosts: add `user@host` in Settings → remote section; the app runs `ssh <host> ~/bin/hud --sample-once` (needs the same binary deployed on the remote).

## License

MIT (icon set Lucide, ISC).