package logging

import (
	"context"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Page records the unfiltered size without retaining a continuation token.
func Page(ctx context.Context, operation string, page, count int, hasNext bool) {
	tflog.Trace(ctx, "Received AWS result page", map[string]any{
		"operation":     operation,
		"page":          page,
		"result_count":  count,
		"has_next_page": hasNext,
	})
}

// ExactLookup summarizes matches without exposing the lookup key.
func ExactLookup(ctx context.Context, operation string, count int) {
	decision := "found"
	if count == 0 {
		decision = "not_found"
	} else if count > 1 {
		decision = "ambiguous"
	}
	tflog.Debug(ctx, "Evaluated exact matches", map[string]any{
		"operation":       operation,
		"result_count":    count,
		"lookup_decision": decision,
	})
}
