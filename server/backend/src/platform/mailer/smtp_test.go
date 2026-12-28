package mailer

import (
	"strings"
	"testing"
)

func TestCodeMessages(t *testing.T) {
	for _, purpose := range []string{"verify_code", "reset_code"} {
		title, body, err := message(purpose, "001239")
		if err != nil || title == "" || !strings.Contains(body, "10 分钟") || !strings.Contains(body, "一次") || strings.Contains(body, "://") {
			t.Errorf("incorrect message for %s", purpose)
		}
		if !strings.Contains(body, "\r\n\r\n001239\r\n\r\n") || strings.Count(body, "001239") != 1 {
			t.Errorf("%s: expected just the six digits on a line between blank lines", purpose)
		}
	}
	for _, bad := range []string{"", "12345", "1234567", "abc123"} {
		if _, _, err := message("reset_code", bad); err == nil {
			t.Error("invalid code included in email")
		}
	}
	if _, _, err := message("setup_code", "123456"); err == nil {
		t.Error("unexpected setup mail")
	}
	title, body, err := message("verify_code", "123456")
	if err != nil || title != "验证邮箱" || strings.Contains(body, "密码") || strings.Contains(body, "设密") {
		t.Error("verification mail should only verify the address")
	}
	if _, _, err := message("setup_link", "123456"); err == nil {
		t.Error("unexpected link mail")
	}
}

func TestAdminResetMessage(t *testing.T) {
	const password = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	title, body, err := message("admin_reset", password)
	if err != nil || strings.Contains(title, password) || strings.Count(body, password) != 1 ||
		!strings.Contains(body, "\r\n\r\n"+password+"\r\n\r\n") ||
		!strings.Contains(body, "24 小时") || !strings.Contains(body, "仅可使用一次") ||
		!strings.Contains(body, "必须设置新密码") {
		t.Error("incorrect reset password mail")
	}
	for _, bad := range []string{"", "123456", password + "\r\n"} {
		if _, _, err := message("admin_reset", bad); err == nil {
			t.Error("invalid temporary password accepted")
		}
	}
}
