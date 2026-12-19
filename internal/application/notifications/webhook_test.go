package notifications

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

func TestWebhookEncryptionRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	plain := "https://hooks.example.com/services/secret-token"
	encrypted, err := encrypt(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == plain {
		t.Fatal("webhook URL was not encrypted")
	}
	got, err := decrypt(key, encrypted)
	if err != nil || got != plain {
		t.Fatalf("decrypt=%q err=%v", got, err)
	}
	if _, err = decrypt(make([]byte, 32), encrypted); err == nil {
		t.Fatal("wrong encryption key accepted")
	}
}
func TestWebhookRejectsNonPublicAddresses(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.1.1", "100.64.0.1", "::1", "fc00::1", "fe80::1", "2001:db8::1"} {
		if !blockedIP(net.ParseIP(raw)) {
			t.Errorf("address %s was not blocked", raw)
		}
	}
	if blockedIP(net.ParseIP("1.1.1.1")) {
		t.Fatal("public address blocked")
	}
}
func TestWebhookURLRequiresHTTPSDNSAndDefaultPort(t *testing.T) {
	s := New(nil, nil)
	for _, raw := range []string{"http://hooks.example.com/x", "https://127.0.0.1/hook", "https://user:pass@hooks.example.com/hook", "https://hooks.example.com:8443/hook", "https://hooks.example.com/hook#fragment", "not a url"} {
		if _, err := s.resolvePublicEndpoint(t.Context(), raw); err == nil {
			t.Errorf("unsafe URL accepted: %s", raw)
		}
	}
}

type memorySettings map[string]string

func (m memorySettings) GetAppSetting(key string) (string, error) { return m[key], nil }
func (m memorySettings) SaveAppSetting(key, value string) error   { m[key] = value; return nil }

type memoryDeliveries struct{ rows []domain.NotificationDelivery }

func (m *memoryDeliveries) ListDueNotificationDeliveries(now time.Time, limit int) ([]domain.NotificationDelivery, error) {
	out := []domain.NotificationDelivery{}
	for _, r := range m.rows {
		if (r.Status == "queued" || r.Status == "retry" || r.Status == "sending") && !r.NextAttemptAt.After(now) {
			out = append(out, r)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memoryDeliveries) UpdateNotificationDelivery(v domain.NotificationDelivery) error {
	for i := range m.rows {
		if m.rows[i].ID == v.ID {
			m.rows[i] = v
			return nil
		}
	}
	return nil
}
func (m *memoryDeliveries) ListNotificationDeliveries(int64, int) ([]domain.NotificationDelivery, error) {
	return m.rows, nil
}
func TestDeliveryRetriesThenRecordsSuccess(t *testing.T) {
	t.Setenv("INSPECTOR_WEBHOOK_ENCRYPTION_KEY", "stable-test-key-0123456789abcdef")
	key, err := New(nil, nil).encryptionKey()
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := encrypt(key, "https://hooks.example.com/path/token")
	if err != nil {
		t.Fatal(err)
	}
	settings := memorySettings{webhookSettingKey: encrypted}
	records := &memoryDeliveries{rows: []domain.NotificationDelivery{{ID: 7, EventID: 3, ClusterID: 2, DedupeKey: "HEAP:node-a", Transition: "firing", Summary: "heap high", Severity: domain.DiagnosticWarning, Title: "Heap pressure", EntityID: "node-a", Recommendation: "Check heap and GC", DataQualityStatus: "complete", WindowStart: time.Now().Add(-time.Minute), WindowEnd: time.Now(), Status: "queued", NextAttemptAt: time.Now().Add(-time.Second), CreatedAt: time.Now().UTC()}}}
	service := New(settings, records)
	calls := 0
	service.sendFunc = func(_ context.Context, _ string, body any) error {
		calls++
		if calls == 1 {
			p, ok := body.(webhookPayload)
			if !ok || p.EventID != 3 || p.Severity != "warning" || p.Entity != "node-a" || p.Recommendation != "Check heap and GC" || p.DataQualityStatus != "complete" || p.WindowStart.IsZero() || p.WindowEnd.IsZero() {
				t.Fatalf("webhook payload missing alert context: %+v", body)
			}
			return errors.New("simulated delivery failure")
		}
		return nil
	}
	service.deliverDue(context.Background())
	if records.rows[0].Status != "retry" || records.rows[0].Attempts != 1 || records.rows[0].LastError == "" {
		t.Fatalf("first delivery did not schedule retry: %+v", records.rows[0])
	}
	records.rows[0].NextAttemptAt = time.Now().Add(-time.Second)
	service.deliverDue(context.Background())
	if records.rows[0].Status != "sent" || records.rows[0].Attempts != 2 || records.rows[0].LastError != "" {
		t.Fatalf("successful retry not recorded: %+v", records.rows[0])
	}
	if calls != 2 {
		t.Fatalf("send calls=%d", calls)
	}
}

type fixedResolver []net.IP

func (r fixedResolver) LookupIP(context.Context, string, string) ([]net.IP, error) {
	return []net.IP(r), nil
}
func TestWebhookDNSResolutionRejectsPrivateAndMixedAnswers(t *testing.T) {
	for _, answers := range [][]net.IP{{net.ParseIP("10.0.0.5")}, {net.ParseIP("1.1.1.1"), net.ParseIP("192.168.1.8")}, {net.ParseIP("::ffff:127.0.0.1")}} {
		service := New(nil, nil)
		service.resolver = fixedResolver(answers)
		if _, err := service.resolvePublicEndpoint(context.Background(), "https://hooks.example.com/webhook"); err == nil {
			t.Fatalf("unsafe DNS answers accepted: %v", answers)
		}
	}
	service := New(nil, nil)
	service.resolver = fixedResolver([]net.IP{net.ParseIP("1.1.1.1"), net.ParseIP("8.8.8.8")})
	ips, err := service.resolvePublicEndpoint(context.Background(), "https://hooks.example.com/webhook?token=secret")
	if err != nil || len(ips) != 2 {
		t.Fatalf("public DNS answers rejected: %v err=%v", ips, err)
	}
}

func TestWebhookEncryptionKeyRequires32Bytes(t *testing.T) {
	t.Setenv("INSPECTOR_WEBHOOK_ENCRYPTION_KEY", "too-short")
	if _, err := New(nil, nil).encryptionKey(); err == nil {
		t.Fatal("short encryption key accepted")
	}
}

func TestTestNotificationUsesConfiguredEndpoint(t *testing.T) {
	t.Setenv("INSPECTOR_WEBHOOK_ENCRYPTION_KEY", "stable-test-key-0123456789abcdef")
	key, err := New(nil, nil).encryptionKey()
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := encrypt(key, "https://hooks.example.com/path/token")
	if err != nil {
		t.Fatal(err)
	}
	service := New(memorySettings{webhookSettingKey: encrypted}, nil)
	called := false
	service.sendFunc = func(_ context.Context, endpoint string, body any) error {
		called = true
		if endpoint != "https://hooks.example.com/path/token" {
			t.Fatal("wrong endpoint")
		}
		data, ok := body.(map[string]any)
		if !ok || data["event"] != "test" {
			t.Fatalf("unexpected test payload: %#v", body)
		}
		return nil
	}
	if err = service.Test(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("test notification was not sent")
	}
}
