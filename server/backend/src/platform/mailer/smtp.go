// Package mailer sends account messages only to the configured SMTP relay.
package mailer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

type SMTP struct {
	Address, From, Username, Password, Encryption string
	// A development mailbox can pin its own certificate without changing OS trust.
	RootCAs *x509.CertPool
}

func (s SMTP) Send(ctx context.Context, to, purpose, secret string) error {
	m := s
	host, _, err := net.SplitHostPort(m.Address)
	if err != nil {
		return err
	}
	title, text, err := message(purpose, secret)
	if err != nil {
		return err
	}
	conn, err := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, "tcp", m.Address)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
	cfg := &tls.Config{ServerName: host, RootCAs: m.RootCAs, MinVersion: tls.VersionTLS12}
	if m.Encryption == "TLS" {
		conn = tls.Client(conn, cfg)
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if m.Encryption != "TLS" {
		if err = c.StartTLS(cfg); err != nil {
			return err
		}
	}
	if m.Username != "" {
		if err = c.Auth(smtp.PlainAuth("", m.Username, m.Password, host)); err != nil {
			return err
		}
	}
	if err = c.Mail(m.From); err != nil {
		return err
	}
	if err = c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: 1Panel DSH %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", m.From, to, mime.BEncoding.Encode("utf-8", title), text); err != nil {
		return err
	}
	return w.Close()
}

func message(purpose, code string) (string, string, error) {
	var title, heading, instruction string
	switch purpose {
	case "admin_reset":
		// Match the printable base32 alphabet used by crypto/rand.Text.
		if len(code) < 26 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
			return "", "", errors.New("invalid temporary password")
		}
		return "管理员重置密码", strings.Join([]string{
			"一次性密码", "", code, "",
			"管理员已重置你的 1Panel DSH 登录密码。此密码在重置后 24 小时内有效，仅可使用一次。",
			"请使用原登录账号和此密码登录，登录后必须设置新密码。", "",
			"请勿向他人透露密码。若你未申请重置，请联系管理员。",
		}, "\r\n"), nil
	case "test":
		return "测试邮件", "邮件服务连接正常。这是一封来自 1Panel DSH 的测试邮件。", nil
	case "verify_code":
		title, heading = "验证邮箱", "邮箱验证码"
		instruction = "请登录 1Panel DSH，在右上角“个人信息”中填写验证码并保存。"
	case "reset_code":
		title, heading = "重置密码", "重置密码验证码"
		instruction = "请在“忘记密码”页面输入验证码和新密码。"
	default:
		return "", "", errors.New("invalid mail purpose")
	}
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return "", "", errors.New("invalid mail code")
	}
	// Isolate the code from punctuation and the numeric expiry for selection.
	body := strings.Join([]string{
		heading, "", code, "",
		"验证码在 10 分钟内有效，仅可使用一次。",
		instruction, "",
		"请勿向他人透露验证码。若非本人操作，请忽略本邮件。",
	}, "\r\n")
	return title, body, nil
}
