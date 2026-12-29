// Copyright 2026 Ramunas Cvirka
// SPDX-License-Identifier: Apache-2.0

package shells

import (
	"hexone/fm"
	"runtime"
	"strings"
	"testing"
)

func TestTerminalOSC7LocationParsesFileURI(t *testing.T) {
	loc, ok := ParseLocation("file://alice@srv.test:2200/var/log/app%20one")
	if !ok {
		t.Fatal("expected OSC 7 file URI to parse")
	}
	if loc.User != "alice" || loc.Host != "srv.test" || loc.Port != 2200 || !loc.HasPort || loc.Dir != "/var/log/app one" {
		t.Fatalf("loc=%+v", loc)
	}
}

func TestTerminalOSC7LocationParsesProbePathLiterally(t *testing.T) {
	loc, ok := ParseLocation("file://hexone-probe-123.invalid/var/log/app#one?raw%dir")
	if !ok {
		t.Fatal("expected terminal dir probe URI to parse")
	}
	if loc.Host != "hexone-probe-123.invalid" || loc.Dir != "/var/log/app#one?raw%dir" {
		t.Fatalf("loc=%+v", loc)
	}
}

func TestFindSSHSetupForTerminalOSC7RequiresUniqueMatch(t *testing.T) {
	cfg := fm.DefaultConfig()
	cfg.SSH.Setups = []fm.SSHSetup{
		{Host: "srv.test", Port: 22, User: "alice", Password: "a"},
		{Host: "srv.test", Port: 2222, User: "bob", Password: "b"},
	}

	if _, found, ambiguous := SetupForLocation(cfg, Location{Host: "srv.test", Dir: "/tmp"}); found || !ambiguous {
		t.Fatalf("host-only lookup should be ambiguous, found=%v ambiguous=%v", found, ambiguous)
	}
	setup, found, ambiguous := SetupForLocation(cfg, Location{User: "bob", Host: "srv.test", Port: 2222, HasPort: true, Dir: "/tmp"})
	if !found || ambiguous {
		t.Fatalf("specific lookup found=%v ambiguous=%v", found, ambiguous)
	}
	if setup.User != "bob" || setup.Port != 2222 {
		t.Fatalf("setup=%+v", setup)
	}
}

func TestParseTerminalSSHCommand(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		want SSHTarget
	}{
		{
			name: "user host",
			cmd:  "/usr/bin/ssh root@157.180.68.247",
			want: SSHTarget{User: "root", Host: "157.180.68.247", Port: 22},
		},
		{
			name: "port and login",
			cmd:  "ssh -p 2200 -l deploy srv.test",
			want: SSHTarget{User: "deploy", Host: "srv.test", Port: 2200, HasPort: true},
		},
		{
			name: "uri",
			cmd:  "ssh ssh://alice@example.test:2022",
			want: SSHTarget{User: "alice", Host: "example.test", Port: 2022, HasPort: true},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseSSHCommand(tc.cmd)
			if !ok {
				t.Fatalf("parseTerminalSSHCommand(%q) failed", tc.cmd)
			}
			if got != tc.want {
				t.Fatalf("target=%+v want %+v", got, tc.want)
			}
		})
	}
}

func TestParseTerminalSSHCommandPreservesConnectionOptions(t *testing.T) {
	target, ok := ParseSSHCommand("ssh -F \"C:/ssh configs/custom.conf\" -i C:/keys/prod -J bastion -o StrictHostKeyChecking=yes deploy@production")
	if !ok {
		t.Fatal("parseTerminalSSHCommand failed")
	}
	wantOptions := []string{"-F", "C:/ssh configs/custom.conf", "-i", "C:/keys/prod", "-J", "bastion", "-o", "StrictHostKeyChecking=yes"}
	if got, want := strings.Join(DecodeSSHArgs(target.OpenSSHArgs), "\n"), strings.Join(wantOptions, "\n"); got != want {
		t.Fatalf("OpenSSH options=%q want %q", got, want)
	}
}

func TestTerminalSSHTargetFromPSFindsDescendantSSH(t *testing.T) {
	ps := `
100 1 /bin/zsh -l
101 100 fish
202 101 ssh root@157.180.68.247
`
	got, ok := sshTargetFromPS(100, ps)
	if !ok {
		t.Fatal("expected ssh target from process tree")
	}
	want := SSHTarget{User: "root", Host: "157.180.68.247", Port: 22}
	if got != want {
		t.Fatalf("target=%+v want %+v", got, want)
	}
}

func TestParseTerminalOSC7LocationAcceptsWindowsPromptPath(t *testing.T) {
	loc, ok := ParseLocation(`file://localhost/C:\Users\me\Downloads`)
	if !ok {
		t.Fatal("Windows OSC 7 path should parse")
	}
	want := `C:/Users/me/Downloads`
	if runtime.GOOS != "windows" {
		want = `/C:/Users/me/Downloads`
	}
	if loc.Dir != want {
		t.Fatalf("OSC 7 dir=%q want %q", loc.Dir, want)
	}
}

func TestSplitOpenSSHConfigWordsPreservesWindowsPaths(t *testing.T) {
	line := `C:\ProgramData\ssh\ssh_known_hosts "C:\Users\Test User\.ssh\known_hosts"`
	got := SplitWords(line)
	want := []string{`C:\ProgramData\ssh\ssh_known_hosts`, `C:\Users\Test User\.ssh\known_hosts`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("words=%q want %q", got, want)
	}
}
