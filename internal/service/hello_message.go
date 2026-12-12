package service

import (
	"context"

	"goempty/internal/entity"
)

// PublishGreetingMessage publishes a greeting message to Kafka.
func (s *HelloService) PublishGreetingMessage(ctx context.Context, message entity.HelloGreetingMessage) error {
	return s.helloMessagePublisher.PublishGreeting(ctx, message)
}
