package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsDuplicateKey(t *testing.T) {
	duplicate := &pgconn.PgError{Code: "23505"}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"duplicate", duplicate, true},
		{"wrapped", fmt.Errorf("insert: %w", duplicate), true},
		{"foreign key", &pgconn.PgError{Code: "23503"}, false},
		{"same message", errors.New(duplicate.Error()), false},
		{"nil", nil, false},
	} {
		if got := IsDuplicateKey(tc.err); got != tc.want {
			t.Errorf("%s: IsDuplicateKey() = %t, want %t", tc.name, got, tc.want)
		}
	}
}
