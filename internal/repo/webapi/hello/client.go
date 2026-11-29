// Package hello demonstrates an outbound JSON API client. It is not wired into startup.
package hello

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-resty/resty/v2"
)

const maxResponseBytes = 1 << 20

type Repository interface {
	Hello(context.Context) (HelloResponse, error)
}

// Client reuses its HTTP client across calls; construct it once per upstream.
type Client struct {
	http *resty.Client
}

var _ Repository = (*Client)(nil)

func New(cfg Config) (*Client, error) {
	if cfg.Timeout < 0 {
		return nil, errors.New("hello upstream: timeout must not be negative")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Second
	}
	return &Client{http: resty.New().
		SetBaseURL(cfg.BaseURL).
		SetTimeout(cfg.Timeout).
		SetResponseBodyLimit(maxResponseBytes)}, nil
}

// Hello expects GET /hello to return {"message":"hello"}, without a JSON envelope.
// The example does not call this application's enveloped /hello endpoint.
func (c *Client) Hello(ctx context.Context) (HelloResponse, error) {
	var result HelloResponse
	resp, err := c.http.R().
		SetContext(ctx).
		SetHeader("Accept", "application/json").
		Get("/hello")
	if err != nil {
		return result, fmt.Errorf("hello upstream: request failed: %w", err)
	}
	if !resp.IsSuccess() {
		return result, fmt.Errorf("hello upstream: HTTP %d", resp.StatusCode())
	}
	if json.Unmarshal(resp.Body(), &result) != nil || result.Message == "" {
		return HelloResponse{}, errors.New("hello upstream: invalid response")
	}
	return result, nil
}
