package postgres

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// IsDuplicateKey reports whether err wraps a PostgreSQL primary or unique key violation.
func IsDuplicateKey(err error) bool {
	var driverErr *pgconn.PgError
	return errors.As(err, &driverErr) && driverErr.Code == "23505"
}
