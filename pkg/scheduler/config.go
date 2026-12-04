package scheduler

import "time"

// Config controls scheduling. Cron expressions use the process's local time.
type Config struct {
	// Locker is required and shared by every task.
	Locker Locker
	// LockTTL is the minimum lease duration. A longer task timeout extends it.
	LockTTL time.Duration
}
