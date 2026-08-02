package appservice

import (
	"context"

	"github.com/seanbao/netpilot/internal/redaction"
)

func (s *Service) RedactText(ctx context.Context, input string) string {
	_ = ctx
	return redaction.String(input)
}
