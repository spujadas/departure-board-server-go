# Departure board server (Go)

A Go WebSocket server that drives the departure board display. Clients (the [departure Python library](https://github.com/spujadas/departure-python)) push pixel content and animation instructions over WebSocket (MessagePack wire format); the server composites the content and animates it at a fixed frame rate.

Two display backends are supported:

- **Virtual** — draws in the terminal (which needs to be at least as wide as the board, i.e. 192 columns by default); for local development on any OS.
- **LED matrix** — CGo wrapper around [rpi-rgb-led-matrix](https://github.com/hzeller/rpi-rgb-led-matrix); runs on Raspberry Pi with physical LED panels.



## Requirements

- Go 1.21+
- For the LED matrix backend: a Raspberry Pi with `rpi-rgb-led-matrix` built and installed to `/usr/local` (see [Raspberry Pi setup](#raspberry-pi-setup) below).



## Running

### Virtual display (development)

```bash
go run . -display virtual
```

With explicit options:

```bash
go run . -addr :50051 -width 192 -height 32 -fps 30 -display virtual
```

### LED matrix (Raspberry Pi)

Build natively on the Pi (CGo cross-compilation from other platforms is not practical):

```bash
go build -tags led -o departure-board .
sudo ./departure-board -display led -addr :50051 -width 192 -height 32 -fps 30
```



## Configuration

### Flags

| Flag | Default | Description |
|---|---|---|
| `-addr` | `:50051` | Listen address |
| `-display` | `virtual` | Display backend: `virtual` or `led` |
| `-width` | `192` | Board width in pixels |
| `-height` | `32` | Board height in pixels |
| `-fps` | `30` | Animation frame rate |

### Environment variables

| Variable | Description |
|---|---|
| `DEPARTURE_BOARD_ADDR` | Overrides the `-addr` flag |

### Board layout

The default 192×32 board has three sections (hardcoded in `main.go:newBoard`):

```
x=0                                x=191
 ┌──────────────────────────────────┐  y=0
 │  Section 0  (192 × 10 px)        │
 │  Station / header                 │
 ├──────────────────────────────────┤  y=11
 │  Section 1  (192 × 10 px)        │
 │  First departure                  │
 ├──────────────────────────────────┤  y=22
 │  Section 2  (192 × 10 px)        │
 │  Further departures               │
 └──────────────────────────────────┘  y=31
```



## HTTP endpoints

| Method | Path | Description |
|---|---|---|
| `GET` | `/health` | Returns `200 OK` |
| `WS` | `/board` | WebSocket — accepts `BoardSectionsUpdateRequest` (MessagePack); connections from web pages (i.e. with an `Origin` header) are rejected |



## Wire protocol

Clients send **MessagePack-encoded** `BoardSectionsUpdateRequest` messages to `ws://<host>/board`. Each message targets one or more board sections by index and carries:

- raw RGB pixel bytes (`content_w × content_h × 3`),
- a list of `Movement` descriptors (no movement / static hold / scrolling),
- `continue_movement` flag — if true and dimensions are unchanged, the existing movement state is preserved.

See `messages/messages.go` for field definitions. The Python client implementation is in `departure-python/departure/board/`.



## Tests

```bash
go test ./...
```



## Raspberry Pi setup

The physical board is a Raspberry Pi Zero W running Raspberry Pi OS. The server must be built natively on the Pi.

### Deploying

On the Pi, clone the repository (or run `git pull` if it's already cloned), and build:

```bash
git clone https://github.com/spujadas/departure-board-server-go.git
cd departure-board-server-go
mkdir -p ~/build-tmp && TMPDIR=~/build-tmp go build -tags led -o departure-board . && rm -rf ~/build-tmp
```

Install as a systemd service:

```bash
sudo cp departure-board /usr/local/bin/
sudo cp departure-board.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable departure-board
sudo systemctl restart departure-board
```

### Installing rpi-rgb-led-matrix

```bash
git clone https://github.com/hzeller/rpi-rgb-led-matrix.git
cd rpi-rgb-led-matrix
git checkout d110602^   # last commit before Pi 5 / RP1 support (Pi Zero GCC can't compile RP1 code)
make
sudo mkdir -p /usr/local/include/rpi-rgb-led-matrix
sudo cp include/*.h /usr/local/include/rpi-rgb-led-matrix/
sudo cp lib/librgbmatrix.a /usr/local/lib/
```

If you see a GCC LTO version mismatch error after an OS or GCC upgrade, rebuild the library:

```bash
cd ~/rpi-rgb-led-matrix && make clean && make
sudo cp lib/librgbmatrix.a /usr/local/lib/
```

### Hardware

- 3 × 64×32 LED matrix panels chained → 192×32 total
- Adafruit HAT GPIO mapping
- Pi Zero W (~50% CPU at 30 FPS; PWM scan thread dominates)



## About

Written by [Sébastien Pujadas](https://pujadas.net/), released under the [MIT license](https://github.com/spujadas/departure-board-server-go/blob/master/LICENSE).
