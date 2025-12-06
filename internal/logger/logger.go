// File: internal/logger/logger.go
package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
)

var (
	defaultLogger *slog.Logger
	once          sync.Once
)

const (
	LogLevelEnvVar = "FARMER_LOG_LEVEL"
	LogSourceKey   = "source"
)

// Init initializes the global logger.
// If logFilePath is provided, logs are written to that file.
// If empty, logs are written to os.Stdout (not recommended for CLI mode).
func Init(logFilePath string) {
	once.Do(func() {
		var output io.Writer = os.Stdout

		// If a file path is specified, try to open/create it
		if logFilePath != "" {
			f, err := os.OpenFile(logFilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Logger: Failed to open log file '%s', falling back to stderr: %v\n", logFilePath, err)
				output = os.Stderr
			} else {
				output = f
			}
		}

		logLevel := slog.LevelInfo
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
			AddSource: true,
			ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
				// Optional: Shorten source path here if desired
				return a
			},
		}

		// Use JSON handler for file output
		handler := slog.NewJSONHandler(output, opts)
		defaultLogger = slog.New(handler)
		slog.SetDefault(defaultLogger)

		// Log the startup event only to the log destination
		slog.Info("Logger initialized", "level", logLevel.String(), "output", logFilePath)
	})
}

// Get returns the logger instance.
func Get() *slog.Logger {
	if defaultLogger == nil {
		Init("") // Fallback to stdout if accessed before Init
	}
	return defaultLogger
}

func Debug(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Debug(msg, args...)
	}
}
func Info(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Info(msg, args...)
	}
}
func Warn(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Warn(msg, args...)
	}
}
func Error(msg string, args ...any) {
	if defaultLogger != nil {
		defaultLogger.Error(msg, args...)
	}
}
func With(args ...any) *slog.Logger {
	if defaultLogger == nil {
		Init("")
	}
	return defaultLogger.With(args...)
}
