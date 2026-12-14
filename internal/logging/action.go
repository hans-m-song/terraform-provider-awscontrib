// Package logging attaches provider action context to Terraform logs.
package logging

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type attemptKey struct{}

type attemptFailure struct {
	operation string
	code      string
}

// RecordAttempt retains only the latest completed attempt for a failed action.
// A successful retry clears the earlier failure. Never pass raw error text.
func RecordAttempt(ctx context.Context, operation, code string) {
	last, ok := ctx.Value(attemptKey{}).(*atomic.Pointer[attemptFailure])
	if !ok {
		return
	}
	if code == "" {
		last.Store(nil)
		return
	}
	last.Store(&attemptFailure{operation: operation, code: code})
}

// Start binds caller to the Framework context passed through to AWS. Defer the
// returned function so early returns include the final diagnostic counts.
func Start(ctx context.Context, caller string, diagnostics *diag.Diagnostics) (context.Context, func()) {
	ctx = tflog.SetField(ctx, "caller", caller)
	var last atomic.Pointer[attemptFailure]
	ctx = context.WithValue(ctx, attemptKey{}, &last)
	started := time.Now()
	tflog.Debug(ctx, "Starting provider action")
	return ctx, func() {
		fields := map[string]any{
			"duration_ms":   time.Since(started).Milliseconds(),
			"error_count":   diagnostics.ErrorsCount(),
			"warning_count": diagnostics.WarningsCount(),
		}
		switch {
		case diagnostics.HasError():
			fields["outcome"] = "failure"
			if failure := last.Load(); failure != nil {
				fields["last_aws_operation"] = failure.operation
				fields["last_aws_error_code"] = failure.code
			}
			tflog.Error(ctx, "Provider action failed", fields)
		case diagnostics.WarningsCount() > 0:
			fields["outcome"] = "warning"
			tflog.Warn(ctx, "Provider action completed with warnings", fields)
		default:
			fields["outcome"] = "success"
		}
		if !diagnostics.HasError() && strings.HasSuffix(caller, ".ImportState") {
			tflog.Info(ctx, "Prepared resource import state")
		}
		tflog.Debug(ctx, "Finished provider action", fields)
	}
}
