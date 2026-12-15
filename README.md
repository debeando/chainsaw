# Chainsaw

MySQL Tool to modify big lot of data on table without blocking. The secret is modify by chunks and wait between chunks.

## Install

Requires Perl with the DBI and DBD::mysql modules:

```
# Debian/Ubuntu
apt-get install libdbi-perl libdbd-mysql-perl
# RHEL/CentOS/Amazon Linux
yum install perl-DBI perl-DBD-MySQL
```

## Usage

We have two cases to modify data:

### Case 1: chunks by primary key range

```
export MYSQL_PWD=admin
./mysql_data_chunk --host=127.0.0.1 \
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
./mysql_data_chunk --host=127.0.0.1 \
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
