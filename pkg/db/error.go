package db

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

// IsDuplicateKey reports whether err wraps a MySQL primary or unique key violation.
func IsDuplicateKey(err error) bool {
	var driverErr *mysql.MySQLError
	return errors.As(err, &driverErr) && driverErr.Number == 1062
}
