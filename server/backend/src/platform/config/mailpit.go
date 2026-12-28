package config

import (
	"errors"
	"net/netip"
	"strconv"
)

// DevelopmentMailpit is used for delivery only. Administrator edits are stored
// separately in PostgreSQL and must never change this connection.
type DevelopmentMailpit struct {
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	Sender      string `yaml:"sender"`
	Username    string `yaml:"username"`
	Password    string `yaml:"password"`
	Certificate string `yaml:"certificate"`
}

func (m DevelopmentMailpit) resolve(env func(string) string) (*DevelopmentMailpit, error) {
	m.Host = value(env, "DEV_MAIL_HOST", m.Host, "")
	m.Sender = value(env, "DEV_MAIL_SENDER", m.Sender, "")
	m.Username = value(env, "DEV_MAIL_USERNAME", m.Username, "")
	m.Password = value(env, "DEV_MAIL_PASSWORD", m.Password, "")
	m.Certificate = value(env, "DEV_MAIL_CERTIFICATE", m.Certificate, "")
	if port := env(prefix + "DEV_MAIL_PORT"); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, errors.New("invalid dev.mail.port")
		}
		m.Port = int(n)
	}
	if m == (DevelopmentMailpit{}) {
		return nil, nil
	}
	ip, err := netip.ParseAddr(m.Host)
	if err != nil || !(ip.IsPrivate() || ip.IsLoopback()) {
		return nil, errors.New("dev.mail.host requires a private or loopback IP")
	}
	if m.Port < 1 || m.Port > 65535 || m.Sender == "" || m.Username == "" || m.Password == "" || m.Certificate == "" {
		return nil, errors.New("incomplete or invalid dev.mail settings")
	}
	return &m, nil
}
