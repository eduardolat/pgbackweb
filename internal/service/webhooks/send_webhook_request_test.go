package webhooks

import (
	"compress/gzip"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eduardolat/pgbackweb/internal/config"
	"github.com/eduardolat/pgbackweb/internal/database/dbgen"
	"github.com/google/uuid"
)

func TestSendWebhookRequestResponseLimit(t *testing.T) {
	for _, tt := range []struct {
		name     string
		body     string
		gzip     bool
		want     string // Stored body when the response is not truncated.
		truncate bool
	}{
		{name: "small", body: `{"ok":true}`, want: `{"ok":true}`},
		{name: "exact limit", body: strings.Repeat("x", maxWebhookResponseBodyBytes), want: strings.Repeat("x", maxWebhookResponseBodyBytes)},
		{name: "invalid UTF-8 and NUL bytes", body: "ok\xff\x00!", want: "ok!"},
		{name: "over limit", body: strings.Repeat("x", maxWebhookResponseBodyBytes+1), truncate: true},
		{name: "UTF-8 boundary", body: strings.Repeat("€", maxWebhookResponseBodyBytes), truncate: true},
		{name: "decompressed limit", body: strings.Repeat("x", 4*maxWebhookResponseBodyBytes), gzip: true, truncate: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestBody, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer test-only" || string(requestBody) != `{"event":"test"}` {
					t.Error("webhook request method, headers or body changed")
				}
				w.Header().Set("X-Webhook-Test", "retained")
				if tt.gzip {
					w.Header().Set("Content-Encoding", "gzip")
				}
				w.WriteHeader(http.StatusAccepted)
				if tt.gzip {
					writer := gzip.NewWriter(w)
					_, _ = io.WriteString(writer, tt.body)
					_ = writer.Close()
				} else {
					_, _ = io.WriteString(w, tt.body)
				}
			}))
			defer server.Close()
			service, record := newRecordingWebhookService(t, "127.0.0.1/32")
			id := uuid.New()
			err := service.SendWebhookRequest(context.Background(), dbgen.Webhook{
				ID: id, Url: server.URL, Method: http.MethodPost,
				Headers: sql.NullString{String: `{"Authorization":"Bearer test-only"}`, Valid: true},
				Body:    sql.NullString{String: `{"event":"test"}`, Valid: true},
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(record.args) != 8 || record.args[0].Value != id.String() || record.args[4].Value != int64(http.StatusAccepted) {
				t.Fatalf("unexpected execution record: %v", record.args)
			}
			if !strings.Contains(record.args[5].Value.(string), "retained") {
				t.Fatal("response headers were not recorded")
			}
			body := record.args[6].Value.(string)
			if len(body) > maxWebhookResponseBodyBytes || !utf8.ValidString(body) || strings.Contains(body, "\x00") {
				t.Fatal("stored response must be bounded, valid UTF-8 and free of NUL bytes")
			}
			if tt.truncate {
				if !strings.HasSuffix(body, webhookTruncationNotice) || !strings.HasPrefix(tt.body, strings.TrimSuffix(body, webhookTruncationNotice)) {
					t.Fatal("truncated response must retain its prefix and include a notice")
				}
			} else if body != tt.want {
				t.Fatalf("stored body = %q, want %q", body, tt.want)
			}
		})
	}
}

func TestSendWebhookRequestStopsReadingAtLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", maxWebhookResponseBodyBytes+1))
		w.(http.Flusher).Flush()
		// Never send EOF. The client must stop reading and close the response itself.
		<-r.Context().Done()
	}))
	defer server.Close()
	service, record := newRecordingWebhookService(t, "127.0.0.1/32")
	service.client.Timeout = 2 * time.Second
	if err := service.SendWebhookRequest(context.Background(), dbgen.Webhook{Url: server.URL, Method: http.MethodGet}); err != nil {
		t.Fatalf("delivery must finish without waiting for EOF: %v", err)
	}
	if !strings.HasSuffix(record.args[6].Value.(string), webhookTruncationNotice) {
		t.Fatal("streamed response must include the truncation notice")
	}
}

func TestSendWebhookRequestRejectsInternalDestination(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	for _, cidrs := range [][]string{nil, {"127.0.0.1/32", "not-an-ip"}} {
		service, record := newRecordingWebhookService(t, cidrs...)
		err := service.SendWebhookRequest(context.Background(), dbgen.Webhook{Url: server.URL, Method: http.MethodGet})
		if err == nil || !strings.Contains(err.Error(), "is not allowed") || !strings.Contains(err.Error(), "PBW_WEBHOOK_ALLOWED_CIDRS") {
			t.Fatalf("allowlist %v: expected rejection explaining how to allow it, got %v", cidrs, err)
		}
		if hits.Load() != 0 || len(record.args) != 0 {
			t.Fatalf("allowlist %v: blocked webhook must not contact the destination or record a response", cidrs)
		}
	}
}

func TestSendWebhookRequestReadFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "incomplete")
	}))
	defer server.Close()
	service, record := newRecordingWebhookService(t, "127.0.0.1/32")
	err := service.SendWebhookRequest(context.Background(), dbgen.Webhook{Url: server.URL, Method: http.MethodGet})
	if !errors.Is(err, io.ErrUnexpectedEOF) || len(record.args) != 0 {
		t.Fatalf("expected read failure without persistence, got %v", err)
	}
}

func newRecordingWebhookService(t *testing.T, cidrs ...string) (*Service, *webhookRecorder) {
	t.Helper()
	record := &webhookRecorder{}
	db := sql.OpenDB(record)
	service := New(config.Env{PBW_WEBHOOK_ALLOWED_CIDRS: cidrs}, dbgen.New(db))
	t.Cleanup(func() {
		service.client.CloseIdleConnections()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return service, record
}

// webhookRecorder captures SQL arguments without an external database.
type webhookRecorder struct {
	args []driver.NamedValue
}

func (r *webhookRecorder) Connect(context.Context) (driver.Conn, error) { return r, nil }
func (r *webhookRecorder) Driver() driver.Driver                        { return r }
func (r *webhookRecorder) Open(string) (driver.Conn, error)             { return r, nil }
func (r *webhookRecorder) Close() error                                 { return nil }
func (r *webhookRecorder) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}
func (r *webhookRecorder) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepared statement")
}
func (r *webhookRecorder) QueryContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Rows, error) {
	r.args = append([]driver.NamedValue(nil), args...)
	values := []driver.Value{uuid.NewString()}
	for _, arg := range args {
		values = append(values, arg.Value)
	}
	values = append(values, time.Now())
	return &webhookRecordRow{values: values}, nil
}

type webhookRecordRow struct {
	values []driver.Value
}

func (r *webhookRecordRow) Columns() []string {
	return []string{"id", "webhook_id", "req_method", "req_headers", "req_body", "res_status", "res_headers", "res_body", "res_duration", "created_at"}
}
func (r *webhookRecordRow) Close() error { return nil }
func (r *webhookRecordRow) Next(dest []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dest, r.values)
	r.values = nil
	return nil
}
