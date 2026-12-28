package unit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/domain"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/system/service"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
)

type captureAudit struct {
	service.Store
	results []bool
	stored  domain.StoredMail
}

func (s *captureAudit) Mail(context.Context) (domain.StoredMail, error) { return s.stored, nil }
func (s *captureAudit) SaveMail(_ context.Context, _ domain.Actor, _, next domain.StoredMail) error {
	s.stored = next
	return nil
}
func (s *captureAudit) TestResult(_ context.Context, _ domain.Actor, ok bool) error {
	s.results = append(s.results, ok)
	return nil
}

type unavailableMailbox struct{ recipients []string }

func (m *unavailableMailbox) Send(_ context.Context, to, _, _ string) error {
	m.recipients = append(m.recipients, to)
	return errors.New("test mailbox unavailable")
}

func TestDevelopmentMailNeverFallsBack(t *testing.T) {
	ctx := t.Context()
	capture, err := system.DevelopmentMailpit(nil)
	if err != nil || capture == nil {
		t.Fatal("empty dev.mail must disable mail", err)
	}
	audit := &captureAudit{stored: domain.StoredMail{Revision: 1}}
	s := service.Service{Mailpit: capture, Store: audit, Relay: func(domain.Mail) service.Sender { t.Fatal("real SMTP was selected"); return nil }}
	actor := domain.Actor{ID: "tester"}
	edit := domain.Mail{Host: "saved.invalid", Port: 587, Encryption: "STARTTLS", Sender: "admin@example.invalid"}
	view, err := s.SaveMail(ctx, actor, 1, edit)
	if err != nil || !view.Mailpit || view.Mail != edit || view.Revision != 2 {
		t.Fatal("development must still save settings", err)
	}
	got, err := s.Mail(ctx)
	if err != nil || got != view {
		t.Fatal("settings or delivery mode were lost on reload", err)
	}
	if _, err = s.Sender(ctx); err != domain.Delivery {
		t.Fatal("missing mailbox allowed delivery")
	}
	if err = s.TestMail(ctx, actor, 2, edit); err != domain.Delivery {
		t.Fatal("missing mailbox allowed a test")
	}
	offline := &unavailableMailbox{}
	capture.Sender = offline
	capture.TestRecipient = "test@dsh.test"
	edit.Host = "draft.invalid"
	if err = s.TestMail(ctx, actor, 1, edit); err != domain.Stale {
		t.Fatal("test skipped the revision check")
	}
	if err = s.TestMail(ctx, actor, 2, edit); err != domain.Delivery || len(offline.recipients) != 1 || offline.recipients[0] != capture.TestRecipient || len(audit.results) != 2 || audit.results[1] {
		t.Fatal("test delivery did not fail closed")
	}
	if audit.stored.Host != "saved.invalid" {
		t.Fatal("test persisted draft")
	}
	sender, err := s.Sender(ctx)
	if err != nil || sender != offline {
		t.Fatal("incorrect account sender")
	}
	if err = sender.Send(ctx, "member@example.invalid", "verify_code", "000013"); err == nil || len(offline.recipients) != 2 {
		t.Fatal("delivery did not fail closed")
	}
}

func TestDevelopmentMailInMainConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	input := `server:
  mode: development
dev:
  mail:
    host: 127.0.0.1
    port: 1025
    sender: dsh@example.invalid
    username: test
    password: secret
    certificate: |
      dummy
`
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"ONEPANEL_DSH_CONFIG": path}
	env := func(k string) string { return vars[k] }
	c, err := config.Load(env)
	if err != nil || c.DevMail == nil || c.DevMail.Port != 1025 || c.DevMail.Certificate != "dummy\n" || c.DevMail.Password != "secret" {
		t.Fatal("dev.mail not loaded", err)
	}
	if _, err = system.DevelopmentMailpit(c.DevMail); err == nil {
		t.Fatal("invalid inline certificate accepted")
	}
	vars["ONEPANEL_DSH_DEV_MAIL_PORT"] = "2525"
	vars["ONEPANEL_DSH_DEV_MAIL_PASSWORD"] = "override"
	c, err = config.Load(env)
	if err != nil || c.DevMail == nil || c.DevMail.Port != 2525 || c.DevMail.Password != "override" {
		t.Fatal("development override ignored", err)
	}
	vars["ONEPANEL_DSH_DEV_MAIL_HOST"] = "smtp.example.invalid"
	if _, err = config.Load(env); err == nil || strings.Contains(err.Error(), "override") {
		t.Fatal("invalid SMTP target was not safely rejected")
	}
	vars["ONEPANEL_DSH_MODE"] = "production"
	vars["ONEPANEL_DSH_TLS_CERT"] = "cert"
	vars["ONEPANEL_DSH_TLS_KEY"] = "key"
	vars["ONEPANEL_DSH_DATABASE_URL"] = "postgres://db.invalid/dsh"
	c, err = config.Load(env)
	if err != nil || c.DevMail != nil || c.Development {
		t.Fatal("production should ignore dev.mail", err)
	}
}
