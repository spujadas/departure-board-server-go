# Board protocol

How clients (e.g. the [departure Python library](https://github.com/spujadas/departure-python)) send content to a board server. Use this to write a client, or a server for other hardware.

This describes version 1.0.2 of the [Go server](https://github.com/spujadas/departure-board-server-go), which is the reference. See [other servers](#other-servers) for differences.

In short: a client opens a WebSocket connection, and sends messages that contain, for each part of the board to be changed, an image and how to move it. The server animates the board by itself, so a client only sends a message when the content changes.

- [Connection](#connection)
- [Board and sections](#board-and-sections)
- [Request](#request)
- [Movements](#movements)
- [Response](#response)
- [Validity and limits](#validity-and-limits)
- [Example](#example)
- [Writing a server](#writing-a-server)
- [Other servers](#other-servers)



## Connection

| | |
|---|---|
| Endpoint | WebSocket, `ws://<host>:50051/board` (50051 is the default port) |
| Messages | [MessagePack](https://msgpack.org/): send binary messages |
| Health check | `GET http://<host>:50051/health` returns `200 OK` |

- There's no authentication or encryption: only use the protocol on a network that you trust.
- Connections with an `Origin` header are rejected (HTTP 403). Browsers always send one, so web pages can't write to the board. A client must not send this header: some WebSocket libraries do so by default.
- Keep the connection open for as long as the content should be displayed: **when a client disconnects, the whole board goes back to its idle screen** (the address of the server).
- Several clients may be connected: the latest update of a section wins. They aren't kept apart, so any of them disconnecting resets the whole board.
- The protocol has no version number, and a client can't ask for the size of the board or of its sections: it has to know the layout.



## Board and sections

A board is made of sections, which are rectangles that are updated and animated independently, and identified by an index. The default layout, 192×32 pixels, is:

| `section_index` | Position of the top left corner | Size |
|---|---|---|
| 0 | (0, 0) | 192×10 |
| 1 | (0, 11) | 192×10 |
| 2 | (0, 22) | 192×10 |

Coordinates start at the top left: x increases to the right, and y downwards. Pixels outside sections are black.



## Request

A message is a map. All names are strings, and all sizes, offsets and durations are integers (durations in milliseconds, everything else in pixels).

```
{
  "requests": [                       one for each section to update, others don't change
    {
      "section_index": 0,
      "content": {
        "pixels": <binary>,           w × h × 3 bytes
        "w": 192,
        "h": 10,
        "repeat_x": false,
        "repeat_y": false
      },
      "movements": [ … ],
      "continue_movement": false
    }
  ]
}
```

Fields that are missing, or nil, are 0, false or empty. Unknown fields are ignored. All the sections of a message are updated between the same two frames.

### `content`

The image to display, which may be larger or smaller than the section.

- `pixels` (MessagePack binary): 3 bytes per pixel (red, green, blue), row by row from the top left. Pixel (x, y) starts at byte `(y × w + x) × 3`.
- `w` and `h`: size of the image. If either is 0, nothing is displayed.
- The image is placed at the current offset of the section (see [movements](#movements)), and clipped to the section.
- `repeat_x`: if the right edge of the image is inside the section, the image is displayed a second time, to its right. `repeat_y`: the same, below. It's repeated once only, and never to the left or above, so to scroll an image endlessly without a gap, its size in this direction should be at least that of the section (the Python client adds black pixels).

### `movements` and `continue_movement`

The content is always replaced. What happens to the movement depends on:

| `continue_movement` | `movements` | Result |
|---|---|---|
| false | not empty | New movement, from its start |
| false | empty | The current movement carries on |
| true | any, same `w` and `h` as before | The current movement carries on |
| true | not empty, other `w` or `h` | New movement, from its start |
| true | empty, other `w` or `h` | The current movement carries on |

With `continue_movement`, text that scrolls can be updated without jumping back to the start. Initially, sections don't move. Whatever is already on the board counts, including the idle screen (192×10 in each section) and the content of another client: use false in the first message of a connection, unless the size of the content is different.



## Movements

A movement changes the offset of the content, i.e. the position of its top left corner, relative to that of the section. Negative values are to the left, or upwards.

Each element of `movements` is a map with **exactly one** of these fields (others are missing, or nil):

```
{"no_movement":       {"x_offset_init": 0, "y_offset_init": 0}}

{"static_content":    {"total_duration": 2000,
                       "x_offset_init": 0, "y_offset_init": 0}}

{"scrolling_content": {"step_duration": 100, "total_steps": 10,
                       "delta_x_per_step": 0, "delta_y_per_step": -1,
                       "x_offset_init": 0, "y_offset_init": 0}}
```

| Movement | Effect | Ends |
|---|---|---|
| `no_movement` | Stays at the initial offset | Never |
| `static_content` | Stays at the initial offset | After `total_duration`, or never if it's 0 |
| `scrolling_content` | Moves by (`delta_x_per_step`, `delta_y_per_step`) every `step_duration` | After `total_steps` steps, or never if it's 0 |

**Scrolling** takes its first step immediately: with an initial offset of 0, a delta of -1 and a step duration of 100 ms, the offset is -1 from 0 to 99 ms, -2 from 100 to 199 ms, etc. After `total_steps` steps, the last offset is held for `step_duration` like the others, so the movement lasts `total_steps × step_duration`.

**Single movement:** once it ends, the content stays where it is.

**List of movements:** they're applied in turn, and then again from the first one, forever. Each one starts at the offset at which the previous one ended (this includes the first one, when it's applied again), so only the initial offset of the first movement has an effect, and only the first time. Time past the end of a movement counts towards the next one. A movement that never ends is never followed by the next one.

**Wrapping:** each time that the offset is updated, if the x offset is `-w` or less, a multiple of `w` is added to it, so that it's in the range `-w + 1` to 0 (e.g. `-w` becomes 0). The same applies to the y offset and `h`. This is regardless of `repeat_x` and `repeat_y`, so content that scrolls out to the left or the top always comes back. Offsets to the right and bottom aren't wrapped: content that scrolls out that way doesn't come back.

The movements used by the Python client:

| | `movements` | `repeat` | `continue_movement` |
|---|---|---|---|
| Static row | `no_movement` | No | false |
| Text that scrolls to the left | `scrolling_content`: step of 50 ms, x delta of -1, 0 steps (forever) | x | true |
| Rows shown in turn | `static_content` for 2 s, then `scrolling_content`: step of 100 ms, y delta of -1, as many steps as the distance between rows | y | true |



## Response

The server sends exactly one binary message for each message that it receives, in the same order, with a status for each request:

```
{"statuses": [{"section_index": 0, "status": "ok"}]}
```

| `status` | Meaning |
|---|---|
| `ok` | Section updated |
| `noexists` | There's no such section |
| `invalid` | See [validity](#validity-and-limits) (before version 1.0.2, the server could stop or freeze) |

Requests that don't have the status `ok` change nothing, and don't prevent the others from being applied. Clients should treat any other status as a failure.

If a message can't be decoded, the server closes the connection with code 1007, without a response (before version 1.0.2, it ignored the message). If it's too large, the code is 1009.



## Validity and limits

| | |
|---|---|
| Message | At most 4 MiB |
| `w`, `h` | 0 to 4096 |
| `pixels` | Exactly `w × h × 3` bytes |
| Each movement | Exactly one kind |
| `total_duration` | 0 to 86 400 000 (24 hours) |
| `step_duration` | 1 to 86 400 000 |
| `total_steps` | 0 or more, with `total_steps × step_duration` at most 86 400 000 |
| Initial offsets, deltas | -65 536 to 65 536 |



## Example

This Python client scrolls a green bar on the top row of the board for 10 seconds (`pip install msgpack websockets`):

```python
import time

import msgpack
from websockets.sync.client import connect

WIDTH, HEIGHT = 192, 10
GREEN, BLACK = bytes([0, 255, 0]), bytes(3)

row = GREEN * 20 + BLACK * (WIDTH - 20)
request = {
    "requests": [
        {
            "section_index": 0,
            "content": {
                "pixels": row * HEIGHT,
                "w": WIDTH,
                "h": HEIGHT,
                "repeat_x": True,
                "repeat_y": False,
            },
            "movements": [
                {
                    "scrolling_content": {
                        "step_duration": 50,
                        "total_steps": 0,
                        "delta_x_per_step": -1,
                        "delta_y_per_step": 0,
                        "x_offset_init": 0,
                        "y_offset_init": 0,
                    }
                }
            ],
            "continue_movement": False,
        }
    ]
}

with connect("ws://localhost:50051/board") as ws:
    ws.send(msgpack.packb(request))
    print(msgpack.unpackb(ws.recv()))
    time.sleep(10)
```

It prints `{'statuses': [{'section_index': 0, 'status': 'ok'}]}`. To try it without hardware, start the server with `go run . -display virtual`, in a terminal that's at least 192 columns wide.



## Writing a server

- Receive messages and animate the board independently, e.g. in two threads with a lock: the board carries on moving between messages, for as long as clients are connected.
- For each frame, update the movement of each section with the time elapsed since the previous frame, rather than by a fixed amount, then draw the sections on a black background. The Go server draws 30 frames per second.
- Several steps may be due in the same frame.
- Check messages before applying them: see [validity](#validity-and-limits).
- To work with the Python client as is, use the default layout.

[`testdata/protocol.json`](testdata/protocol.json) contains test cases, as messages, expected responses, and the pixels that should be lit after a given time. Its format is described at the top of the file. The Go server runs them in `server/protocol_test.go`.



## Other servers

The [Python back ends](https://github.com/spujadas/departure-board-servers-python) (virtual boards for development) implement the same messages and layout, but not everything above. In particular, they don't reject invalid requests or connections from web pages, have no health check, accept any path, and don't reset the board when a client disconnects.
