//go:build led

package display

// LEDMatrix wraps the rpi-rgb-led-matrix C library via CGo.
// Build with: go build -tags led
//
// Prerequisites on the Pi:
//   git clone https://github.com/hzeller/rpi-rgb-led-matrix
//   cd rpi-rgb-led-matrix && make
//
// Then set CGO_CFLAGS / CGO_LDFLAGS to point at the library headers and .a:
//   export CGO_CFLAGS="-I/path/to/rpi-rgb-led-matrix/include"
//   export CGO_LDFLAGS="-L/path/to/rpi-rgb-led-matrix/lib -lrgbmatrix -lstdc++ -lm"

/*
#cgo CFLAGS: -I/usr/local/include/rpi-rgb-led-matrix
#cgo LDFLAGS: -L/usr/local/lib -lrgbmatrix -lstdc++ -lm
#include "led-matrix-c.h"
#include <stdlib.h>
#include <stdint.h>

static void opts_disable_busy_waiting(struct RGBLedMatrixOptions *opts) {
    opts->disable_busy_waiting = 1;
}

static void render_frame(struct LedCanvas *canvas, int width, int height, const uint8_t *frame) {
    for (int y = 0; y < height; y++) {
        for (int x = 0; x < width; x++) {
            int idx = (y * width + x) * 3;
            led_canvas_set_pixel(canvas, x, y, frame[idx], frame[idx+1], frame[idx+2]);
        }
    }
}
*/
import "C"
import (
	"fmt"
	"unsafe"
)

type LEDMatrix struct {
	matrix    *C.struct_RGBLedMatrix
	offscreen *C.struct_LedCanvas
	width     int
	height    int
}

func NewLEDDisplay(width, height int) (*LEDMatrix, error) {
	mapping := C.CString("adafruit-hat")
	defer C.free(unsafe.Pointer(mapping))

	var opts C.struct_RGBLedMatrixOptions
	opts.hardware_mapping = mapping
	opts.rows = C.int(height)
	opts.cols = C.int(width / 3) // assumes 3 chained 64-wide panels
	opts.chain_length = 3
	opts.pwm_bits = 5            // 5-bit PWM sufficient for text; reduces PWM thread CPU
	opts.limit_refresh_rate_hz = 60 // cap PWM scan thread at 2× FPS; lower values reduce CPU more
	C.opts_disable_busy_waiting(&opts) // sleep between scans instead of spinning; reduces CPU ~90% → ~50%

	var rtOpts C.struct_RGBLedRuntimeOptions
	rtOpts.gpio_slowdown = 1 // Pi Zero requires slowdown=1

	matrix := C.led_matrix_create_from_options_and_rt_options(&opts, &rtOpts)
	if matrix == nil {
		return nil, fmt.Errorf("failed to create LED matrix")
	}

	offscreen := C.led_matrix_create_offscreen_canvas(matrix)

	return &LEDMatrix{matrix: matrix, offscreen: offscreen, width: width, height: height}, nil
}

// Render writes frame to the offscreen canvas and swaps it to the display on
// the next vsync, eliminating write/scan-thread contention on the live canvas.
func (m *LEDMatrix) Render(frame []byte, width, height int) error {
	if len(frame) == 0 {
		return nil
	}
	C.render_frame(m.offscreen, C.int(width), C.int(height), (*C.uint8_t)(unsafe.Pointer(&frame[0])))
	m.offscreen = C.led_matrix_swap_on_vsync(m.matrix, m.offscreen)
	return nil
}

func (m *LEDMatrix) Close() error {
	C.led_matrix_delete(m.matrix)
	return nil
}
