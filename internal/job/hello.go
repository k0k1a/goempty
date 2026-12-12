// Package job contains the application's scheduled entry points.
package job

import (
	"context"
	"time"

	"goempty/internal/service"
	"goempty/pkg/log"

	"go.uber.org/zap"
)

// HelloJob logs the greeting on a schedule.
type HelloJob struct {
	helloService *service.HelloService
}

func NewHelloJob(helloService *service.HelloService) *HelloJob {
	return &HelloJob{helloService: helloService}
}

func (*HelloJob) Name() string           { return "hello" }
func (*HelloJob) Spec() string           { return "* * * * *" }
func (*HelloJob) Timeout() time.Duration { return 5 * time.Second }

func (j *HelloJob) Run(ctx context.Context) error {
	log.Info(ctx, "Hello task greeting", zap.String("message", j.helloService.Hello()))
	return nil
}
