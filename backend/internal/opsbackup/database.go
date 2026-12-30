package opsbackup

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	dialect              = "postgres"
	connectTimeout       = 10 * time.Second
	migrationsTable      = "goose_db_version"
	maxToolErrorText     = 4 << 10
	pgTransactionTimeout = 170000
)

// snapshot is a view of the database that does not change while it is read, so
// that the row counts and the dump describe the same moment.
//
// Its queries are not in sql/queries: they read the catalog and count the rows
// of whatever tables exist, which sqlc cannot describe.
type snapshot struct {
	conn *pgx.Conn
	tx   pgx.Tx
	id   string
}

func connect(ctx context.Context, databaseURL string) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		// The error may quote the address with its password.
		return nil, errors.New("the database URL is malformed")
	}
	if cfg.ConnectTimeout == 0 {
		cfg.ConnectTimeout = connectTimeout
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	return conn, nil
}

func openSnapshot(ctx context.Context, databaseURL string) (s *snapshot, err error) {
	conn, err := connect(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, conn.Close(context.WithoutCancel(ctx)))
		}
	}()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("read the database: %w", err)
	}
	s = &snapshot{conn: conn, tx: tx}
	if err = tx.QueryRow(ctx, "SELECT pg_export_snapshot()").Scan(&s.id); err != nil {
		return nil, fmt.Errorf("read the database: %w", err)
	}
	return s, nil
}

// Close ends the read-only transaction together with its connection.
func (s *snapshot) Close(ctx context.Context) error {
	if err := s.conn.Close(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("close the database connection: %w", err)
	}
	return nil
}

func (s *snapshot) metadata(ctx context.Context) (databaseMetadata, error) {
	found := databaseMetadata{Dialect: dialect, Tables: []tableCount{}}
	fail := func(err error) (databaseMetadata, error) {
		return databaseMetadata{}, fmt.Errorf("read the database: %w", err)
	}
	if err := s.tx.QueryRow(ctx, "SELECT current_setting('server_version')").Scan(&found.ServerVersion); err != nil {
		return fail(err)
	}
	rows, err := s.tx.Query(ctx, `SELECT tablename FROM pg_catalog.pg_tables
		WHERE schemaname = current_schema() ORDER BY tablename`)
	if err != nil {
		return fail(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fail(err)
	}
	for _, name := range names {
		table := tableCount{Name: name}
		if err = s.tx.QueryRow(ctx, "SELECT COUNT(*) FROM "+pgx.Identifier{name}.Sanitize()).Scan(&table.Rows); err != nil {
			return fail(err)
		}
		found.Tables = append(found.Tables, table)
		if name != migrationsTable {
			continue
		}
		// The newest row of a version says whether it is applied: goose adds one
		// for every step up, and older releases of it one for every step down.
		if err = s.tx.QueryRow(ctx, `SELECT COALESCE(MAX(version_id), 0) FROM (
				SELECT DISTINCT ON (version_id) version_id, is_applied FROM goose_db_version ORDER BY version_id, id DESC
			) latest WHERE is_applied`).Scan(&found.MigrationVersion); err != nil {
			return fail(err)
		}
	}
	return found, nil
}

// dump writes the snapshot as SQL with pg_dump.
func (s *snapshot) dump(ctx context.Context, databaseURL string, out io.Writer) error {
	args := []string{"--format=plain", "--encoding=UTF8", "--no-owner", "--no-privileges", "--snapshot=" + s.id}
	return runTool(ctx, "pg_dump", databaseURL, args, nil, out)
}

// checkEmpty refuses a database that holds anything a dump would collide with.
func checkEmpty(ctx context.Context, databaseURL string) (err error) {
	conn, err := connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close(context.WithoutCancel(ctx))) }()
	var relations int
	err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p', 'v', 'm', 'S') AND n.nspname <> 'information_schema' AND n.nspname NOT LIKE 'pg\_%'`).Scan(&relations)
	if err != nil {
		return fmt.Errorf("read the database: %w", err)
	}
	if relations > 0 {
		return fmt.Errorf("database %s: %w: it holds %d tables or sequences; restore into a new, empty database",
			describeDatabase(databaseURL), ErrExists, relations)
	}
	return nil
}

// serverVersionNum reads PostgreSQL's integer server_version_num (e.g. 160004
// for 16.4, 170002 for 17.2) from the target database.
func serverVersionNum(ctx context.Context, databaseURL string) (version int, err error) {
	conn, err := connect(ctx, databaseURL)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, conn.Close(context.WithoutCancel(ctx))) }()
	var raw string
	if err = conn.QueryRow(ctx, "SHOW server_version_num").Scan(&raw); err != nil {
		return 0, fmt.Errorf("read the database version: %w", err)
	}
	version, err = strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("parse server_version_num %q: %w", raw, err)
	}
	return version, nil
}

// filterDumpForServer strips pg_dump 17+ header statements that older target
// PostgreSQL servers (< 170000) reject, leaving the rest of the SQL stream
// untouched. For servers >= 170000 it returns dump directly.
func filterDumpForServer(dump io.Reader, serverVersion int) io.Reader {
	if serverVersion >= pgTransactionTimeout {
		return dump
	}
	return &compatDumpReader{br: bufio.NewReader(dump)}
}

type compatDumpReader struct {
	br         *bufio.Reader
	buf        []byte
	pastHeader bool
	eof        bool
}

func (r *compatDumpReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		if r.pastHeader {
			return r.br.Read(p)
		}
		line, err := r.br.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		if errors.Is(err, io.EOF) {
			r.eof = true
			if len(line) == 0 {
				return 0, io.EOF
			}
		}
		trimmed := strings.TrimRight(string(line), "\r\n")
		if trimmed == "SET transaction_timeout = 0;" {
			continue
		}
		if !isDumpHeaderLine(trimmed) {
			r.pastHeader = true
		}
		r.buf = line
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

func isDumpHeaderLine(line string) bool {
	return line == "" ||
		strings.HasPrefix(line, "--") ||
		strings.HasPrefix(line, "SET ") ||
		strings.HasPrefix(line, "SELECT pg_catalog.set_config(") ||
		strings.HasPrefix(line, `\restrict `)
}

// loadDump runs the dump with psql. A failure leaves the database empty.
func loadDump(ctx context.Context, databaseURL string, dump io.Reader) error {
	version, err := serverVersionNum(ctx, databaseURL)
	if err != nil {
		return err
	}
	args := []string{"--no-psqlrc", "--quiet", "--set=ON_ERROR_STOP=1", "--single-transaction", "--output=" + os.DevNull, "--file=-"}
	return runTool(ctx, "psql", databaseURL, args, filterDumpForServer(dump, version), io.Discard)
}

// findTool explains what to do when a client program of PostgreSQL is missing.
func findTool(name string) (string, error) {
	found, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s was not found: install the PostgreSQL client tools or add their directory to PATH", name)
	}
	return found, nil
}

func runTool(ctx context.Context, name, databaseURL string, args []string, in io.Reader, out io.Writer) error {
	program, err := findTool(name)
	if err != nil {
		return err
	}
	connection, password := toolConnection(databaseURL)
	args = append(args, "--no-password", "--dbname="+connection)
	command := exec.CommandContext(ctx, program, args...) // #nosec G204 -- a fixed program; no shell is involved
	command.Env = os.Environ()
	if password != "" {
		// Arguments are visible to every user of the machine, the environment is not.
		command.Env = append(command.Env, "PGPASSWORD="+password)
	}
	var said limitedBuffer
	command.Stdin, command.Stdout, command.Stderr = in, out, &said
	if err = command.Run(); err != nil {
		if text := strings.TrimSpace(said.kept.String()); text != "" {
			return fmt.Errorf("%s: %w: %s", name, err, text)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// limitedBuffer keeps the first bytes of what a program complains about.
type limitedBuffer struct{ kept bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxToolErrorText - b.kept.Len(); room > 0 {
		b.kept.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// toolConnection turns the database URL of the server into one for libpq: the
// password is returned apart, and settings only pgx knows are dropped.
func toolConnection(databaseURL string) (connection, password string) {
	if cfg, err := pgx.ParseConfig(databaseURL); err == nil {
		password = cfg.Password
	}
	if !strings.Contains(databaseURL, "://") {
		return passwordSetting.ReplaceAllLiteralString(databaseURL, ""), password
	}
	u, err := url.Parse(databaseURL)
	if err != nil {
		return "", password
	}
	if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	query := u.Query()
	for key := range query {
		if key == "password" || strings.HasPrefix(key, "pool_") || strings.HasSuffix(key, "_cache_capacity") || key == "default_query_exec_mode" {
			query.Del(key)
		}
	}
	u.RawQuery = query.Encode()
	return u.String(), password
}

// describeDatabase names a database without its password.
func describeDatabase(databaseURL string) string {
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return "(malformed address)"
	}
	return fmt.Sprintf("%q on %s:%d", cfg.Database, cfg.Host, cfg.Port)
}
