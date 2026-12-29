// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package shells

import (
	"errors"
	"strings"
	"testing"
)

func TestTerminalChangeDirCommandQuotesPath(t *testing.T) {
	got := quotePosix("/tmp/it's here")
	if got != "'/tmp/it'\\''s here'" {
		t.Fatalf("terminalPosixQuotePath=%q", got)
	}
}

func TestTerminalEnvOverridesSizeAndTerm(t *testing.T) {
	env := Environ([]string{"TERM=dumb", "LINES=1", "COLUMNS=2", "KEEP=yes"}, 33, 101)
	want := map[string]string{
		"TERM":         "xterm-256color",
		"COLORTERM":    "truecolor",
		"TERM_PROGRAM": "hexone",
		"LINES":        "33",
		"COLUMNS":      "101",
		"KEEP":         "yes",
		"LANG":         utf8Locale,
		"LC_CTYPE":     utf8Locale,
	}
	for key, value := range want {
		if got := lookupEnvValue(env, key); got != value {
			t.Fatalf("%s=%q want %q in %v", key, got, value, env)
		}
	}
}

func TestTerminalEnvPreservesUTF8Locale(t *testing.T) {
	env := Environ([]string{"LANG=lt_LT.UTF-8", "LC_CTYPE=lt_LT.UTF-8"}, 24, 80)
	if got := lookupEnvValue(env, "LANG"); got != "lt_LT.UTF-8" {
		t.Fatalf("LANG=%q want preserved UTF-8 locale in %v", got, env)
	}
	if got := lookupEnvValue(env, "LC_CTYPE"); got != "lt_LT.UTF-8" {
		t.Fatalf("LC_CTYPE=%q want preserved UTF-8 locale in %v", got, env)
	}
}

func TestTerminalEnvOverridesNonUTF8Locale(t *testing.T) {
	env := Environ([]string{"LANG=C", "LC_CTYPE=C", "LC_ALL=C"}, 24, 80)
	for _, key := range []string{"LANG", "LC_CTYPE", "LC_ALL"} {
		if got := lookupEnvValue(env, key); got != utf8Locale {
			t.Fatalf("%s=%q want %q in %v", key, got, utf8Locale, env)
		}
	}
}

func TestTerminalEnvFixesLCTypeOverridingUTF8Lang(t *testing.T) {
	env := Environ([]string{"LANG=en_US.UTF-8", "LC_CTYPE=C"}, 24, 80)
	if got := lookupEnvValue(env, "LANG"); got != "en_US.UTF-8" {
		t.Fatalf("LANG=%q want preserved UTF-8 locale in %v", got, env)
	}
	if got := lookupEnvValue(env, "LC_CTYPE"); got != utf8Locale {
		t.Fatalf("LC_CTYPE=%q want %q in %v", got, utf8Locale, env)
	}
}

func TestTerminalCommandForWindowsShellSelection(t *testing.T) {
	oldLookPath := LookPath
	oldGetenv := getenv
	LookPath = func(name string) (string, error) {
		switch name {
		case "pwsh.exe", "powershell.exe", "wsl.exe":
			return name, nil
		default:
			return "", errors.New("not found")
		}
	}
	getenv = func(string) string { return "" }
	defer func() {
		LookPath = oldLookPath
		getenv = oldGetenv
	}()

	name, args := commandOn("windows", "auto", `C:\Users\me`)
	if name != "pwsh.exe" || len(args) != 4 || args[0] != "-NoLogo" || args[1] != "-NoExit" || args[2] != "-Command" || args[3] != powerShellPromptHook {
		t.Fatalf("auto command=%q %v, want interactive pwsh with prompt hook", name, args)
	}

	name, args = commandOn("windows", "powershell", `C:\Users\me`)
	if name != "powershell.exe" || len(args) != 4 || args[3] != powerShellPromptHook {
		t.Fatalf("powershell command=%q %v, want interactive powershell with prompt hook", name, args)
	}

	name, args = commandOn("windows", "cmd", `C:\Users\me`)
	if name != "cmd.exe" || strings.Join(args, "\x00") != strings.Join(cmdPromptArgs(), "\x00") {
		t.Fatalf("cmd command=%q %v, want cwd-reporting prompt", name, args)
	}

	name, args = commandOn("windows", "wsl:Ubuntu-24.04", `C:\Users\me`)
	wantArgs := []string{"--distribution", "Ubuntu-24.04", "--cd", `C:\Users\me`}
	if name != "wsl.exe" || strings.Join(args, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("wsl command=%q %v, want wsl.exe %v", name, args, wantArgs)
	}
}

func TestTerminalShellOptionsIncludeDetectedWindowsShells(t *testing.T) {
	oldGetenv := getenv
	getenv = func(string) string { return "" }
	defer func() { getenv = oldGetenv }()

	lookPath := func(name string) (string, error) {
		switch name {
		case "pwsh.exe", "powershell.exe", "wsl.exe":
			return name, nil
		default:
			return "", errors.New("not found")
		}
	}
	options := OptionsFor("windows", lookPath, []string{"Ubuntu", "Debian"})
	got := make([]string, 0, len(options))
	for _, opt := range options {
		got = append(got, opt.Key)
	}
	want := []string{"auto", "pwsh", "powershell", "wsl:Ubuntu", "wsl:Debian"}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("shell options=%v want %v", got, want)
	}

	options = OptionsFor("windows", lookPath, nil)
	got = got[:0]
	for _, opt := range options {
		got = append(got, opt.Key)
	}
	want = []string{"auto", "pwsh", "powershell"}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("shell options without distros=%v want %v", got, want)
	}
}

func TestParseTerminalWSLDistrosUTF16(t *testing.T) {
	data := []byte{
		0xff, 0xfe,
		'U', 0, 'b', 0, 'u', 0, 'n', 0, 't', 0, 'u', 0, '\r', 0, '\n', 0,
		'D', 0, 'e', 0, 'b', 0, 'i', 0, 'a', 0, 'n', 0, '\r', 0, '\n', 0,
	}
	got := parseWSLDistros(data)
	want := []string{"Ubuntu", "Debian"}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("distros=%v want %v", got, want)
	}
}

func TestWindowsPathToWSLPath(t *testing.T) {
	got := WSLPath(`C:\Users\me\My File.txt`)
	want := "/mnt/c/Users/me/My File.txt"
	if got != want {
		t.Fatalf("windowsPathToWSLPath=%q want %q", got, want)
	}
}

func TestTerminalChangeDirCommandConvertsWindowsPathOnlyForWSL(t *testing.T) {
	dir := `C:\Users\ramuc\go\src\hexone\My Assets`

	if got, want := ChangeDir(dir, "wsl", "windows"), "cd '/mnt/c/Users/ramuc/go/src/hexone/My Assets'\r"; got != want {
		t.Fatalf("WSL cd command=%q want %q", got, want)
	}
	if got, want := ChangeDir(dir, "wsl:Ubuntu-24.04", "windows"), "cd '/mnt/c/Users/ramuc/go/src/hexone/My Assets'\r"; got != want {
		t.Fatalf("distro WSL cd command=%q want %q", got, want)
	}
	if got, want := ChangeDir(dir, "powershell", "windows"), `cd "C:\Users\ramuc\go\src\hexone\My Assets"`+"\r"; got != want {
		t.Fatalf("PowerShell cd command=%q want %q", got, want)
	}
	if got, want := ChangeDir(dir, "wsl", "linux"), `cd 'C:\Users\ramuc\go\src\hexone\My Assets'`+"\r"; got != want {
		t.Fatalf("non-Windows cd command=%q want %q", got, want)
	}
}

func lookupEnvValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if len(entry) >= len(prefix) && entry[:len(prefix)] == prefix {
			return entry[len(prefix):]
		}
	}
	return ""
}
