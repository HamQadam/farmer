// File: internal/logger/logger.go
package logger

import (
	"log/slog" // Go's structured logging package (available in Go 1.21+)
	"os"
	"sync"
)

var (
	// defaultLogger is the global instance of the structured logger.
	defaultLogger *slog.Logger
	once          sync.Once // Ensures logger initialization happens only once.
)

const (
	// LogLevelEnvVar is the environment variable to set the log level.
	// Possible values: DEBUG, INFO, WARN, ERROR. Defaults to INFO.
	LogLevelEnvVar = "FARMER_LOG_LEVEL"
	LogSourceKey   = "source"
)

// Init initializes the global logger.
// It sets up a JSON logger by default, writing to os.Stdout.
// The log level can be configured via the FARMER_LOG_LEVEL environment variable.
// This function is designed to be called once, typically at application startup.
func Init() {
	once.Do(func() {
		logLevel := slog.LevelInfo // Default log level

		// Read log level from environment variable
		envLevel := os.Getenv(LogLevelEnvVar)
		switch envLevel {
		case "DEBUG":
			logLevel = slog.LevelDebug
		case "INFO":
			logLevel = slog.LevelInfo
		case "WARN":
			logLevel = slog.LevelWarn
		case "ERROR":
			logLevel = slog.LevelError
		}

		opts := &slog.HandlerOptions{
			Level:     logLevel,
			AddSource: true, // Adds source file and line number to log output
			ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
				// Customize attribute replacement if needed.
				// For example, to change the default time key from "time" to "timestamp":
				// if a.Key == slog.TimeKey {
				// 	a.Key = "timestamp"
				// }
				// Or to shorten the source key:
				if a.Key == slog.SourceKey {
					//sourceVal, ok := a.Value.Any().(*slog.Source)
					_, ok := a.Value.Any().(*slog.Source)
					if ok {
						// You might want to shorten the path, e.g., keep only the file name
						// For now, keep it as is, but this is where you'd customize it.
						// Example: a.Value = slog.StringValue(filepath.Base(sourceVal.File) + ":" + strconv.Itoa(sourceVal.Line))
					}
				}
				return a
			},
		}

		// Using JSONHandler for structured logs, which are easier to parse.
		// For more human-readable console output during development, NewTextHandler can be used.
		handler := slog.NewJSONHandler(os.Stdout, opts)
		defaultLogger = slog.New(handler)

		// Set this logger as the global default for the slog package.
		// This allows other packages to use slog.Info, slog.Debug, etc., directly.
		slog.SetDefault(defaultLogger)
		slog.Info("Logger initialized", "level", logLevel.String())
	})
}

// Get returns the initialized global logger instance.
// It's generally recommended to use the package-level functions (Info, Debug, etc.)
// or the global slog functions after Init() has been called.
func Get() *slog.Logger {
	if defaultLogger == nil {
		// Fallback initialization if Init() was not explicitly called.
		// This is a safety net, but explicit initialization in main is preferred.
		Init()
	}
	return defaultLogger
}

// Debug logs a message at DebugLevel.
// The message includes key-value pairs for structured logging.
func Debug(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Debug(msg, args...)
	}
}

// Info logs a message at InfoLevel.
// The message includes key-value pairs for structured logging.
func Info(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Info(msg, args...)
	}
}

// Warn logs a message at WarnLevel.
// The message includes key-value pairs for structured logging.
func Warn(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Warn(msg, args...)
	}
}

// Error logs a message at ErrorLevel.
// The message includes key-value pairs for structured logging.
// It's common to pass an "error" key with the actual error object.
// e.g., logger.Error("operation failed", "error", err, "user_id", 123)
func Error(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Error(msg, args...)
	}
}

// With returns a new Logger that includes the given attributes in all log entries.
// This is useful for creating context-specific loggers (e.g., for a specific request or module).
// Example: reqLogger := logger.With("request_id", "xyz123")
//
//	reqLogger.Info("Processing request")
func With(args ...any) *slog.Logger {
	if defaultLogger == nil {
		Init() // Ensure logger is initialized
	}
	return defaultLogger.With(args...)
}
