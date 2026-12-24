package main

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows timer ticks can be longer than the entire Draw callback.
func sampleClock() func() time.Duration {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	counter := kernel.NewProc("QueryPerformanceCounter").Addr()
	var frequency, ticks int64
	syscall.SyscallN(kernel.NewProc("QueryPerformanceFrequency").Addr(), uintptr(unsafe.Pointer(&frequency)))
	// The native UI thread owns both the callback and the counter storage.
	return func() time.Duration {
		syscall.SyscallN(counter, uintptr(unsafe.Pointer(&ticks)))
		return time.Duration(ticks/frequency)*time.Second + time.Duration(ticks%frequency)*time.Second/time.Duration(frequency)
	}
}
