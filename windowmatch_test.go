package main

import "testing"

func TestOnlyNetMergesOwnWindowIsBroughtUp(t *testing.T) {
	cases := []struct {
		title, exe string
		want       bool
	}{
		{"NetMerge · Overview", `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`, true},
		{"NetMerge", `C:\Program Files\Google\Chrome\Application\chrome.exe`, true},
		// the Claude app (built on Chrome too) showing a chat about NetMerge: the tray click opened nothing
		{"NetMerge · Overview", `C:\Users\x\AppData\Local\AnthropicClaude\app-1.0\claude.exe`, false},
		{"NetMerge outages and fixes", `C:\Program Files\Google\Chrome\Application\chrome.exe`, false},
		{"NetMerge · Overview - Google Chrome", `C:\Program Files\Google\Chrome\Application\chrome.exe`, false},
		{"NetMerge - Visual Studio Code", `C:\Users\x\AppData\Local\Programs\Microsoft VS Code\Code.exe`, false},
		{"NetMerge · Overview", "", false},
	}
	for _, c := range cases {
		if got := isNetMergeWindow(c.title, c.exe); got != c.want {
			t.Errorf("%q in %s: got %v, want %v", c.title, c.exe, got, c.want)
		}
	}
}
