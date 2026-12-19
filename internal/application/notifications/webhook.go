// Package notifications securely delivers persisted diagnostic alert events.
package notifications

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/repository"
)

const webhookSettingKey = "diagnostic_webhook_url_enc"
const maxAttempts = 5

type Settings interface {
	GetAppSetting(string) (string, error)
	SaveAppSetting(string, string) error
}
type ipResolver interface {
	LookupIP(context.Context, string, string) ([]net.IP, error)
}
type Service struct {
	settings      Settings
	records       repository.NotificationRepository
	resolver      ipResolver
	clientTimeout time.Duration
	sendFunc      func(context.Context, string, any) error
	wg            sync.WaitGroup
}
type webhookPayload struct {
	Event             string    `json:"event"`
	EventID           int64     `json:"event_id"`
	ClusterID         int64     `json:"cluster_id"`
	Rule              string    `json:"rule"`
	Entity            string    `json:"entity,omitempty"`
	Severity          string    `json:"severity"`
	Title             string    `json:"title"`
	Summary           string    `json:"summary"`
	Recommendation    string    `json:"recommended_verification,omitempty"`
	DataQualityStatus string    `json:"data_quality_status"`
	WindowStart       time.Time `json:"window_start"`
	WindowEnd         time.Time `json:"window_end"`
	OccurredAt        time.Time `json:"occurred_at"`
}

func New(settings Settings, records repository.NotificationRepository) *Service {
	return &Service{settings: settings, records: records, resolver: net.DefaultResolver, clientTimeout: 8 * time.Second}
}
func (s *Service) encryptionKey() ([]byte, error) {
	raw := os.Getenv("INSPECTOR_WEBHOOK_ENCRYPTION_KEY")
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("INSPECTOR_WEBHOOK_ENCRYPTION_KEY must be set before configuring a webhook")
	}
	if len([]byte(raw)) < 32 {
		return nil, errors.New("INSPECTOR_WEBHOOK_ENCRYPTION_KEY must contain at least 32 bytes")
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:], nil
}
func encrypt(key []byte, plain string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}
func decrypt(key []byte, encoded string) (string, error) {
	raw, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid encrypted webhook setting")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("cannot decrypt webhook setting; check encryption key")
	}
	return string(plain), nil
}
func (s *Service) Configure(ctx context.Context, endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	if len(endpoint) > 2048 {
		return errors.New("webhook URL exceeds 2048 bytes")
	}
	if endpoint == "" {
		return s.settings.SaveAppSetting(webhookSettingKey, "")
	}
	key, err := s.encryptionKey()
	if err != nil {
		return err
	}
	if _, err = s.resolvePublicEndpoint(ctx, endpoint); err != nil {
		return err
	}
	encrypted, err := encrypt(key, endpoint)
	if err != nil {
		return err
	}
	return s.settings.SaveAppSetting(webhookSettingKey, encrypted)
}
func (s *Service) Configured() (bool, error) {
	v, err := s.settings.GetAppSetting(webhookSettingKey)
	if err != nil || v == "" {
		return false, err
	}
	if _, err = s.endpoint(); err != nil {
		return false, err
	}
	return true, nil
}
func (s *Service) endpoint() (string, error) {
	v, err := s.settings.GetAppSetting(webhookSettingKey)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", errors.New("webhook is not configured")
	}
	key, err := s.encryptionKey()
	if err != nil {
		return "", err
	}
	return decrypt(key, v)
}
func blockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, raw := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "2001::/23", "2001:db8::/32", "2002::/16", "64:ff9b::/96", "64:ff9b:1::/48"} {
		p, _ := netip.ParsePrefix(raw)
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Service) resolvePublicEndpoint(ctx context.Context, raw string) ([]net.IP, error) {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return nil, errors.New("webhook URL is invalid")
	}
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("webhook must use HTTPS and must not contain userinfo or a fragment")
	}
	if port := u.Port(); port != "" && port != "443" {
		return nil, errors.New("webhook must use HTTPS port 443")
	}
	host := u.Hostname()
	for _, r := range host {
		if r > 127 {
			return nil, errors.New("webhook hostname must use an ASCII DNS name")
		}
	}
	if net.ParseIP(host) != nil {
		return nil, errors.New("webhook hostname must be a DNS name, not an IP address")
	}
	ips, err := s.resolver.LookupIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("webhook hostname could not be resolved")
	}
	if len(ips) > 16 {
		return nil, errors.New("webhook hostname returned too many addresses")
	}
	for _, ip := range ips {
		if blockedIP(ip) {
			return nil, errors.New("webhook hostname resolves to a non-public address")
		}
	}
	return ips, nil
}
func (s *Service) send(ctx context.Context, endpoint string, payload any) error {
	ips, err := s.resolvePublicEndpoint(ctx, endpoint)
	if err != nil {
		return err
	}
	u, _ := url.Parse(endpoint)
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "443"
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return errors.New("cannot encode webhook payload")
	}
	if len(raw) > 64*1024 {
		return errors.New("webhook payload exceeds 64 KiB")
	}
	transport := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: false}
	dialer := &net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		var last error
		for _, ip := range ips {
			conn, e := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
			if e == nil {
				return conn, nil
			}
			last = e
		}
		if last == nil {
			last = errors.New("no usable webhook address")
		}
		return nil, last
	}
	client := &http.Client{Transport: transport, Timeout: s.clientTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return errors.New("cannot create webhook request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ESInspector-Webhook/1.0")
	if event, ok := payload.(webhookPayload); ok && event.EventID > 0 {
		req.Header.Set("Idempotency-Key", fmt.Sprintf("esinspector-%d", event.EventID))
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("webhook request failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %s", strconv.Itoa(resp.StatusCode))
	}
	return nil
}

func (s *Service) Test(ctx context.Context) error {
	endpoint, err := s.endpoint()
	if err != nil {
		return err
	}
	body := map[string]any{"event": "test", "source": "esinspector", "message": "ESInspector webhook test notification", "sent_at": time.Now().UTC()}
	if s.sendFunc != nil {
		return s.sendFunc(ctx, endpoint, body)
	}
	return s.send(ctx, endpoint, body)
}
func (s *Service) Start(ctx context.Context) {
	if s.records == nil {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		s.deliverDue(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.deliverDue(ctx)
			}
		}
	}()
}
func (s *Service) Wait() { s.wg.Wait() }
func (s *Service) deliverDue(ctx context.Context) {
	rows, err := s.records.ListDueNotificationDeliveries(time.Now().UTC(), 20)
	if err != nil {
		return
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		endpoint, err := s.endpoint()
		if err != nil {
			return
		}
		row.Status = "sending"
		row.Attempts++
		row.NextAttemptAt = time.Now().UTC().Add(2 * time.Minute)
		if s.records.UpdateNotificationDelivery(row) != nil {
			continue
		}
		body := webhookPayload{Event: row.Transition, EventID: row.EventID, ClusterID: row.ClusterID, Rule: strings.SplitN(row.DedupeKey, ":", 2)[0], Entity: row.EntityID, Severity: string(row.Severity), Title: row.Title, Summary: row.Summary, Recommendation: row.Recommendation, DataQualityStatus: row.DataQualityStatus, WindowStart: row.WindowStart, WindowEnd: row.WindowEnd, OccurredAt: row.CreatedAt}
		sendCtx, cancel := context.WithTimeout(ctx, s.clientTimeout+2*time.Second)
		var sendErr error
		if s.sendFunc != nil {
			sendErr = s.sendFunc(sendCtx, endpoint, body)
		} else {
			sendErr = s.send(sendCtx, endpoint, body)
		}
		cancel()
		now := time.Now().UTC()
		row.UpdatedAt = now
		if sendErr == nil {
			row.Status = "sent"
			row.LastError = ""
		} else {
			row.LastError = sendErr.Error()
			if row.Attempts >= maxAttempts {
				row.Status = "failed"
			} else {
				row.Status = "retry"
				delay := time.Duration(1<<uint(row.Attempts-1)) * 30 * time.Second
				if delay > 15*time.Minute {
					delay = 15 * time.Minute
				}
				row.NextAttemptAt = now.Add(delay)
			}
		}
		_ = s.records.UpdateNotificationDelivery(row)
	}
}
func (s *Service) History(clusterID int64, limit int) ([]domain.NotificationDelivery, error) {
	return s.records.ListNotificationDeliveries(clusterID, limit)
}
