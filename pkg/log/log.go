package log

import (
	"errors"
	"fmt"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New creates a JSON logger and returns a function that closes its file outputs.
// Stop using the logger and its children before calling cleanup. Standard streams stay open.
// ErrorOutputPaths receives Zap internal errors, not application Error logs.
func New(cfg Config) (logger *zap.Logger, cleanup func() error, err error) {
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	level, err := zapcore.ParseLevel(cfg.Level)
	if err != nil {
		return nil, nil, fmt.Errorf("log: parse level: %w", err)
	}
	outputs := newOutputs(cfg)
	output, err := outputs.open(cfg.OutputPaths)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("log: open output: %w", err), outputs.close())
	}
	errorOutput, err := outputs.open(cfg.ErrorOutputPaths)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("log: open error output: %w", err), outputs.close())
	}
	encoderConfig := zap.NewProductionEncoderConfig()
	encoderConfig.TimeKey = "time"
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	encoder := zapcore.NewJSONEncoder(encoderConfig)
	// No sampler: record every enabled entry.
	core := zapcore.NewCore(encoder, output, level)
	return zap.New(core, zap.ErrorOutput(errorOutput), zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel)), outputs.close, nil
}
