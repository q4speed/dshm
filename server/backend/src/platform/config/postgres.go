package config

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

var errMissingDatabase = errors.New("PostgreSQL is not configured")

type postgresConfig struct {
	Host     string `yaml:"host"`
	Port     string `yaml:"port"`
	Database string `yaml:"database"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// LoadDatabase allows connectivity checks and explicit migrations independent of HTTP/TLS.
func LoadDatabase(env func(string) string) (string, error) {
	if dsn := env(prefix + "DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	file, err := readFile(env)
	if err != nil {
		return "", err
	}
	dsn, err := file.PostgreSQL.resolve(env)
	if err == nil && dsn == "" {
		return "", errMissingDatabase
	}
	return dsn, err
}

func (p postgresConfig) resolve(env func(string) string) (string, error) {
	if dsn := env(prefix + "DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	host := value(env, "DB_HOST", p.Host, "")
	name := value(env, "DB_NAME", p.Database, "")
	user := value(env, "DB_USER", p.Username, "")
	password := value(env, "DB_PASSWORD", p.Password, "")
	port := value(env, "DB_PORT", p.Port, "5432")
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", errors.New("invalid postgresql.port")
	}
	if host == "" && name == "" && user == "" && password == "" {
		return "", nil
	}
	if host == "" || name == "" || user == "" {
		return "", errors.New("postgresql.host, database and username must be supplied together")
	}
	if strings.ContainsAny(host, " /\\?#@,\t\r\n") || (strings.Contains(host, ":") && net.ParseIP(host) == nil) {
		return "", errors.New("invalid postgresql.host")
	}
	// Build the URL from fields so punctuation and whitespace in credentials survive intact.
	conn := url.URL{
		Scheme: "postgres", Host: net.JoinHostPort(host, strconv.Itoa(n)), User: url.UserPassword(user, password),
		Path: "/" + name, RawPath: "/" + url.PathEscape(name),
	}
	return conn.String(), nil
}
