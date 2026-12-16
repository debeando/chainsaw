# mysql-chunker

MySQL Tool to modify big lot of data on table without blocking. The secret is modify by chunks and wait between chunks.

## Install

Requires Perl with the DBI and DBD::mysql modules:

```
# Debian/Ubuntu
apt-get install libdbi-perl libdbd-mysql-perl
# RHEL/CentOS/Amazon Linux
yum install perl-DBI perl-DBD-MySQL
```

### macOS

Install the modules in `~/perl5` with the system Perl, without sudo. DBD::mysql
is compiled against the MySQL 8.4 client from Homebrew. DBI is installed too
because the one in macOS has no headers (`DBIXS.h`) to compile DBD::mysql.

```
brew install cpanminus mysql-client@8.4
export PATH="$(brew --prefix mysql-client@8.4)/bin:$PATH"
# Libraries that libmysqlclient links to (check with: otool -L $(brew --prefix mysql-client@8.4)/lib/libmysqlclient.dylib)
export LIBRARY_PATH="$(brew --prefix openssl@4)/lib:$(brew --prefix zstd)/lib"
cpanm --local-lib=~/perl5 local::lib
eval "$(perl -I ~/perl5/lib/perl5 -Mlocal::lib)"
cpanm --local-lib=~/perl5 --notest DBI DBD::mysql
perl -MDBI -MDBD::mysql -e 'print "DBI $DBI::VERSION, DBD::mysql $DBD::mysql::VERSION\n"'
```

Load `~/perl5` in every new shell (or add the line to `~/.zshrc` / `~/.bash_profile`):

```
eval "$(perl -I ~/perl5/lib/perl5 -Mlocal::lib)"
```

Common errors:

- `Can't link/include C library 'zstd', 'ssl', 'crypto'`: `LIBRARY_PATH` is
  missing or points to another OpenSSL version than the one `libmysqlclient` uses.
- `fatal error: 'DBIXS.h' file not found`: DBI is not installed in `~/perl5`.
- `Can't locate DBD/mysql.pm`: the `eval "$(perl ... -Mlocal::lib)"` line was
  not run in this shell.
- macOS may print `loading libssl in an unsafe way`. It is a warning only.

Alternative without installing modules, with Docker:

```
docker build -t mysql-chunker-perl - <<'EOF'
FROM debian:bookworm-slim
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends libdbd-mysql-perl && rm -rf /var/lib/apt/lists/*
EOF
docker run --rm -it -v "$PWD":/c mysql-chunker-perl perl /c/mysql-chunker --host=host.docker.internal ...
```

Tested on macOS with Perl 5.34.1, mysql-client@8.4 8.4.13, DBI 1.656 and DBD::mysql 5.014.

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

## Notes

- Each chunk is one statement with autocommit.
- A chunk interrupted with Ctrl+C can still finish and commit on the server.
  Write templates that are safe to run twice, for example by repeating the
  condition that selects the rows to change.
