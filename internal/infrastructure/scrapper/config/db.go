package config

import (
	"errors"
	"fmt"
	"strings"
)

const (
	DefaultDBAccessType    = AccessTypeMemory
	DefaultPostgresPort    = 5432
	DefaultPostgresSSLMode = "disable"
)

type DBConfig struct {
	AccessType AccessType     `mapstructure:"access_type"`
	Postgres   PostgresConfig `mapstructure:"postgres"`
}

type AccessType string

const (
	AccessTypeMemory   AccessType = "memory"
	AccessTypeSQL      AccessType = "sql"
	AccessTypeSquirrel AccessType = "squirrel"
)

type PostgresConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Database string `mapstructure:"database"`
	User     string `mapstructure:"user"`
	// Password is loaded from config/env and never serialized by this type.
	// #nosec G117
	Password string `mapstructure:"password"`
	SSLMode  string `mapstructure:"ssl_mode"`
}

func (c *DBConfig) normalize() {
	c.AccessType = AccessType(strings.ToLower(strings.TrimSpace(string(c.AccessType))))
	c.Postgres.Host = strings.TrimSpace(c.Postgres.Host)
	c.Postgres.Database = strings.TrimSpace(c.Postgres.Database)
	c.Postgres.User = strings.TrimSpace(c.Postgres.User)
	c.Postgres.Password = strings.TrimSpace(c.Postgres.Password)
	c.Postgres.SSLMode = strings.ToLower(strings.TrimSpace(c.Postgres.SSLMode))
}

func (c *DBConfig) validate() error {
	switch c.AccessType {
	case AccessTypeMemory:
		return nil
	case AccessTypeSQL, AccessTypeSquirrel:
		if c.Postgres.Host == "" {
			return errors.New("db.postgres.host is required")
		}

		if c.Postgres.Port <= 0 {
			return errors.New("db.postgres.port must be greater than zero")
		}

		if c.Postgres.Database == "" {
			return errors.New("db.postgres.database is required")
		}

		if c.Postgres.User == "" {
			return errors.New("db.postgres.user is required")
		}

		if c.Postgres.Password == "" {
			return errors.New("db.postgres.password is required")
		}

		if c.Postgres.SSLMode == "" {
			return errors.New("db.postgres.ssl_mode is required")
		}

		return nil
	default:
		return fmt.Errorf(
			"db.access_type must be one of %q, %q or %q",
			AccessTypeMemory,
			AccessTypeSQL,
			AccessTypeSquirrel,
		)
	}
}
