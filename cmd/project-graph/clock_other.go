//go:build !windows

package main

import "time"

func sampleClock() func() time.Duration {
	start := time.Now()
	return func() time.Duration { return time.Since(start) }
}
