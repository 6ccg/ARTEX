package db

import (
	"database/sql"
	"os"

	"github.com/Autumn-27/artex/internal/netroute"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Only database/control sockets use the backend exception to mandatory routing.
func openSQL(dsn string) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if os.Getenv("ARTEX_EGRESS_URL") != "" {
		cfg.DialFunc = netroute.BackendDialContext
	}
	return stdlib.OpenDB(*cfg), nil
}
