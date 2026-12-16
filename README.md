# mysql-chunker

MySQL Tool to modify big lot of data on table without blocking. The secret is modify by chunks and wait between chunks.

## Install

Requires Go 1.26 or later:

```
go install github.com/debeando/mysql-chunker@latest
```

Or download a binary from the [releases](https://github.com/debeando/mysql-chunker/releases).

Or build it from a clone:

```
go build -o mysql-chunker .
```

## Usage

We have two cases to modify data:

### Case 1: chunks by primary key range

```
export MYSQL_PWD=admin
./mysql-chunker --host=127.0.0.1 \
                --user=root \
                --schema=demo \
                --table=foo \
                --key=id \
                --template=examples/template_1.tsql \
                --chunk=100 \
                --sleep=0.2
```

`--start` and `--end` limit the range of IDs, both inclusive. They are applied
inside the first and last chunk too, so no row outside the range is touched.
Use `--start` to resume an interrupted run.

### Case 2: chunks from a file of IDs

```
./mysql-chunker --host=127.0.0.1 \
                --user=root \
                --ask-pass \
                --schema=demo \
                --table=foo \
                --fileids=examples/ids.txt \
                --template=examples/template_2.tsql \
                --chunk=100 \
                --sleep=0.2
```

Non-numeric lines are ignored. The last batch can be smaller than `--chunk`.
In this mode `--start` and `--end` are positions in the file and skip whole batches.

## Password

In order of priority: `--password`, `--ask-pass` (prompt) and the `MYSQL_PWD`
environment variable. `--password` is visible in the process list and in the
shell history; prefer the other two.

## Dry run

`--dry-run` prints the SQL of each chunk without executing it. Nothing is
locked or changed.

## Output

Each chunk prints one line after it runs, ending with the rows it affected
(`-` with `--dry-run`), and the run ends with the total:

```
2026/12/16 19:09:49 -- Chunk: 1/5,  20%, ETA: 00:00:00 (  1, 100), Rows affected: 67
2026/12/16 19:09:49 -- Chunk: 2/5,  40%, ETA: 00:00:00 (101, 200), Rows affected: 67
2026/12/16 19:09:49 -- Chunk Summary: Total rows affected: 134
```

## Count rows before changing them

The summary line `Total rows affected` counts the rows returned by a `SELECT`,
so a `SELECT` template with the same `WHERE` as the `UPDATE`/`DELETE` gives the
number of rows that will be changed:

```
SELECT id FROM [TABLE] WHERE id BETWEEN [START] AND [END] AND status <> 1
```

## Interrupt

Ctrl+C stops the run between chunks and prints the rows affected so far. Use
`--start` to resume.

## Notes

- Each chunk is one statement with autocommit.
- A chunk interrupted with Ctrl+C can still finish and commit on the server.
  Write templates that are safe to run twice, for example by repeating the
  condition that selects the rows to change.
- `--host` always connects over TCP, also with `localhost`.

## Development

```
go test ./...
```

The tests in `main_test.go` and `internal/mysql` need a MySQL server and are
skipped without one. Each test creates its own schema and drops it at the end:

```
MYSQL_TEST_DSN='root:admin@tcp(127.0.0.1:3306)/' go test -race ./...
```

## Release

Pushing a tag `v*` runs [GoReleaser](https://goreleaser.com) in GitHub Actions,
which publishes a GitHub release with binaries for macOS and Linux (amd64 and
arm64) and their checksums:

```
git tag v0.5.0
git push origin v0.5.0
```

Code layout:

- `main.go`, `flags.go`: command line and wiring.
- `internal/chunker`: chunk plan, IDs file, SQL template and the loop. No MySQL.
- `internal/logger`: log lines.
- `internal/mysql`: MySQL executor.
