// Package scheduler runs named, in-process cron tasks with cooperative cancellation.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"goempty/pkg/log"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

// Task defines one schedule. Timeout zero adds no execution deadline.
// Run must propagate ctx and return when it is canceled. Errors are logged;
// tasks are not automatically retried.
type Task interface {
	Name() string
	Spec() string
	Timeout() time.Duration
	Run(ctx context.Context) error
}

// Locker attempts to acquire a task lease without waiting for another holder.
type Locker interface {
	// TryLock returns false with no error when the key is held. The lock expires after ttl.
	TryLock(ctx context.Context, key string, ttl time.Duration) (bool, error)
}

// Scheduler is constructed with New. Register tasks before Start. A stopped
// scheduler cannot be restarted. Different tasks may execute concurrently.
type Scheduler struct {
	mu      sync.Mutex
	cron    *cron.Cron
	locker  Locker
	lockTTL time.Duration
	names   map[string]struct{}
	started bool
	stopped bool
	runCtx  context.Context
	cancel  context.CancelFunc
	done    context.Context
}

// New validates configuration without starting goroutines.
func New(cfg Config) (*Scheduler, error) {
	if cfg.Locker == nil {
		return nil, errors.New("scheduler: locker is required")
	}
	if cfg.LockTTL < time.Millisecond {
		return nil, errors.New("scheduler: lock TTL must be at least one millisecond")
	}
	return &Scheduler{
		cron:    cron.New(cron.WithLogger(cronLogger{})),
		locker:  cfg.Locker,
		lockTTL: cfg.LockTTL,
		names:   make(map[string]struct{}),
	}, nil
}

// Register validates a task and rejects duplicate names or registration after Start.
// Specs use five fields (minute first), or descriptors such as @every 10m.
// Cron expressions use time.Local and cannot specify a timezone prefix.
// Tasks must stop accessing protected resources before their lease expires.
func (s *Scheduler) Register(task Task) error {
	if task == nil {
		return errors.New("scheduler: task is required")
	}
	name, spec, timeout := task.Name(), task.Spec(), task.Timeout()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.stopped {
		return errors.New("scheduler: registration is closed")
	}
	if name == "" || strings.TrimSpace(name) != name {
		return errors.New("scheduler: task name must be nonempty without surrounding whitespace")
	}
	if timeout < 0 {
		return fmt.Errorf("scheduler: task %q requires a nonnegative timeout", name)
	}
	if _, exists := s.names[name]; exists {
		return fmt.Errorf("scheduler: duplicate task %q", name)
	}
	if strings.HasPrefix(spec, "TZ=") || strings.HasPrefix(spec, "CRON_TZ=") {
		return fmt.Errorf("scheduler: task %q must use the local timezone", name)
	}
	job := cron.NewChain(cron.SkipIfStillRunning(cronLogger{name: name})).Then(
		cron.FuncJob(func() { s.execute(task) }),
	)
	if _, err := s.cron.AddJob(spec, job); err != nil {
		return fmt.Errorf("scheduler: task %q: %w", name, err)
	}
	s.names[name] = struct{}{}
	return nil
}

// Start launches scheduling without blocking. Repeated calls while started are
// no-ops. ctx supplies task values, cancellation and any parent deadline.
// The owner must call Stop even if ctx has already been canceled.
func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return errors.New("scheduler: cannot start after stop")
	}
	if s.started {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("scheduler: start: %w", err)
	}
	s.runCtx, s.cancel = context.WithCancel(ctx)
	s.started = true
	s.cron.Start()
	return nil
}

// Stop prevents new schedules, cancels running tasks, and waits for completion.
// ctx bounds the wait, not task lifetime: Go cannot forcibly terminate handlers.
// After a timeout callers may call Stop again to continue waiting.
func (s *Scheduler) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.stopped {
		s.stopped = true
		s.done = s.cron.Stop()
		if s.cancel != nil {
			s.cancel()
		}
	}
	done := s.done.Done()
	s.mu.Unlock()
	select {
	case <-done:
		return nil
	default:
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("scheduler: stop: %w", ctx.Err())
	}
}

func getLockKey(name string) string {
	return "scheduler:lock:v1:" + name
}

func (s *Scheduler) execute(task Task) {
	ctx := s.runCtx
	if ctx.Err() != nil {
		return
	}
	name := task.Name()
	traceID, err := uuid.NewRandom()
	if err != nil {
		log.Error(ctx, "Generate task trace ID failed", zap.String("task_name", name), zap.Error(err))
		return
	}
	ctx = context.WithValue(ctx, "trace_id", traceID.String())
	timeout := task.Timeout()
	lockTTL := max(s.lockTTL, timeout)
	locked, err := s.locker.TryLock(ctx, getLockKey(name), lockTTL)
	if err != nil {
		log.Error(ctx, "Acquire scheduled task lock failed", zap.String("task_name", name), zap.Error(err))
		return
	}
	if !locked {
		log.Info(ctx, "Scheduled task skipped", zap.String("task_name", name), zap.String("reason", "lock held"))
		return
	}
	if ctx.Err() != nil {
		return
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	started := time.Now()
	// Recover inside SkipIfStillRunning so its execution token is always returned.
	defer func() {
		if value := recover(); value != nil {
			log.Error(ctx, "Scheduled task panicked", zap.String("task_name", name),
				zap.Duration("duration", time.Since(started)), zap.Any("panic", value), zap.ByteString("stack", debug.Stack()))
		}
	}()
	log.Info(ctx, "Scheduled task started", zap.String("task_name", name))
	if err := task.Run(ctx); err != nil {
		log.Error(ctx, "Scheduled task failed", zap.String("task_name", name),
			zap.Duration("duration", time.Since(started)), zap.Error(err))
		return
	}
	log.Info(ctx, "Scheduled task completed", zap.String("task_name", name), zap.Duration("duration", time.Since(started)))
}

// cronLogger adapts engine and skip diagnostics to the existing project logger.
type cronLogger struct{ name string }

func (l cronLogger) Info(msg string, keysAndValues ...interface{}) {
	fields := []zap.Field{zap.String("event", msg), zap.Any("details", keysAndValues)}
	if l.name != "" {
		log.Info(context.Background(), "Scheduled task skipped", append(fields, zap.String("task_name", l.name))...)
		return
	}
	log.Debug(context.Background(), "Scheduler event", fields...)
}

func (l cronLogger) Error(err error, msg string, keysAndValues ...interface{}) {
	log.Error(context.Background(), "Scheduler error", zap.String("event", msg),
		zap.Any("details", keysAndValues), zap.Error(err))
}
