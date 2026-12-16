package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime/debug"
)

// version is set by the release build with -ldflags "-X main.version=v1.2.3".
var version = ""

// getVersion returns the release version, the module version with go install,
// or "dev".
func getVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

const usageText = `
MySQL Chunker

%[1]s Ver %[2]s

Usage: %[1]s --schema=sakila --table=film --key=film_id --template=template.txt

  -?, --help           Display this help-screen and exit
  -u, --user=#         User name for database login
  -p, --password=#     Password for database login (visible in the process
                       list; prefer --ask-pass or the MYSQL_PWD variable)
      --ask-pass       Prompt for the password
  -h, --host=#         Hostname to connecting to the server
  -P, --port=#         Port nomber to connecting to the server
  -d, --schema=#       Schema name
  -T, --table=#        Table name to chunk
  -t, --template=#     SQL template file
  -k, --key=#          Primary Key name
  -f  --fileids=#      File with Primary/Foreign Key list
  -S, --sleep=#        Time sleep between chunk
  -c, --chunk=#        Define chunk size
  -s, --start=#        Start chunk from ID (inclusive)
  -e, --end=#          End chunk to ID (inclusive)
      --dry-run        Print the SQL of each chunk without executing it
      --debug          Debug mode.

Password: --password, then --ask-pass, then the MYSQL_PWD environment variable.

SQL Template example:

  UPDATE [TABLE] SET last_update = NOW() WHERE film_id BETWEEN [START] AND [END];

  UPDATE [TABLE] SET last_update = NOW() WHERE film_id IN ([FILE_IDS]);

SQL Template Variables:

  - [TABLE]    Table name when apply UPDATE or DELETE or INSERT
  - [START]    Primary Key (ID) to start on table.
  - [END]      Primary Key (ID) to end on table.
  - [FILE_IDS] Chunk list of Primary/Foreign KEY from file. (--file-ids)

`

func usage(program string) string {
	return fmt.Sprintf(usageText, program, getVersion())
}

// errHelp is returned by parseFlags for -? and --help.
var errHelp = errors.New("help requested")

type config struct {
	Host     string
	Port     int
	User     string
	Password string
	AskPass  bool
	Schema   string
	Table    string
	Template string
	Key      string
	FileIDs  string
	Sleep    float64 // Seconds.
	Chunk    int64
	Start    int64
	End      int64
	DryRun   bool
	Debug    bool

	PasswordSet bool // --password was given, even empty.
}

// parseFlags parses the command line arguments, without the program name.
func parseFlags(args []string) (config, error) {
	c := config{Host: "127.0.0.1", Port: 3306, User: "root", Key: "id", Sleep: 1, Chunk: 1000}
	help := false

	fs := flag.NewFlagSet("mysql-chunker", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	alias(fs.BoolVar, &help, "help", "?")
	alias(fs.StringVar, &c.User, "user", "u")
	alias(fs.StringVar, &c.Password, "password", "p")
	alias(fs.BoolVar, &c.AskPass, "ask-pass")
	alias(fs.StringVar, &c.Host, "host", "h")
	alias(fs.IntVar, &c.Port, "port", "P")
	alias(fs.StringVar, &c.Schema, "schema", "d")
	alias(fs.StringVar, &c.Table, "table", "T")
	alias(fs.StringVar, &c.Template, "template", "t")
	alias(fs.StringVar, &c.Key, "key", "k")
	alias(fs.StringVar, &c.FileIDs, "fileids", "f")
	alias(fs.Float64Var, &c.Sleep, "sleep", "S")
	alias(fs.Int64Var, &c.Chunk, "chunk", "c")
	alias(fs.Int64Var, &c.Start, "start", "s")
	alias(fs.Int64Var, &c.End, "end", "e")
	alias(fs.BoolVar, &c.DryRun, "dry-run")
	alias(fs.BoolVar, &c.Debug, "debug")

	if err := fs.Parse(args); err != nil {
		return c, fmt.Errorf("%w\nInvalid option", err)
	}
	if help {
		return c, errHelp
	}

	fs.Visit(func(f *flag.Flag) {
		if f.Name == "password" || f.Name == "p" {
			c.PasswordSet = true
		}
	})

	if c.Schema == "" || c.Table == "" || c.Template == "" {
		return c, errors.New("Missing --schema, --table or --template")
	}
	if c.Chunk <= 0 {
		return c, errors.New("--chunk must be greater than 0")
	}

	return c, nil
}

// alias defines one flag under several names, all writing to p.
func alias[T any](define func(p *T, name string, value T, usage string), p *T, names ...string) {
	for _, name := range names {
		define(p, name, *p, "")
	}
}

// password returns the password by priority: --password, --ask-pass (prompt)
// and the MYSQL_PWD environment variable.
func password(c config, getenv func(string) string, prompt func() (string, error)) (string, error) {
	switch {
	case c.PasswordSet:
		return c.Password, nil
	case c.AskPass:
		return prompt()
	default:
		return getenv("MYSQL_PWD"), nil
	}
}
