package exportdata

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eduardolat/pgbackweb/internal/database/dbgen"
	"github.com/eduardolat/pgbackweb/internal/exportdata"
	"github.com/google/uuid"
)

func TestExportFilename(t *testing.T) {
	got := exportFilename(time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC))
	want := "pgbackweb-export-2026-01-02T15-04-05Z.json"
	if got != want {
		t.Fatalf("exportFilename() = %q, want %q", got, want)
	}
}

func TestBuildExportPayloadMarshalsStrict(t *testing.T) {
	databaseID := uuid.New()
	destinationID := uuid.New()

	export := exportdata.Export{
		Format:     exportdata.ExportFormat,
		Version:    exportdata.ExportVersion,
		ExportedAt: time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC),
		Databases: []exportdata.ExportDatabase{
			databaseToExport(dbgen.DatabasesServiceGetAllDatabasesRow{
				ID:                        databaseID,
				Name:                      "main",
				PgVersion:                 "17",
				DecryptedConnectionString: "postgresql://u:p@h:5432/db",
				CreatedAt:                 time.Date(2025, 5, 4, 3, 2, 1, 0, time.UTC),
			}),
		},
		Destinations: []exportdata.ExportDestination{
			destinationToExport(dbgen.DestinationsServiceGetAllDestinationsRow{
				ID:                 destinationID,
				Name:               "s3",
				BucketName:         "backups",
				Region:             "us-east-1",
				Endpoint:           "https://s3.example.com",
				DecryptedAccessKey: "AKIAEXAMPLE",
				DecryptedSecretKey: "secret",
			}),
		},
		Backups: []exportdata.ExportBackup{
			backupToExport(dbgen.Backup{
				ID:             uuid.New(),
				DatabaseID:     databaseID,
				DestinationID:  uuid.NullUUID{UUID: destinationID, Valid: true},
				Name:           "nightly",
				CronExpression: "0 0 * * *",
				TimeZone:       "UTC",
				DestDir:        "daily",
			}),
			backupToExport(dbgen.Backup{
				ID:             uuid.New(),
				DatabaseID:     databaseID,
				Name:           "local",
				CronExpression: "0 1 * * *",
				TimeZone:       "UTC",
				IsLocal:        true,
			}),
		},
		Webhooks: []exportdata.ExportWebhook{
			webhookToExport(dbgen.Webhook{
				ID:        uuid.New(),
				Name:      "hook",
				EventType: "execution_failed",
				TargetIds: []uuid.UUID{databaseID},
				Url:       "https://example.com/hook",
				Method:    "POST",
				CreatedAt: time.Date(2025, 6, 7, 8, 9, 10, 0, time.UTC),
				UpdatedAt: sql.NullTime{Time: time.Date(2025, 7, 8, 9, 10, 11, 0, time.UTC), Valid: true},
				Headers:   sql.NullString{String: `{"X-Token":"t"}`, Valid: true},
			}),
		},
	}

	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("marshal export: %v", err)
	}
	if !strings.Contains(string(data), "postgresql://u:p@h:5432/db") {
		t.Fatalf("decrypted connection string missing from export: %s", data)
	}
	if strings.Contains(string(data), "destinationId") && export.Backups[1].DestinationId != nil {
		t.Fatalf("local backup must omit destinationId: %s", data)
	}

	// Strict generated decoder must accept our own payload.
	var decoded exportdata.Export
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("strict unmarshal of generated export: %v", err)
	}
	if decoded.Format != "pgbackweb-export" || decoded.Version != 1 {
		t.Fatalf("unexpected envelope: %+v", decoded)
	}
	if len(decoded.Databases) != 1 || decoded.Databases[0].ConnectionString != "postgresql://u:p@h:5432/db" {
		t.Fatalf("unexpected databases: %+v", decoded.Databases)
	}
	if decoded.Databases[0].PgVersion != exportdata.ExportPgVersionV17 {
		t.Fatalf("unexpected pgVersion: %v", decoded.Databases[0].PgVersion)
	}
	if got := decoded.Webhooks[0].EventType; got != exportdata.ExportWebhookEventTypeExecutionFailed {
		t.Fatalf("unexpected eventType: %v", got)
	}
	if got := decoded.Webhooks[0].Method; got != exportdata.ExportWebhookMethodPost {
		t.Fatalf("unexpected method: %v", got)
	}
	if decoded.Webhooks[0].UpdatedAt == nil {
		t.Fatal("expected updatedAt to be exported when set")
	}
	if decoded.Databases[0].UpdatedAt != nil {
		t.Fatal("expected updatedAt omitted when null in DB")
	}
}
