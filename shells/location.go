// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package shells

import (
	"context"
	"hexone/fm"
	"net/url"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	probeTimeout = 150 * time.Millisecond

	// ProbeHostPrefix starts the made-up host names that mark a probe.
	ProbeHostPrefix = "hexone-probe-"
)

// ProbeCommand returns what to type to make a remote shell report its folder.
func ProbeCommand(host string) string {
	return "printf '\\033]7;file://" + host + "%s\\007' \"$PWD\"\r"
}

// IsProbeHost tells the host names made for ProbeCommand from real ones.
func IsProbeHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return strings.HasPrefix(host, ProbeHostPrefix) && strings.HasSuffix(host, ".invalid")
}

// Location is where a shell says it is.
type Location struct {
	User    string
	Host    string
	Port    int
	HasPort bool
	Dir     string
}

// SSHTarget is what an ssh command connects to.
type SSHTarget struct {
	User        string
	Host        string
	Port        int
	HasPort     bool
	OpenSSHArgs string
}

// ParseLocation reads the address that a shell reports with OSC 7.
func ParseLocation(raw string) (Location, bool) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(raw), "file://") {
		raw = strings.ReplaceAll(raw, `\`, "/")
	}
	if loc, ok := ParseProbe(raw); ok {
		return loc, true
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil || !strings.EqualFold(u.Scheme, "file") {
		return Location{}, false
	}
	dir := strings.TrimSpace(u.Path)
	if dir == "" {
		return Location{}, false
	}
	host := strings.TrimSpace(u.Hostname())
	port := 0
	hasPort := false
	if rawPort := strings.TrimSpace(u.Port()); rawPort != "" {
		parsed, ok := parsePort(rawPort)
		if !ok {
			return Location{}, false
		}
		port = parsed
		hasPort = true
	}
	user := ""
	if u.User != nil {
		user = strings.TrimSpace(u.User.Username())
	}
	if IsLocalHost(host) {
		dir = LocalDir(dir)
	} else {
		dir = path.Clean("/" + strings.TrimSpace(dir))
	}
	return Location{
		User:    user,
		Host:    host,
		Port:    port,
		HasPort: hasPort,
		Dir:     dir,
	}, true
}

// ParseProbe reads the answer to ProbeCommand.
func ParseProbe(raw string) (Location, bool) {
	const scheme = "file://"
	if !strings.HasPrefix(strings.ToLower(raw), scheme+ProbeHostPrefix) {
		return Location{}, false
	}
	rest := raw[len(scheme):]
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return Location{}, false
	}
	host := rest[:slash]
	if !IsProbeHost(host) {
		return Location{}, false
	}
	dir := path.Clean(strings.TrimSpace(rest[slash:]))
	if dir == "" {
		return Location{}, false
	}
	return Location{Host: host, Dir: dir}, true
}

func parsePort(raw string) (int, bool) {
	return parsePositiveInt(raw, 65535)
}

func parsePositiveInt(raw string, max int) (int, bool) {
	if raw == "" {
		return 0, false
	}
	n := 0
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
		if max > 0 && n > max {
			return 0, false
		}
	}
	return n, n > 0
}

// LocalDir turns the folder of a local address into a path of this system.
func LocalDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if runtime.GOOS == "windows" && len(dir) >= 3 && dir[0] == '/' && dir[2] == ':' {
		dir = dir[1:]
	}
	return dir
}

// IsLocalHost tells whether a host name means this computer.
func IsLocalHost(host string) bool {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "" || host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	local, err := os.Hostname()
	if err != nil {
		return false
	}
	local = strings.ToLower(strings.TrimSpace(local))
	if local == "" {
		return false
	}
	if host == local {
		return true
	}
	hostShort := strings.SplitN(host, ".", 2)[0]
	localShort := strings.SplitN(local, ".", 2)[0]
	return hostShort != "" && localShort != "" && hostShort == localShort
}

// SetupForLocation finds the saved connection for a place. The last result
// tells that more than one would fit.
func SetupForLocation(cfg *fm.Config, loc Location) (fm.SSHSetup, bool, bool) {
	if cfg == nil || strings.TrimSpace(loc.Host) == "" {
		return fm.SSHSetup{}, false, false
	}
	matches := make([]fm.SSHSetup, 0, 1)
	for _, raw := range cfg.SSH.Setups {
		host := strings.TrimSpace(raw.Host)
		if !strings.EqualFold(host, loc.Host) {
			continue
		}
		user := strings.TrimSpace(raw.User)
		if loc.User != "" && user != loc.User {
			continue
		}
		port := raw.Port
		if port <= 0 {
			port = 22
		}
		if loc.HasPort && port != loc.Port {
			continue
		}
		setup := raw
		setup.Host = host
		setup.User = user
		setup.Port = port
		matches = append(matches, setup)
	}
	if len(matches) == 1 {
		return matches[0], true, false
	}
	return fm.SSHSetup{}, false, len(matches) > 1
}

// SetupForTarget finds the saved connection for an ssh command. The last
// result tells that more than one would fit.
func SetupForTarget(cfg *fm.Config, target SSHTarget) (fm.SSHSetup, bool, bool) {
	if cfg == nil || strings.TrimSpace(target.Host) == "" {
		return fm.SSHSetup{}, false, false
	}
	targetPort := target.Port
	if targetPort <= 0 {
		targetPort = 22
	}
	matches := make([]fm.SSHSetup, 0, 1)
	for _, raw := range cfg.SSH.Setups {
		host := strings.TrimSpace(raw.Host)
		if !strings.EqualFold(host, target.Host) {
			continue
		}
		user := strings.TrimSpace(raw.User)
		if target.User != "" && user != target.User {
			continue
		}
		port := raw.Port
		if port <= 0 {
			port = 22
		}
		if port != targetPort {
			continue
		}
		setup := raw
		setup.Host = host
		setup.User = user
		setup.Port = port
		matches = append(matches, setup)
	}
	if len(matches) == 1 {
		return matches[0], true, false
	}
	return fm.SSHSetup{}, false, len(matches) > 1
}

// DisplayHost returns user@host:port with the parts that are known.
func DisplayHost(loc Location) string {
	host := strings.TrimSpace(loc.Host)
	if loc.User != "" {
		host = loc.User + "@" + host
	}
	if loc.HasPort {
		host += ":" + strconv.Itoa(loc.Port)
	}
	if host == "" {
		return "?"
	}
	return host
}

// DetectSSHTarget looks for an ssh command among the children of a process.
func DetectSSHTarget(pid int) (SSHTarget, bool) {
	if pid <= 0 || runtime.GOOS == "windows" {
		return SSHTarget{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "axww", "-o", "pid=", "-o", "ppid=", "-o", "command=").Output()
	if err != nil {
		return SSHTarget{}, false
	}
	return sshTargetFromPS(pid, string(out))
}

type processInfo struct {
	pid     int
	ppid    int
	command string
}

func sshTargetFromPS(rootPID int, psOutput string) (SSHTarget, bool) {
	if rootPID <= 0 {
		return SSHTarget{}, false
	}
	children := make(map[int][]processInfo)
	for _, line := range strings.Split(psOutput, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 {
			continue
		}
		pid, ok := parsePositiveInt(fields[0], 0)
		if !ok {
			continue
		}
		ppid, ok := parsePositiveInt(fields[1], 0)
		if !ok {
			continue
		}
		children[ppid] = append(children[ppid], processInfo{
			pid:     pid,
			ppid:    ppid,
			command: strings.Join(fields[2:], " "),
		})
	}
	stack := append([]processInfo(nil), children[rootPID]...)
	var found SSHTarget
	ok := false
	for len(stack) > 0 {
		proc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if target, targetOK := ParseSSHCommand(proc.command); targetOK {
			found = target
			ok = true
		}
		stack = append(stack, children[proc.pid]...)
	}
	return found, ok
}

// ParseSSHCommand reads an ssh command line.
func ParseSSHCommand(command string) (SSHTarget, bool) {
	fields := SplitWords(strings.TrimSpace(command))
	if len(fields) < 2 || commandBase(fields[0]) != "ssh" {
		return SSHTarget{}, false
	}
	target := SSHTarget{Port: 22}
	targetText := ""
	var openSSHArgs []string
	for i := 1; i < len(fields); i++ {
		arg := fields[i]
		if arg == "" {
			continue
		}
		if arg == "--" {
			if i+1 < len(fields) {
				targetText = fields[i+1]
			}
			break
		}
		if arg == "-p" {
			if i+1 >= len(fields) {
				return SSHTarget{}, false
			}
			port, ok := parsePort(fields[i+1])
			if !ok {
				return SSHTarget{}, false
			}
			target.Port = port
			target.HasPort = true
			i++
			continue
		}
		if strings.HasPrefix(arg, "-p") && len(arg) > 2 {
			port, ok := parsePort(arg[2:])
			if !ok {
				return SSHTarget{}, false
			}
			target.Port = port
			target.HasPort = true
			continue
		}
		if arg == "-l" {
			if i+1 >= len(fields) {
				return SSHTarget{}, false
			}
			target.User = strings.TrimSpace(fields[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "-l") && len(arg) > 2 {
			target.User = strings.TrimSpace(arg[2:])
			continue
		}
		if sshOptionTakesValue(arg) {
			if i+1 >= len(fields) {
				return SSHTarget{}, false
			}
			openSSHArgs = append(openSSHArgs, arg, fields[i+1])
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			openSSHArgs = append(openSSHArgs, arg)
			continue
		}
		targetText = arg
		break
	}
	if targetText == "" {
		return SSHTarget{}, false
	}
	target.OpenSSHArgs = EncodeSSHArgs(openSSHArgs)
	if strings.HasPrefix(targetText, "ssh://") {
		if u, err := url.Parse(targetText); err == nil && u != nil {
			if u.User != nil && target.User == "" {
				target.User = strings.TrimSpace(u.User.Username())
			}
			target.Host = strings.TrimSpace(u.Hostname())
			if rawPort := strings.TrimSpace(u.Port()); rawPort != "" {
				port, ok := parsePort(rawPort)
				if !ok {
					return SSHTarget{}, false
				}
				target.Port = port
				target.HasPort = true
			}
			return target, target.Host != ""
		}
	}
	if at := strings.LastIndex(targetText, "@"); at >= 0 {
		if target.User == "" {
			target.User = strings.TrimSpace(targetText[:at])
		}
		targetText = targetText[at+1:]
	}
	target.Host = strings.Trim(strings.TrimSpace(targetText), "[]")
	return target, target.Host != ""
}

// EncodeSSHArgs packs options into the one string that SSHTarget keeps.
func EncodeSSHArgs(args []string) string {
	return strings.Join(args, "\x00")
}

// DecodeSSHArgs unpacks what EncodeSSHArgs packed.
func DecodeSSHArgs(encoded string) []string {
	if encoded == "" {
		return nil
	}
	return strings.Split(encoded, "\x00")
}

func commandBase(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if idx := strings.LastIndexAny(command, `/\`); idx >= 0 {
		command = command[idx+1:]
	}
	return command
}

func sshOptionTakesValue(arg string) bool {
	switch arg {
	case "-B", "-b", "-c", "-D", "-E", "-e", "-F", "-I", "-i", "-J", "-L", "-l", "-m", "-O", "-o", "-P", "-Q", "-R", "-S", "-W", "-w":
		return true
	default:
		return false
	}
}

// WorkingDir returns the folder that a process is in, quickly enough to ask on
// every frame.
func WorkingDir(pid int) (string, bool) {
	if pid <= 0 {
		return "", false
	}
	if dir, ok := processWorkingDir(pid); ok && DirExists(dir) {
		return dir, true
	}
	return "", false
}

// DirExists tells whether dir is a folder that can be read.
func DirExists(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// SplitWords splits a line of ssh settings at spaces outside quotes.
func SplitWords(line string) []string {
	var words []string
	var word strings.Builder
	quote := rune(0)
	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	for _, r := range line {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == ' ' || r == '\t' {
			flush()
			continue
		}
		word.WriteRune(r)
	}
	flush()
	return words
}
