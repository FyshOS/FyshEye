//go:build !darwin

package main

// processFootprint is only needed on macOS, elsewhere the resident size of a
// process is the figure that system monitors report.
func processFootprint(int32) (uint64, bool) {
	return 0, false
}
