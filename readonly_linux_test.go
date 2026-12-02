//go:build linux

package gofasthtml

import (
	"sync"
	"syscall"
	"unsafe"
)

func init() { readOnlyHook = readOnlyCopy }

var (
	readOnlyMu   sync.Mutex
	readOnlyMaps = map[uintptr]int{} // start: length
)

// readOnlyCopy gives a copy of b in memory that faults on a write, and
// the function that frees it: a write into the text being read stops the
// test where it is made. b already in such memory is given as it is.
func readOnlyCopy(b []byte) ([]byte, func()) {
	if len(b) == 0 {
		return b, func() {}
	}
	p := uintptr(unsafe.Pointer(unsafe.SliceData(b)))
	readOnlyMu.Lock()
	for start, n := range readOnlyMaps {
		if p >= start && p < start+uintptr(n) {
			readOnlyMu.Unlock()
			return b, func() {}
		}
	}
	readOnlyMu.Unlock()
	page := syscall.Getpagesize()
	mem, err := syscall.Mmap(-1, 0, (len(b)+page-1)/page*page, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		panic(err)
	}
	copy(mem, b)
	if err := syscall.Mprotect(mem, syscall.PROT_READ); err != nil {
		panic(err)
	}
	start := uintptr(unsafe.Pointer(unsafe.SliceData(mem)))
	readOnlyMu.Lock()
	readOnlyMaps[start] = len(mem)
	readOnlyMu.Unlock()
	return mem[:len(b):len(b)], func() {
		readOnlyMu.Lock()
		delete(readOnlyMaps, start)
		readOnlyMu.Unlock()
		if err := syscall.Munmap(mem); err != nil {
			panic(err)
		}
	}
}
