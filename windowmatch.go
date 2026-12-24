package main

import (
	"path/filepath"
	"strings"
)

// isNetMergeWindow tells whether a window is NetMerge's own app window (an Edge or Chrome window opened with
// --app, whose title is the page's: "NetMerge" or "NetMerge · Overview"). Many programs are built on Chrome and
// have windows of the same kind; one whose title merely starts with "NetMerge" (the Claude app showing a chat
// about NetMerge, an editor with the NetMerge folder open) was taken for NetMerge's window and brought up instead,
// so clicking the tray icon opened nothing. A normal browser window showing NetMerge in a tab ("… - Google
// Chrome") is not it either.
func isNetMergeWindow(title, exe string) bool {
	switch strings.ToLower(filepath.Base(strings.ReplaceAll(exe, `\`, "/"))) {
	case "msedge.exe", "chrome.exe":
	default:
		return false
	}
	if title != "NetMerge" && !strings.HasPrefix(title, "NetMerge · ") {
		return false
	}
	for _, browser := range []string{" - Google Chrome", " - Microsoft Edge", " - Microsoft\u200b Edge"} {
		if strings.Contains(title, browser) {
			return false
		}
	}
	return true
}
