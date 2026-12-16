package exportdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eduardolat/pgbackweb/internal/database/dbgen"
	"github.com/eduardolat/pgbackweb/internal/exportdata"
	"github.com/eduardolat/pgbackweb/internal/logger"
	"github.com/eduardolat/pgbackweb/internal/service"
	"github.com/labstack/echo/v4"
)

// downloadExportHandler streams the full configuration export as a JSON
// download. The dashboard group already requires authentication, and the
// response carries no-store headers because the payload is decrypted.
func (h *handlers) downloadExportHandler(c echo.Context) error {
	ctx := c.Request().Context()

	export, err := buildExport(ctx, h.servs)
	if err != nil {
		logger.Error("failed to build data export", logger.KV{"err": err})
		return c.String(http.StatusInternalServerError, "failed to generate export")
	}

	data, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		logger.Error("failed to marshal data export", logger.KV{"err": err})
		return c.String(http.StatusInternalServerError, "failed to generate export")
	}
	data = append(data, '\n')

	filename := exportFilename(time.Now())
	c.Response().Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("Pragma", "no-cache")

	return c.Blob(http.StatusOK, "application/json; charset=utf-8", data)
}

// buildExport assembles every exportable record into the versioned export
// payload defined in schemas/export.vdl. Secrets come back decrypted from
// the get-all queries, on purpose: the file must be importable as-is.
func buildExport(ctx context.Context, servs *service.Service) (exportdata.Export, error) {
	databases, err := servs.DatabasesService.GetAllDatabases(ctx)
	if err != nil {
		return exportdata.Export{}, fmt.Errorf("getting databases: %w", err)
	}

	destinations, err := servs.DestinationsService.GetAllDestinations(ctx)
	if err != nil {
		return exportdata.Export{}, fmt.Errorf("getting destinations: %w", err)
	}

	backups, err := servs.BackupsService.GetAllBackups(ctx)
	if err != nil {
		return exportdata.Export{}, fmt.Errorf("getting backups: %w", err)
	}

	webhooks, err := servs.WebhooksService.GetAllWebhooks(ctx)
	if err != nil {
		return exportdata.Export{}, fmt.Errorf("getting webhooks: %w", err)
	}

	export := exportdata.Export{
		Format:       exportdata.ExportFormat,
		Version:      exportdata.ExportVersion,
		ExportedAt:   time.Now().UTC(),
		Databases:    make([]exportdata.ExportDatabase, 0, len(databases)),
		Destinations: make([]exportdata.ExportDestination, 0, len(destinations)),
		Backups:      make([]exportdata.ExportBackup, 0, len(backups)),
		Webhooks:     make([]exportdata.ExportWebhook, 0, len(webhooks)),
	}

	for _, row := range databases {
		export.Databases = append(export.Databases, databaseToExport(row))
	}
	for _, row := range destinations {
		export.Destinations = append(export.Destinations, destinationToExport(row))
	}
	for _, row := range backups {
		export.Backups = append(export.Backups, backupToExport(row))
	}
	for _, row := range webhooks {
		export.Webhooks = append(export.Webhooks, webhookToExport(row))
	}

	return export, nil
}

func databaseToExport(row dbgen.DatabasesServiceGetAllDatabasesRow) exportdata.ExportDatabase {
	export := exportdata.ExportDatabase{
		Id:               row.ID.String(),
		Name:             row.Name,
		ConnectionString: row.DecryptedConnectionString,
		// The pg_version CHECK constraint only allows numeric majors,
		// so a parse failure can only produce an invalid enum that
		// fails loudly at marshal time.
		PgVersion: pgVersionToExport(row.PgVersion),
		CreatedAt: row.CreatedAt,
	}
	if row.UpdatedAt.Valid {
		export.UpdatedAt = exportdata.Ptr(row.UpdatedAt.Time)
	}
	return export
}

func pgVersionToExport(version string) exportdata.ExportPgVersion {
	n, _ := strconv.Atoi(version)
	return exportdata.ExportPgVersion(n)
}

func destinationToExport(row dbgen.DestinationsServiceGetAllDestinationsRow) exportdata.ExportDestination {
	export := exportdata.ExportDestination{
		Id:         row.ID.String(),
		Name:       row.Name,
		BucketName: row.BucketName,
		AccessKey:  row.DecryptedAccessKey,
		SecretKey:  row.DecryptedSecretKey,
		Region:     row.Region,
		Endpoint:   row.Endpoint,
		CreatedAt:  row.CreatedAt,
	}
	if row.UpdatedAt.Valid {
		export.UpdatedAt = exportdata.Ptr(row.UpdatedAt.Time)
	}
	return export
}

func backupToExport(row dbgen.Backup) exportdata.ExportBackup {
	export := exportdata.ExportBackup{
		Id:             row.ID.String(),
		Name:           row.Name,
		DatabaseId:     row.DatabaseID.String(),
		IsLocal:        row.IsLocal,
		CronExpression: row.CronExpression,
		TimeZone:       row.TimeZone,
		IsActive:       row.IsActive,
		DestDir:        row.DestDir,
		RetentionDays:  int64(row.RetentionDays),
		OptDataOnly:    row.OptDataOnly,
		OptSchemaOnly:  row.OptSchemaOnly,
		OptClean:       row.OptClean,
		OptIfExists:    row.OptIfExists,
		OptCreate:      row.OptCreate,
		OptNoComments:  row.OptNoComments,
		CreatedAt:      row.CreatedAt,
	}
	if row.UpdatedAt.Valid {
		export.UpdatedAt = exportdata.Ptr(row.UpdatedAt.Time)
	}
	if row.DestinationID.Valid {
		destinationID := row.DestinationID.UUID.String()
		export.DestinationId = &destinationID
	}
	return export
}

func webhookToExport(row dbgen.Webhook) exportdata.ExportWebhook {
	targetIDs := make([]string, 0, len(row.TargetIds))
	for _, id := range row.TargetIds {
		targetIDs = append(targetIDs, id.String())
	}

	export := exportdata.ExportWebhook{
		Id:        row.ID.String(),
		Name:      row.Name,
		IsActive:  row.IsActive,
		EventType: exportdata.ExportWebhookEventType(row.EventType),
		TargetIds: targetIDs,
		Url:       row.Url,
		Method:    exportdata.ExportWebhookMethod(row.Method),
		CreatedAt: row.CreatedAt,
	}
	if row.UpdatedAt.Valid {
		export.UpdatedAt = exportdata.Ptr(row.UpdatedAt.Time)
	}
	if row.Headers.Valid {
		export.Headers = &row.Headers.String
	}
	if row.Body.Valid {
		export.Body = &row.Body.String
	}
	return export
}

// exportFilename names the download with an RFC 3339 timestamp. Colons are
// replaced because they are invalid in filenames on some platforms.
func exportFilename(t time.Time) string {
	stamp := strings.ReplaceAll(t.UTC().Format(time.RFC3339), ":", "-")
	return fmt.Sprintf("pgbackweb-export-%s.json", stamp)
}
