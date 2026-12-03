package app

import (
	"fmt"
	"time"

	"goempty/internal/job"
	"goempty/internal/service"
	"goempty/pkg/env"
	"goempty/pkg/redis"
	"goempty/pkg/scheduler"

	goredis "github.com/redis/go-redis/v9"
)

type jobDependencies struct {
	HelloService *service.HelloService
	Locker       scheduler.Locker
}

func newSchedulerLocker(client *goredis.Client) *redis.Locker {
	return redis.NewLocker(client, env.AppName()+":"+env.Env()+":scheduler:lock:v1:")
}

func newScheduler(deps *jobDependencies) (*scheduler.Scheduler, error) {
	jobs, err := scheduler.New(scheduler.Config{
		Locker:  deps.Locker,
		LockTTL: 15 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	if err := jobs.Register(job.NewHelloJob(deps.HelloService)); err != nil {
		return nil, fmt.Errorf("register hello job: %w", err)
	}
	return jobs, nil
}
