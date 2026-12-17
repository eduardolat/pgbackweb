package executions

import (
	"context"

	"github.com/eduardolat/pgbackweb/internal/database/dbgen"
)

// autoUpdateDatabasePGVersion preserves connection and backup edits made while dumping.
func (s *Service) autoUpdateDatabasePGVersion(
	ctx context.Context, params dbgen.ExecutionsServiceAutoUpdateDatabasePGVersionParams,
) (bool, error) {
	n, err := s.dbgen.ExecutionsServiceAutoUpdateDatabasePGVersion(ctx, params)
	return n == 1, err
}
