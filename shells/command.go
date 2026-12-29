// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

// Package shells knows the shells of each system: how to start them, what
// environment they need, and where a running one is, locally or over SSH.
package shells

import (
	"context"
	"hexone/fm"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const utf8Locale = "C.UTF-8"

var (
	// LookPath finds a program. Tests replace it.
	LookPath = exec.LookPath
	getenv   = os.Getenv
)

// Option is a shell that the user can choose.
type Option struct {
	Key   string
	Label string
}

// Options lists the shells found on this computer.
func Options() []Option {
	return OptionsFor(runtime.GOOS, LookPath, wslDistros())
}

// OptionsFor lists the shells of a system, given how to look for programs.
func OptionsFor(goos string, lookPath func(string) (string, error), wslDistros []string) []Option {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	options := []Option{{Key: "auto", Label: "Auto"}}
	add := func(key, label string) {
		key = strings.TrimSpace(key)
		if key == "" {
			return
		}
		if normalized, ok := fm.NormalizeKnownViewerShell(key); ok {
			key = normalized
		}
		for _, opt := range options {
			if strings.EqualFold(opt.Key, key) {
				return
			}
		}
		options = append(options, Option{Key: key, Label: label})
	}

	if goos == "windows" {
		if FindProgram(lookPath, "pwsh.exe", "pwsh") != "" {
			add("pwsh", "PS 7")
		}
		if FindProgram(lookPath, "powershell.exe", "powershell") != "" {
			add("powershell", "Win PS")
		}
		if FindProgram(lookPath, "wsl.exe", "wsl") != "" {
			for _, distro := range wslDistros {
				distro = strings.TrimSpace(distro)
				if distro != "" {
					add("wsl:"+distro, distroLabel(distro))
				}
			}
		}
		if strings.TrimSpace(getenv("COMSPEC")) != "" || FindProgram(lookPath, "cmd.exe", "cmd") != "" {
			add("cmd", "Cmd")
		}
		if FindProgram(lookPath, "sh.exe", "sh") != "" {
			add("sh", "sh")
		}
		return options
	}

	add("sh", "sh")
	if FindProgram(lookPath, "pwsh") != "" {
		add("pwsh", "PS 7")
	}
	return options
}

func distroLabel(distro string) string {
	distro = strings.TrimSpace(distro)
	if distro == "" {
		return "WSL"
	}
	return "WSL " + distro
}

func wslDistros() []string {
	if runtime.GOOS != "windows" || FindProgram(LookPath, "wsl.exe", "wsl") == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wsl.exe", "--list", "--quiet")
	HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseWSLDistros(out)
}

func parseWSLDistros(data []byte) []string {
	text := decodeWSLOutput(data)
	lines := strings.FieldsFunc(text, func(r rune) bool {
		return r == '\r' || r == '\n'
	})
	out := make([]string, 0, len(lines))
	seen := make(map[string]struct{}, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(strings.Trim(line, "\ufeff\x00"))
		line = strings.ReplaceAll(line, "\x00", "")
		if line == "" {
			continue
		}
		key := strings.ToLower(line)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, line)
	}
	return out
}

func decodeWSLOutput(data []byte) string {
	if len(data) < 2 || !looksUTF16(data) {
		return string(data)
	}
	littleEndian := true
	if data[0] == 0xfe && data[1] == 0xff {
		littleEndian = false
		data = data[2:]
	} else if data[0] == 0xff && data[1] == 0xfe {
		data = data[2:]
	}
	if len(data)%2 == 1 {
		data = data[:len(data)-1]
	}
	u16 := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if littleEndian {
			u16 = append(u16, uint16(data[i])|uint16(data[i+1])<<8)
		} else {
			u16 = append(u16, uint16(data[i])<<8|uint16(data[i+1]))
		}
	}
	return string(utf16.Decode(u16))
}

func looksUTF16(data []byte) bool {
	if len(data) >= 2 {
		if (data[0] == 0xff && data[1] == 0xfe) || (data[0] == 0xfe && data[1] == 0xff) {
			return true
		}
	}
	nulCount := 0
	for _, b := range data {
		if b == 0 {
			nulCount++
		}
	}
	return nulCount > 0 && nulCount*3 >= len(data)
}

// Command returns the program and arguments that start the chosen shell in cwd.
func Command(raw, cwd string) (string, []string) {
	return commandOn(runtime.GOOS, raw, cwd)
}

func commandOn(goos, raw, cwd string) (string, []string) {
	shell := fm.NormalizeViewerShell(raw)
	if shell == "auto" {
		return defaultCommand(goos, cwd)
	}
	switch {
	case shell == "pwsh":
		return PowerShell(goos, true, false)
	case shell == "powershell":
		return PowerShell(goos, false, false)
	case shell == "cmd":
		if goos == "windows" {
			return cmdCommand()
		}
		return defaultCommand(goos, cwd)
	case shell == "sh":
		return shCommand(goos)
	case fm.ViewerShellIsWSL(shell):
		if goos == "windows" {
			return wslCommand(shell, cwd)
		}
		return defaultCommand(goos, cwd)
	default:
		return defaultCommand(goos, cwd)
	}
}

func defaultCommand(goos, cwd string) (string, []string) {
	if goos == "windows" {
		if FindProgram(LookPath, "pwsh.exe", "pwsh") != "" {
			return PowerShell(goos, true, false)
		}
		if FindProgram(LookPath, "powershell.exe", "powershell") != "" {
			return PowerShell(goos, false, false)
		}
		if FindProgram(LookPath, "wsl.exe", "wsl") != "" {
			return wslCommand("wsl", cwd)
		}
		return cmdCommand()
	}
	if shell := strings.TrimSpace(getenv("SHELL")); shell != "" {
		return shell, nil
	}
	return "/bin/sh", nil
}

// PowerShell returns the program and arguments that start PowerShell.
func PowerShell(goos string, modern, nonInteractive bool) (string, []string) {
	var program string
	if modern {
		if goos == "windows" {
			program = FindProgram(LookPath, "pwsh.exe", "pwsh")
			if program == "" {
				program = "pwsh.exe"
			}
		} else {
			program = FindProgram(LookPath, "pwsh")
			if program == "" {
				program = "pwsh"
			}
		}
	} else if goos == "windows" {
		program = FindProgram(LookPath, "powershell.exe", "powershell")
		if program == "" {
			program = "powershell.exe"
		}
	} else {
		program = FindProgram(LookPath, "pwsh")
		if program == "" {
			program = "pwsh"
		}
	}
	args := []string{"-NoLogo"}
	if nonInteractive {
		args = append(args, "-NoProfile", "-NonInteractive", "-Command")
	} else {
		args = append(args, "-NoExit", "-Command", powerShellPromptHook)
	}
	return program, args
}

func cmdCommand() (string, []string) {
	if shell := strings.TrimSpace(getenv("COMSPEC")); shell != "" {
		return shell, cmdPromptArgs()
	}
	if program := FindProgram(LookPath, "cmd.exe", "cmd"); program != "" {
		return program, cmdPromptArgs()
	}
	return "cmd.exe", cmdPromptArgs()
}

func cmdPromptArgs() []string {
	return []string{"/K", `prompt $E]7;file://localhost/$P$E\$P$G`}
}

func shCommand(goos string) (string, []string) {
	if goos == "windows" {
		if program := FindProgram(LookPath, "sh.exe", "sh"); program != "" {
			return program, nil
		}
		return "sh.exe", nil
	}
	if program := FindProgram(LookPath, "sh"); program != "" {
		return program, nil
	}
	return "/bin/sh", nil
}

func wslCommand(shell, cwd string) (string, []string) {
	program := FindProgram(LookPath, "wsl.exe", "wsl")
	if program == "" {
		program = "wsl.exe"
	}
	args := []string{}
	if distro := fm.ViewerShellWSLDistro(shell); distro != "" {
		args = append(args, "--distribution", distro)
	}
	if strings.TrimSpace(cwd) != "" {
		args = append(args, "--cd", cwd)
	}
	return program, args
}

// FindProgram returns the first of the names that is installed, or "".
func FindProgram(lookPath func(string) (string, error), names ...string) string {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		if path, err := lookPath(name); err == nil && strings.TrimSpace(path) != "" {
			return path
		}
	}
	return ""
}

// Environ adds the size and the kind of terminal, and UTF-8, to an environment.
func Environ(base []string, rows, cols int) []string {
	env := append([]string(nil), base...)
	env = setEnv(env, "TERM", "xterm-256color")
	env = setEnv(env, "COLORTERM", "truecolor")
	env = setEnv(env, "TERM_PROGRAM", "hexone")
	env = setEnv(env, "LINES", strconv.Itoa(rows))
	env = setEnv(env, "COLUMNS", strconv.Itoa(cols))
	env = ensureUTF8Locale(env)
	return env
}

func ensureUTF8Locale(env []string) []string {
	if value, ok := envValue(env, "LC_ALL"); ok && strings.TrimSpace(value) != "" {
		if localeIsUTF8(value) {
			return env
		}
		env = setEnv(env, "LC_ALL", utf8Locale)
		env = setEnv(env, "LANG", utf8Locale)
		env = setEnv(env, "LC_CTYPE", utf8Locale)
		return env
	}
	if value, ok := envValue(env, "LC_CTYPE"); ok && strings.TrimSpace(value) != "" {
		if localeIsUTF8(value) {
			return env
		}
		env = setEnv(env, "LC_CTYPE", utf8Locale)
		if lang, ok := envValue(env, "LANG"); !ok || strings.TrimSpace(lang) == "" || !localeIsUTF8(lang) {
			env = setEnv(env, "LANG", utf8Locale)
		}
		return env
	}
	if value, ok := envValue(env, "LANG"); ok && localeIsUTF8(value) {
		return env
	}
	env = setEnv(env, "LANG", utf8Locale)
	env = setEnv(env, "LC_CTYPE", utf8Locale)
	return env
}

func envValue(env []string, key string) (string, bool) {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return entry[len(prefix):], true
		}
	}
	return "", false
}

func localeIsUTF8(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return strings.Contains(lower, "utf-8") || strings.Contains(lower, "utf8")
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

// ChangeDir returns what to type into a shell to go to dir.
func ChangeDir(dir, shell, goos string) string {
	if goos == "windows" && fm.ViewerShellIsWSL(shell) {
		return "cd " + quotePosix(WSLPath(dir)) + "\r"
	}
	if goos == "windows" {
		return "cd " + quoteWindows(dir) + "\r"
	}
	return "cd " + quotePosix(dir) + "\r"
}

func quotePosix(dir string) string {
	if dir == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(dir, "'", "'\\''") + "'"
}

func quoteWindows(dir string) string {
	return `"` + strings.ReplaceAll(dir, `"`, `""`) + `"`
}

// WSLPath turns C:\dir into /mnt/c/dir.
func WSLPath(path string) string {
	if len(path) >= 2 && path[1] == ':' && ((path[0] >= 'a' && path[0] <= 'z') || (path[0] >= 'A' && path[0] <= 'Z')) {
		drive := path[0]
		if drive >= 'A' && drive <= 'Z' {
			drive += 'a' - 'A'
		}
		rest := strings.ReplaceAll(path[2:], `\`, "/")
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" {
			return "/mnt/" + string(drive)
		}
		return "/mnt/" + string(drive) + "/" + rest
	}
	return strings.ReplaceAll(path, `\`, "/")
}

const powerShellPromptHook = `$global:__hexoneOriginalPrompt = $function:prompt; function global:prompt { try { $esc = [char]27; $uri = [Uri]::new((Get-Location).ProviderPath).AbsoluteUri; [Console]::Write("$esc]7;$uri$([char]7)") } catch {}; if ($global:__hexoneOriginalPrompt) { & $global:__hexoneOriginalPrompt } else { "PS $PWD> " } }`
