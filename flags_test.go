package main

import (
	"errors"
	"strings"
	"testing"
)

var required = []string{"--schema=demo", "--table=foo", "--template=t.tsql"}

func TestParseFlagsDefaults(t *testing.T) {
	c, err := parseFlags(required)
	if err != nil {
		t.Fatal(err)
	}

	want := config{
		Host: "127.0.0.1", Port: 3306, User: "root", Key: "id", Sleep: 1, Chunk: 1000,
		Schema: "demo", Table: "foo", Template: "t.tsql",
	}
	if c != want {
		t.Errorf("got %+v\nwant %+v", c, want)
	}
}

func TestParseFlagsShortAndLong(t *testing.T) {
	short := []string{
		"-u", "admin", "-p", "secret", "-h", "db", "-P", "3307", "-d", "demo", "-T", "foo",
		"-t", "t.tsql", "-k", "uid", "-f", "ids.txt", "-S", "0.2", "-c", "100", "-s", "5", "-e", "50",
	}
	long := []string{
		"--user=admin", "--password=secret", "--host=db", "--port=3307", "--schema=demo", "--table=foo",
		"--template=t.tsql", "--key=uid", "--fileids=ids.txt", "--sleep=0.2", "--chunk=100", "--start=5", "--end=50",
		"--ask-pass", "--dry-run", "--debug",
	}
	want := config{
		Host: "db", Port: 3307, User: "admin", Password: "secret", PasswordSet: true,
		Schema: "demo", Table: "foo", Template: "t.tsql", Key: "uid", FileIDs: "ids.txt",
		Sleep: 0.2, Chunk: 100, Start: 5, End: 50,
	}

	c, err := parseFlags(short)
	if err != nil {
		t.Fatal(err)
	}
	if c != want {
		t.Errorf("short flags: got %+v\nwant %+v", c, want)
	}

	c, err = parseFlags(long)
	if err != nil {
		t.Fatal(err)
	}
	want.AskPass, want.DryRun, want.Debug = true, true, true
	if c != want {
		t.Errorf("long flags: got %+v\nwant %+v", c, want)
	}
}

func TestParseFlagsErrors(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "help requested"},
		{[]string{"-?"}, "help requested"},
		{[]string{"--schema=demo", "--table=foo"}, "Missing --schema, --table or --template"},
		{append([]string{"--chunk=0"}, required...), "--chunk must be greater than 0"},
		{[]string{"--nope"}, "flag provided but not defined: -nope\nInvalid option"},
		{[]string{"--port=abc"}, "Invalid option"},
	}
	for _, tt := range tests {
		_, err := parseFlags(tt.args)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("parseFlags(%q) = %v, want %q", tt.args, err, tt.want)
		}
	}
}

func TestPassword(t *testing.T) {
	env := func(string) string { return "from-env" }
	prompt := func() (string, error) { return "from-prompt", nil }

	tests := []struct {
		name string
		c    config
		want string
	}{
		{"--password wins", config{Password: "flag", PasswordSet: true, AskPass: true}, "flag"},
		{"empty --password still wins", config{PasswordSet: true, AskPass: true}, ""},
		{"--ask-pass before env", config{AskPass: true}, "from-prompt"},
		{"env last", config{}, "from-env"},
	}
	for _, tt := range tests {
		got, err := password(tt.c, env, prompt)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}

	boom := errors.New("boom")
	if _, err := password(config{AskPass: true}, env, func() (string, error) { return "", boom }); !errors.Is(err, boom) {
		t.Errorf("prompt error: got %v", err)
	}
}

func TestGetVersion(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })

	version = "v1.2.3"
	if got := getVersion(); got != "v1.2.3" {
		t.Errorf("getVersion() = %q, want v1.2.3", got)
	}

	version = ""
	if got := getVersion(); got == "" {
		t.Error("getVersion() is empty without ldflags")
	}
}

func TestUsage(t *testing.T) {
	got := usage("mysql-chunker")
	for _, s := range []string{"mysql-chunker Ver " + getVersion(), "Usage: mysql-chunker --schema=", "--fileids=#"} {
		if !strings.Contains(got, s) {
			t.Errorf("usage does not contain %q", s)
		}
	}
}
