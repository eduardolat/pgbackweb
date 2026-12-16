package webhooks

import (
	"context"

	"github.com/eduardolat/pgbackweb/internal/database/dbgen"
)

// GetAllWebhooks returns every webhook, for data export.
func (s *Service) GetAllWebhooks(
	ctx context.Context,
) ([]dbgen.Webhook, error) {
	return s.dbgen.WebhooksServiceGetAllWebhooks(ctx)
}
