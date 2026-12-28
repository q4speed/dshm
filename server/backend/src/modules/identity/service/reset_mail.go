package service

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Receipts are short-lived and scoped to the issuing administrator.
// Never retain the address or the password for status queries.
type resetDeliveries struct {
	mu       sync.Mutex
	active   int
	receipts map[string]*resetReceipt
}

type resetReceipt struct {
	operatorID, accountID, status string
}

// The reset transaction has committed. Delivery is best effort and independent
// of both the HTTP request and the lifetime of the password dialog.
func (s *Service) sendResetPassword(operatorID, accountID, email, password string) string {
	id := uuid.NewString()
	d := &s.resetMail
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.receipts == nil {
		d.receipts = make(map[string]*resetReceipt)
	}
	r := &resetReceipt{operatorID: operatorID, accountID: accountID, status: "pending"}
	d.receipts[id] = r
	time.AfterFunc(time.Minute, func() {
		d.mu.Lock()
		delete(d.receipts, id)
		d.mu.Unlock()
	})

	// Bound simultaneous SMTP connections without queuing plaintext passwords.
	if s.Mail == nil || d.active >= 16 {
		r.status = "failed"
		return id
	}
	d.active++
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		status := "failed"
		sender, err := s.Mail(ctx)
		if err == nil && sender != nil && sender.Send(ctx, email, "admin_reset", password) == nil {
			status = "sent"
		}
		d.mu.Lock()
		r.status = status
		d.active--
		d.mu.Unlock()
	}()
	return id
}

func (s *Service) ResetDelivery(operatorID, accountID, id string) string {
	d := &s.resetMail
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.receipts[id]
	if r == nil || r.operatorID != operatorID || r.accountID != accountID {
		return ""
	}
	return r.status
}
