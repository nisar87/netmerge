//go:build !windows

package main

import (
	"syscall"
	"time"
)

// platformLoad: outside Windows (development and CI) only NetMerge's own processor time is read.
func platformLoad(r *loadReading) {
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) == nil {
		r.own = time.Duration(u.Utime.Nano() + u.Stime.Nano())
	}
}
