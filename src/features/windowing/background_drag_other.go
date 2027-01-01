//go:build !darwin

package windowing

import "unsafe"

// DragFromBackground is only needed on macOS.
func DragFromBackground(unsafe.Pointer, float64) {}
