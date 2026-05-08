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
*/
import "C"
import (
	"fmt"
	"unsafe"
)

type LEDMatrix struct {
	matrix *C.struct_RGBLedMatrix
	canvas *C.struct_LedCanvas
	width  int
	height int
}

func NewLEDDisplay(width, height int) (*LEDMatrix, error) {
	var opts C.struct_RGBLedMatrixOptions
	opts.rows = C.int(height)
	opts.cols = C.int(width / 3) // assumes 3 chained 64-wide panels
	opts.chain_length = 3

	matrix := C.led_matrix_create_from_options(&opts, nil, nil)
	if matrix == nil {
		return nil, fmt.Errorf("failed to create LED matrix")
	}
	canvas := C.led_matrix_get_canvas(matrix)

	return &LEDMatrix{matrix: matrix, canvas: canvas, width: width, height: height}, nil
}

func (m *LEDMatrix) Render(frame []byte, width, height int) error {
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := (y*width + x) * 3
			C.led_canvas_set_pixel(m.canvas,
				C.int(x), C.int(y),
				C.uint8_t(frame[idx]),
				C.uint8_t(frame[idx+1]),
				C.uint8_t(frame[idx+2]),
			)
		}
	}
	_ = unsafe.Pointer(nil) // keep unsafe import used
	return nil
}

func (m *LEDMatrix) Close() error {
	C.led_matrix_delete(m.matrix)
	return nil
}
