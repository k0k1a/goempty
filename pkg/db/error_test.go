package db

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestIsDuplicateKey(t *testing.T) {
	duplicate := &mysql.MySQLError{Number: 1062}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"duplicate", duplicate, true},
		{"wrapped", fmt.Errorf("insert: %w", duplicate), true},
		{"foreign key", &mysql.MySQLError{Number: 1452}, false},
		{"same message", errors.New(duplicate.Error()), false},
		{"nil", nil, false},
	} {
		if got := IsDuplicateKey(tc.err); got != tc.want {
			t.Errorf("%s: IsDuplicateKey() = %t, want %t", tc.name, got, tc.want)
		}
	}
}
