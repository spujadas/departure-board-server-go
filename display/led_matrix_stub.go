//go:build !led

package display

import "fmt"

// newLEDDisplay is a compile-time stub for non-Pi builds.
// Build with -tags led on the Pi to get the real implementation.
func NewLEDDisplay(width, height int) (Display, error) {
	return nil, fmt.Errorf("LED display not available in this build (rebuild with -tags led on the Pi)")
}
