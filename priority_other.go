//go:build !windows

package main

// raisePriority: only Windows starts NetMerge below normal priority.
func raisePriority() string { return "" }
