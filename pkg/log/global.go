package log

import (
	"context"
	"path/filepath"
	"sync"

	"goempty/pkg/env"

	"go.uber.org/zap"
)

// Logger is the structured logging interface that components can depend on.
// Implementations must support concurrent logging calls.
type Logger interface {
	Debug(msg string, fields ...zap.Field)
	Info(msg string, fields ...zap.Field)
	Warn(msg string, fields ...zap.Field)
	Error(msg string, fields ...zap.Field)
}

var defaultLogger = sync.OnceValue(newDefaultLogger)

// Default returns the shared logger, initializing it on first use.
func Default() *ContextLogger {
	return defaultLogger()
}

// Init initializes the default logger and panics on a setup error.
// Repeated calls reuse the default logger.
func Init() {
	defaultLogger()
}

func newDefaultLogger() *ContextLogger {
	logger, _, err := New(Config{
		Level:            env.Get("LEVEL", "info"),
		OutputPaths:      []string{"stdout", filepath.Join("logs", env.AppName()+"_"+env.Env()+".log")},
		ErrorOutputPaths: []string{"stderr"},
		MaxSize:          100,
		MaxAge:           90,
		MaxBackups:       0,
		Compress:         true,
	})
	if err != nil {
		panic(err)
	}
	return &ContextLogger{logger: logger.WithOptions(zap.AddCallerSkip(1))}
}

// Debug records a debug entry using the default logger.
func Debug(ctx context.Context, msg string, fields ...zap.Field) {
	defaultLogger().logger.Debug(msg, withFields(ctx, fields...)...)
}

// Info records an info entry using the default logger.
func Info(ctx context.Context, msg string, fields ...zap.Field) {
	defaultLogger().logger.Info(msg, withFields(ctx, fields...)...)
}

// Warn records a warning entry using the default logger.
func Warn(ctx context.Context, msg string, fields ...zap.Field) {
	defaultLogger().logger.Warn(msg, withFields(ctx, fields...)...)
}

// Error records an error entry using the default logger.
func Error(ctx context.Context, msg string, fields ...zap.Field) {
	defaultLogger().logger.Error(msg, withFields(ctx, fields...)...)
}

// ContextLogger records structured logs with fields from the call context.
// Obtain the shared instance with Default.
type ContextLogger struct {
	logger *zap.Logger
}

// Debug records a debug entry.
func (l *ContextLogger) Debug(ctx context.Context, msg string, fields ...zap.Field) {
	l.logger.Debug(msg, withFields(ctx, fields...)...)
}

// Info records an info entry.
func (l *ContextLogger) Info(ctx context.Context, msg string, fields ...zap.Field) {
	l.logger.Info(msg, withFields(ctx, fields...)...)
}

// Warn records a warning entry.
func (l *ContextLogger) Warn(ctx context.Context, msg string, fields ...zap.Field) {
	l.logger.Warn(msg, withFields(ctx, fields...)...)
}

// Error records an error entry.
func (l *ContextLogger) Error(ctx context.Context, msg string, fields ...zap.Field) {
	l.logger.Error(msg, withFields(ctx, fields...)...)
}
