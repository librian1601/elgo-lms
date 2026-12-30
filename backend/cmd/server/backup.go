package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/librian1601/elgo-lms/backend/internal/app"
	"github.com/librian1601/elgo-lms/backend/internal/opsbackup"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
)

// passphraseEnv holds the passphrase of encrypted configurations. Unlike the
// flag it does not show up in the process list or in the history of the shell.
const passphraseEnv = "ELGO_BACKUP_PASSPHRASE" // #nosec G101 -- a variable name, not a credential

const backupUsage = `usage: elgo-lms backup --output <file.zip> [options]

Writes elgo.yaml, a description of the database and the list of stored files into
one archive. Neither the content of the database nor that of the files is
included unless you ask for it.

`

const restoreUsage = `usage: elgo-lms restore --input <file.zip> [options]

Checks the whole archive first. Without a target (--config-out,
--restore-storage-dir, --restore-db), or with --dry-run, it only prints what the
archive holds and what would be restored.

An archive can carry SQL that runs with the rights of the database user: restore
only archives from a place you trust.

`

// parseCommand parses args. ok is false when the command has ended already, with
// exitCode.
func parseCommand(flags *flag.FlagSet, usage string, args []string, stderr io.Writer) (exitCode int, ok bool) {
	flags.SetOutput(stderr)
	flags.Usage = func() {
		// Nothing is left to do if even the usage cannot be printed.
		if err := writef(stderr, "%s", usage); err == nil {
			flags.PrintDefaults()
		}
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if flags.NArg() > 0 {
		return usageError(stderr, flags.Name(), fmt.Sprintf("unexpected argument %q", flags.Arg(0))), false
	}
	return 0, true
}

func usageError(stderr io.Writer, command, problem string) int {
	if err := writef(stderr, "%s: %s; see elgo-lms %s --help\n", command, problem, command); err != nil {
		return 1
	}
	return 2
}

func commandError(stderr io.Writer, command string, problem error) int {
	if err := writef(stderr, "%s: %v\n", command, problem); err != nil {
		return 1
	}
	return 1
}

func passphraseOf(value string) string {
	if value != "" {
		return value
	}
	return os.Getenv(passphraseEnv)
}

func handleBackupCLI(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	output := flags.String("output", "", "archive to create, such as backup.zip (required)")
	configFile := flags.String("config", "", "elgo.yaml to back up (default: $"+config.ConfigPathEnv+" or "+config.DefaultConfigPath+")")
	mode := flags.String("config-mode", string(opsbackup.ConfigRedacted), "how to store elgo.yaml: redacted, encrypted or plain")
	passphrase := flags.String("passphrase", "", "passphrase for --config-mode encrypted; better set $"+passphraseEnv)
	dump := flags.Bool("include-db-dump", false, "include the content of the database (needs pg_dump)")
	files := flags.Bool("include-local-storage", false, "include the uploaded files of the local storage")
	if exitCode, ok := parseCommand(flags, backupUsage, args, stderr); !ok {
		return exitCode
	}
	configMode := opsbackup.ConfigMode(*mode)
	secret := passphraseOf(*passphrase)
	switch {
	case *output == "":
		return usageError(stderr, "backup", "--output is required")
	case !configMode.Valid():
		return usageError(stderr, "backup", "--config-mode must be redacted, encrypted or plain")
	case configMode == opsbackup.ConfigEncrypted && secret == "":
		return usageError(stderr, "backup", "--config-mode encrypted needs a passphrase in $"+passphraseEnv+" or --passphrase")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	options, notes, err := backupSettings(*configFile)
	if err != nil {
		return commandError(stderr, "backup", err)
	}
	options.Output, options.ConfigMode, options.Passphrase = *output, configMode, secret
	options.IncludeDump, options.IncludeStorage = *dump, *files
	manifest, err := opsbackup.Backup(ctx, options)
	if err != nil {
		return commandError(stderr, "backup", err)
	}

	var text strings.Builder
	fmt.Fprintf(&text, "backup written to %s\n%s", *output, describeManifest(manifest))
	if !manifest.Database.DumpIncluded {
		notes = append(notes, "The content of the database is not included; add --include-db-dump or back it up with pg_dump.")
	}
	if !manifest.Storage.FilesIncluded && manifest.Storage.ObjectCount > 0 {
		notes = append(notes, "The uploaded files are only listed, not included.")
	}
	if configMode == opsbackup.ConfigPlain {
		notes = append(notes, "The archive holds elgo.yaml with its secrets: keep it as safe as the server itself.")
	}
	for _, note := range notes {
		fmt.Fprintf(&text, "note: %s\n", note)
	}
	if err = writef(stdout, "%s", text.String()); err != nil {
		return 1
	}
	return 0
}

// backupSettings reads the configuration as the server does.
func backupSettings(configFile string) (options opsbackup.BackupOptions, notes []string, err error) {
	env, err := config.ReadEnvironment(config.Source{EnvFiles: envFiles, ConfigPath: configFile})
	if err != nil {
		return opsbackup.BackupOptions{}, nil, err
	}
	if configFile != "" && !env.HasConfigFile() {
		return opsbackup.BackupOptions{}, nil, fmt.Errorf("%s does not exist", configFile)
	}
	cfg, err := env.Config()
	if err != nil {
		return opsbackup.BackupOptions{}, nil, err
	}
	options = opsbackup.BackupOptions{DatabaseURL: cfg.DatabaseURL, Storage: app.StorageOptions(cfg), AppVersion: version}
	if env.HasConfigFile() {
		options.ConfigYAML, err = os.ReadFile(env.ConfigPath())
		if names := env.Overridden(); len(names) > 0 {
			notes = append(notes, "Set by the environment and therefore not in the archived elgo.yaml: "+strings.Join(names, ", ")+".")
		}
		return options, notes, err
	}
	file, err := env.File()
	if err != nil {
		return opsbackup.BackupOptions{}, nil, err
	}
	options.ConfigYAML, err = config.EncodeFile(file)
	notes = append(notes, "There is no elgo.yaml here; the archived one was made from the environment.")
	return options, notes, err
}

func handleRestoreCLI(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	input := flags.String("input", "", "archive to read (required)")
	dryRun := flags.Bool("dry-run", false, "check the archive and the targets, print the plan and change nothing")
	configOut := flags.String("config-out", "", "where to write elgo.yaml (mode 0600)")
	passphrase := flags.String("passphrase", "", "passphrase of an encrypted elgo.yaml; better set $"+passphraseEnv)
	storageDir := flags.String("restore-storage-dir", "", "directory of the local storage to restore the uploaded files to")
	restoreDB := flags.Bool("restore-db", false, "load the dump into the configured database, which must be empty (needs psql)")
	force := flags.Bool("force", false, "replace existing files; never applies to the database")
	if exitCode, ok := parseCommand(flags, restoreUsage, args, stderr); !ok {
		return exitCode
	}
	if *input == "" {
		return usageError(stderr, "restore", "--input is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	options := opsbackup.RestoreOptions{
		Input: *input, DryRun: *dryRun, Passphrase: passphraseOf(*passphrase), ConfigOut: *configOut,
		StorageDir: *storageDir, RestoreDB: *restoreDB, Force: *force,
	}
	if *restoreDB {
		databaseURL, err := configuredDatabase()
		if err != nil {
			return commandError(stderr, "restore", err)
		}
		options.DatabaseURL = databaseURL
	}
	report, err := opsbackup.Restore(ctx, options)
	if report.Manifest.Format != "" {
		if wErr := writef(stdout, "%s", describeReport(report, *dryRun, err)); wErr != nil {
			return 1
		}
	}
	if err != nil {
		return commandError(stderr, "restore", err)
	}
	return 0
}

// configuredDatabase is the database of this server, or empty before it is
// installed.
func configuredDatabase() (string, error) {
	env, err := config.ReadEnvironment(config.Source{EnvFiles: envFiles})
	if err != nil {
		return "", err
	}
	if databaseURL, ok := env.EnvDatabaseURL(); ok {
		return databaseURL, nil
	}
	if !env.HasConfigFile() {
		return "", nil
	}
	file, _, err := config.ReadFile(env.ConfigPath())
	return file.Database.URL, err
}

func describeManifest(m opsbackup.Manifest) string {
	rows := int64(0)
	for _, count := range m.Database.TableCounts {
		rows += count
	}
	included := func(yes bool) string {
		if yes {
			return "content included"
		}
		return "description only"
	}
	return fmt.Sprintf("  created:       %s by elgo-lms %s\n  configuration: %s\n  database:      migration %d, %d tables, %d rows (%s)\n  stored files:  %d in %s storage, %d bytes (%s)\n",
		m.CreatedAt.Format("2006-01-02 15:04:05 UTC"), m.AppVersion, m.ConfigMode,
		m.Database.MigrationVersion, len(m.Database.TableCounts), rows, included(m.Database.DumpIncluded),
		m.Storage.ObjectCount, m.Storage.Driver, m.Storage.TotalBytes, included(m.Storage.FilesIncluded))
}

func describeReport(report opsbackup.Report, dryRun bool, failure error) string {
	var text strings.Builder
	fmt.Fprintf(&text, "the archive is intact\n%s", describeManifest(report.Manifest))
	switch {
	case len(report.Actions) == 0:
		text.WriteString("nothing was restored: name a target with --config-out, --restore-storage-dir or --restore-db\n")
		return text.String()
	case report.Done:
		text.WriteString("restored:\n")
	case dryRun:
		text.WriteString("dry run, nothing was changed; this would be restored:\n")
	default:
		text.WriteString("requested:\n")
	}
	for _, action := range report.Actions {
		state := ""
		if action.Blocker != nil {
			state = " [not possible]"
		}
		fmt.Fprintf(&text, "  %s -> %s%s\n", action.What, action.Target, state)
	}
	if failure == nil || dryRun {
		for _, warning := range report.Warnings {
			fmt.Fprintf(&text, "\nWARNING: %s\n", warning)
		}
	}
	return text.String()
}
