// Package config resolves environment overrides and the instance YAML before startup.
package config

import (
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"

	"go.yaml.in/yaml/v3"
)

const DefaultPath = "/opt/1panel-dsh/conf/config.yaml"
const prefix = "ONEPANEL_DSH_"

type Config struct {
	Listen, CertFile, KeyFile, StateDir, DatabaseURL string
	Development                                      bool
	DevMail                                          *DevelopmentMailpit
}

type fileConfig struct {
	// Accept deprecated keys in older instance files. They cannot override persisted settings.
	LegacyLoginDays yaml.Node `yaml:"login_days"`
	LegacyMail      yaml.Node `yaml:"mail"`
	Server          struct {
		Mode     string `yaml:"mode"`
		Listen   string `yaml:"listen"`
		StateDir string `yaml:"state_dir"`
		CertFile string `yaml:"tls_cert"`
		KeyFile  string `yaml:"tls_key"`
	} `yaml:"server"`
	Dev struct {
		Mail DevelopmentMailpit `yaml:"mail"`
	} `yaml:"dev"`
	PostgreSQL postgresConfig `yaml:"postgresql"`
}

func readFile(env func(string) string) (fileConfig, error) {
	var file fileConfig
	path := env(prefix + "CONFIG")
	explicit := path != ""
	if !explicit {
		path = DefaultPath
	}
	f, err := os.Open(path)
	if !explicit && errors.Is(err, os.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return file, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	// Do not include parser errors: they may quote a password from the document.
	if d.Decode(&file) != nil || d.Decode(new(any)) != io.EOF {
		return fileConfig{}, errors.New("invalid config YAML: check field names and use a single document")
	}
	return file, nil
}

func value(env func(string) string, key, yamlValue, fallback string) string {
	if s := env(prefix + key); s != "" {
		return s
	}
	if yamlValue != "" {
		return yamlValue
	}
	return fallback
}

func Load(env func(string) string) (Config, error) {
	file, err := readFile(env)
	if err != nil {
		return Config{}, err
	}
	s := file.Server
	c := Config{
		StateDir: value(env, "STATE_DIR", s.StateDir, ".local"),
		CertFile: value(env, "TLS_CERT", s.CertFile, ""),
		KeyFile:  value(env, "TLS_KEY", s.KeyFile, ""),
	}
	defaultListen := ":8443"
	switch value(env, "MODE", s.Mode, "production") {
	case "development":
		c.Development = true
		c.DevMail, err = file.Dev.Mail.resolve(env)
		if err != nil {
			return Config{}, err
		}
		defaultListen = "127.0.0.1:8180"
	case "production":
	default:
		return Config{}, errors.New("invalid server.mode")
	}
	c.Listen = value(env, "LISTEN", s.Listen, defaultListen)
	host, port, err := net.SplitHostPort(c.Listen)
	n, e := strconv.Atoi(port)
	if err != nil || e != nil || n < 1 || n > 65535 {
		return Config{}, errors.New("invalid server.listen")
	}
	if c.Development {
		addr, err := netip.ParseAddr(host)
		if err != nil || !addr.IsLoopback() {
			return Config{}, errors.New("development requires a loopback IP")
		}
	}
	if (c.CertFile == "") != (c.KeyFile == "") || (!c.Development && c.CertFile == "") {
		return Config{}, errors.New("server.tls_cert and server.tls_key required together, mandatory in production")
	}
	c.DatabaseURL, err = file.PostgreSQL.resolve(env)
	if err != nil {
		return Config{}, err
	}
	if !c.Development && c.DatabaseURL == "" {
		return Config{}, errMissingDatabase
	}
	return c, nil
}
