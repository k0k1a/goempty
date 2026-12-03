package httpserver

import (
	"net/http"
	"testing"
	"time"
)

func TestNewValidation(t *testing.T) {
	handler := http.NotFoundHandler()
	for _, cfg := range []Config{
		{}, {Addr: "localhost"}, {Addr: "localhost:65536"},
		{Addr: ":8080", ReadHeaderTimeout: -time.Second},
		{Addr: ":8080", ReadTimeout: -time.Second},
		{Addr: ":8080", WriteTimeout: -time.Second},
		{Addr: ":8080", IdleTimeout: -time.Second},
	} {
		if _, err := New(cfg, handler); err == nil {
			t.Errorf("New(%+v) succeeded", cfg)
		}
	}
	if _, err := New(Config{Addr: ":8080"}, nil); err == nil {
		t.Fatal("New accepted nil handler")
	}
}
