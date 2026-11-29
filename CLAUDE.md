# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Run (virtual display, no hardware required)
go run . -display virtual

# Run with custom options
go run . -addr :50051 -width 192 -height 32 -fps 30 -display virtual

# Build (standard, virtual display only)
go build .

# Build for Raspberry Pi with physical LED matrix (run on the Pi, not cross-compiled)
# Requires rpi-rgb-led-matrix headers/lib installed to /usr/local (see Pi setup below)
go build -tags led .

# Run tests
go test ./...

# Run tests for a specific package
go test ./board/...
```

## Architecture

This is a Go WebSocket server that drives a physical split-flap / LED departure board display. Clients push pixel content and animation instructions; the server composites and animates it at a fixed frame rate.

### Request flow

1. A client connects to `ws://<host>/board` and sends **MessagePack-encoded** `BoardSectionsUpdateRequest` messages.
2. Each request targets one or more named sections by index, carrying raw RGB pixel bytes and a list of `Movement` descriptors.
3. The server calls `BoardSection.ApplyUpdate`, which replaces the section's content and (unless `ContinueMovement` is true and dimensions are unchanged) rebuilds its movement.
4. An independent animation loop (goroutine in `server.go`) ticks at the configured FPS, calls `Board.Update` → `Board.Frame` → `Display.Render`.

### Key packages

- **`board`** — pure animation logic, no I/O. `Board` owns a slice of `BoardSection`s, each with a `SectionContent` (raw pixel buffer) and a `Movement`. `Movement` is an interface with three concrete types: `noMovement`, `staticContent` (timed hold), and `scrollingContent` (pixel-stepping scroll). Multiple movements chain into a `movementCycle` that sequences segments and forwards leftover time between them.

- **`messages`** — MessagePack wire types only. Every field carries an explicit `msgpack` struct tag matching the client protocol.

- **`display`** — `Display` interface with two implementations: `Virtual` (no-op, for development) and `LEDMatrix` (CGo wrapper around `rpi-rgb-led-matrix`). The LED implementation is behind the `led` build tag; the stub in `led_matrix_stub.go` satisfies the linker on non-Pi builds.

- **`server`** — HTTP server with two endpoints: `/board` (WebSocket), `/health` (200 OK). A single `sync.Mutex` serialises animation-loop reads and WebSocket-handler writes to the board.

### Display layout

The default board is 192×32 pixels divided into three 192×10 rows at y=0, y=11, y=22. This is hardcoded in `main.go:newBoard`. Sections are composited in order; each section clips to its `OutputW`×`OutputH` box.

### Pixel format

Frames are flat byte slices: pixel at (x, y) starts at `(y*width + x) * 3` (R, G, B). Content and frame buffers use the same layout. The LED backend passes each pixel directly to the C library per-pixel; there is no DMA or bulk transfer.

## Raspberry Pi setup (Pi Zero W)

The physical board is a Pi Zero W running Raspberry Pi OS. The Go server must be built natively on the Pi — CGo cross-compilation from Windows is not practical.

The Pi root filesystem is mounted read-only (`ro` in `/etc/fstab`). Run `rw` before making any changes; run `ro` when done.

### Deploying updates

From Windows, copy the source:

```powershell
scp -r departure-board-server-go\. pi@<pi-host>:~/departure-board-server-go/
```

Then SSH in and run:

```bash
rw

# Build (use ~/build-tmp because /tmp is a 256 MB tmpfs; still needed for CGo linker)
cd ~/departure-board-server-go
mkdir -p ~/build-tmp && TMPDIR=~/build-tmp go build -tags led -o departure-board . && rm -rf ~/build-tmp

# Install binary and service
sudo cp departure-board /usr/local/bin/
sudo cp departure-board.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable departure-board
sudo systemctl restart departure-board

ro
```

### rpi-rgb-led-matrix

The library must be built from source and installed to `/usr/local` before building with `-tags led`. **If you see a GCC LTO version mismatch error, rebuild the library** (happens after OS/GCC upgrades):

```bash
rw
cd ~/rpi-rgb-led-matrix
make clean && make
sudo cp lib/librgbmatrix.a /usr/local/lib/
ro
```

First-time install:

```bash
git clone https://github.com/hzeller/rpi-rgb-led-matrix.git
cd rpi-rgb-led-matrix
git checkout d110602^   # last commit before Pi 5 / RP1 support (Pi Zero GCC can't compile RP1 code)
make
sudo mkdir -p /usr/local/include/rpi-rgb-led-matrix
sudo cp include/*.h /usr/local/include/rpi-rgb-led-matrix/
sudo cp lib/librgbmatrix.a /usr/local/lib/
```

The `led_matrix.go` CGo directives hardcode `/usr/local/include/rpi-rgb-led-matrix` and `/usr/local/lib`, matching the above install paths.

### Hardware

- 3 × 64×32 LED matrix panels chained → 192×32 total, Adafruit HAT GPIO mapping
- Demo test: `sudo examples-api-use/demo -D1 --led-gpio-mapping=adafruit-hat --led-cols=192 --led-rows=32 --led-brightness=50 <file.ppm>`

### Performance (Pi Zero)

The `rpi-rgb-led-matrix` library runs a dedicated PWM scan thread in a tight loop at all times — even with a blank display — to maintain the matrix via software PWM. On a Pi Zero this dominates CPU usage.

Current optimisations in `display/led_matrix.go`:

| Setting | Value | Why |
|---|---|---|
| `pwm_bits` | 7 | Reduces PWM cycles by ~16× vs default 11; imperceptible for text |
| `gpio_slowdown` | 1 | Pi Zero requires GPIO slowdown or writes race the hardware |
| `limit_refresh_rate_hz` | 120 | Caps the PWM scan thread to 120 Hz (4× the 30 FPS target); without a cap the thread runs unlimited |
| `disable_busy_waiting` | 1 | Sleeps between scans instead of spinning; requires `limit_refresh_rate_hz` to be set |
| Canvas | offscreen + vsync swap | Eliminates write/scan-thread contention on the live canvas |

`led_matrix_create_from_options_and_rt_options` is used (not the simpler `led_matrix_create_from_options`) so that `RGBLedRuntimeOptions.gpio_slowdown` can be set in code rather than via command-line args.

**Render path note:** The library's `led_canvas_set_pixels` and `set_image` C API functions are per-pixel loops internally — the canvas stores a GPIO bit-plane buffer (not RGB), so each pixel write fans out to `pwm_bits` scattered memory locations. There is no bulk transfer path. The current `render_frame` CGo helper (one CGo call per frame, loop in C) is already the optimal approach for the C API.

Further tuning levers if CPU needs to drop more:
- `opts.pwm_bits` — can go as low as 5 for text-only content
- `opts.limit_refresh_rate_hz` — lower values (e.g. 60) reduce CPU further with no visible impact at 30 FPS
- `opts.pwm_lsb_nanoseconds` — increasing widens PWM pulses, slowing the thread

Go adds ~10% CPU over a C++ equivalent (goroutine scheduler, idle GC); Rust would be similar to C++ but not worth rewriting for that margin.

### Environment variables

| Variable | Effect |
|---|---|
| `DEPARTURE_BOARD_ADDR` | Overrides the `-addr` flag at startup |
