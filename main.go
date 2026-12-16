// Command mysql-chunker modifies a lot of rows of a MySQL table without
// blocking it: it runs a SQL template by chunks of IDs and waits between them.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/debeando/mysql-chunker/internal/chunker"
	"github.com/debeando/mysql-chunker/internal/logger"
	"github.com/debeando/mysql-chunker/internal/mysql"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args, os.Getenv, readPassword, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		stop()
		os.Exit(1)
	}
}

// run is the whole command, with its inputs and output passed in for tests.
func run(ctx context.Context, args []string, getenv func(string) string, prompt func() (string, error), out io.Writer) error {
	c, err := parseFlags(args[1:])
	if errors.Is(err, errHelp) {
		fmt.Fprint(out, usage(args[0]))
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w\n%s", err, usage(args[0]))
	}

	pass, err := password(c, getenv, prompt)
	if err != nil {
		return err
	}

	log := &logger.Logger{Out: out, Verbose: c.Debug}
	fileMode := c.FileIDs != ""

	var count int64
	if fileMode {
		fmt.Fprintln(out, "Waiting...")
		if count, err = countIDs(c.FileIDs); err != nil {
			return err
		}
	}

	tpl, err := chunker.LoadTemplate(c.Template)
	if err != nil {
		return err
	}
	if err := tpl.Validate(fileMode); err != nil {
		return err
	}

	if fileMode && count == 0 {
		log.Summary(fmt.Sprintf("File %s has no IDs, nothing to do.", c.FileIDs))
		return nil
	}

	db, err := mysql.Open(ctx, mysql.Config{
		Host: c.Host, Port: c.Port, User: c.User, Password: pass, Schema: c.Schema,
	})
	if err != nil {
		return fmt.Errorf("Could not connect to MySQL: %w", err)
	}
	defer db.Close()

	countSQL := ""
	if !fileMode {
		countSQL = fmt.Sprintf("SELECT MAX(%s) FROM %s.%s", c.Key, c.Schema, c.Table)
		n, ok, err := db.Int(ctx, countSQL)
		if err != nil {
			return fmt.Errorf("SQL Error: %w", err)
		}
		if !ok {
			log.Summary(fmt.Sprintf("Table %s.%s is empty, nothing to do.", c.Schema, c.Table))
			return nil
		}
		count = n
	}

	plan := chunker.NewPlan(count, c.Chunk)
	log.Info(fmt.Sprintf("Max rows in table/file: %d, Delta: %d, Total: %d, Chunk size: %d, Number of chunks: %d",
		plan.Count, plan.Delta, plan.Total, plan.Size, plan.Chunks))
	if countSQL != "" {
		log.Debug(countSQL)
	}

	chunks := plan.Ranges(c.Start, c.End)
	if fileMode {
		f, err := os.Open(c.FileIDs)
		if err != nil {
			return fmt.Errorf("Could not open file with in ID's: %s", c.FileIDs)
		}
		defer f.Close()
		chunks = chunker.Batches(f, c.Chunk, c.Start, c.End)
	}

	r := chunker.Runner{
		Executor: db,
		Log:      log,
		Plan:     plan,
		Template: tpl,
		Table:    c.Table,
		Sleep:    time.Duration(c.Sleep * float64(time.Second)),
		DryRun:   c.DryRun,
	}
	rows, err := r.Run(ctx, chunks)
	if ctx.Err() != nil {
		log.Summary(fmt.Sprintf("Interrupted. Total rows affected: %d", rows))
		return errors.New("Interrupted")
	}
	if err != nil {
		return err
	}

	log.Summary(fmt.Sprintf("Total rows affected: %d", rows))

	return nil
}

func countIDs(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("Could not open file with in ID's: %s", path)
	}
	defer f.Close()

	return chunker.CountIDs(f)
}

// readPassword prompts on stderr and reads the password without echo.
func readPassword() (string, error) {
	fmt.Fprint(os.Stderr, "Enter password: ")
	defer fmt.Fprintln(os.Stderr)

	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		return string(b), err
	}

	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}

	return strings.TrimSuffix(line, "\n"), nil
}
