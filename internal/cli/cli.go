package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/internal/logic"
	"github.com/robtme/chart-media-manager/internal/sqlite"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

var (
	db               *sqlite.Service
	dbPath, logPath  string
	debug, prettyLog bool
	lg               domain.Logic
	log              zerolog.Logger
	version          string
)

// New builds the command tree. The logger only exists once a command starts running; use Logger.
func New(v string) *cobra.Command {
	version = v
	cmd := &cobra.Command{
		Use:     "chart-media-manager",
		Short:   "Chart Media Manager",
		Long:    `Chart Media Manager`,
		Version: version,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			configDir, err := logic.ConfigDir()
			if err != nil {
				fmt.Fprintf(os.Stderr, "Unable to retrieve home directory: %v\n", err)
				os.Exit(1)
			}

			if err = os.MkdirAll(configDir, 0o700); err != nil {
				fmt.Fprintf(os.Stderr, "Unable to create config directory %s, using the current directory: %v\n", configDir, err)

				configDir = "."
			}

			if dbPath == "" {
				dbPath = filepath.Join(configDir, "data.db")
			}

			if logPath == "" {
				logPath = filepath.Join(configDir, "chart-media-manager.log")
			}

			logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Unable to create log file: %s: %v\n", logPath, err)
				os.Exit(1)
			}

			// Levels are gated globally, so the logger itself never filters. Warn holds until the logic
			// service applies the saved level; zerolog's default would print every startup query.
			log = zerolog.New(logFile).With().Timestamp().Logger()
			zerolog.SetGlobalLevel(zerolog.WarnLevel)

			if prettyLog {
				log = log.Output(zerolog.MultiLevelWriter(logFile, zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339}))
			}
		},
	}

	cmd.PersistentFlags().StringVar(&dbPath, "dbPath", os.Getenv("DB_PATH"), "Internal database path")
	cmd.PersistentFlags().BoolVar(&debug, "debug", getEnvBool("DEBUG", false), "Force log level to debug")
	cmd.PersistentFlags().StringVar(&logPath, "logPath", os.Getenv("LOG_PATH"), "Set log path")
	cmd.PersistentFlags().BoolVar(&prettyLog, "prettyLog", getEnvBool("PRETTY_LOG", true), "Pretty print logs to console")

	cmd.AddCommand(newLibraryCMD())
	cmd.AddCommand(newServeCMD())
	cmd.AddCommand(newSettingsCMD())
	cmd.AddCommand(newSongCMD())

	return cmd
}

// Open opens the database and creates the logic service. The caller closes the database and shuts the
// service down.
func Open() (*sqlite.Service, domain.Logic, error) { //nolint:ireturn // Callers depend on the interface, as in the HTTP layer.
	database := sqlite.NewDB(dbPath, log)
	if err := database.Open(); err != nil {
		return nil, nil, fmt.Errorf("open database: %w", err)
	}

	db = database

	service, err := logic.New(log, db, logPath, version)
	if err != nil {
		return nil, nil, fmt.Errorf("create logic service: %w", err)
	}

	lg = service

	// New applies the saved log level; --debug still wins over it.
	if debug {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}

	return db, lg, nil
}

// Logger returns the logger built when the running command started.
func Logger() zerolog.Logger {
	return log
}

// closeLogic stops background work, then closes the database under it.
func closeLogic() {
	if lg != nil {
		if err := lg.Shutdown(); err != nil {
			log.Warn().Err(err).Msg("Failed to stop background work")
		}
	}

	if db != nil {
		_ = db.Close()
	}
}

// fail logs err and exits non-zero, so scripts and health checks see the failure.
func fail(err error, msg string) {
	// With pretty logging the console writer already prints the error; otherwise only the log file gets it.
	if !prettyLog {
		fmt.Fprintf(os.Stderr, "%s: %v\n", msg, err)
	}

	// Fatal exits without running the deferred teardown, so run it first.
	closeLogic()

	log.Fatal().Err(err).Msg(msg)
}

// getEnvBool returns an environment variable as a bool, or fallback when it's unset or not a bool.
func getEnvBool(key string, fallback bool) bool {
	if value, err := strconv.ParseBool(os.Getenv(key)); err == nil {
		return value
	}

	return fallback
}

// withLogic opens the database and logic service for the duration of a command. Background work the
// command started is stopped before the database closes under it.
func withLogic(run func(cmd *cobra.Command, args []string)) func(*cobra.Command, []string) {
	return func(cmd *cobra.Command, args []string) {
		_, _, err := Open()
		if err != nil {
			fail(err, "Failed to start logic service")
		}

		defer closeLogic()

		run(cmd, args)
	}
}
