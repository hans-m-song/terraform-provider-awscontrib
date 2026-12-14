package conns

import (
	"context"
	"errors"
	"net/http"
	"time"

	awsmiddleware "github.com/aws/aws-sdk-go-v2/aws/middleware"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// The SDK builds a fresh stack per operation. Keep the counter on that stack
// so retries share it and concurrent calls on the cached client do not.
func logAWSAttempts(stack *middleware.Stack) error {
	attempt := 0
	return stack.Finalize.Insert(middleware.FinalizeMiddlewareFunc("awscontribLogAttempt", func(
		ctx context.Context, in middleware.FinalizeInput, next middleware.FinalizeHandler,
	) (middleware.FinalizeOutput, middleware.Metadata, error) {
		attempt++
		ctx = tflog.SetField(ctx, "service", middleware.GetServiceID(ctx))
		operation := middleware.GetOperationName(ctx)
		ctx = tflog.SetField(ctx, "operation", operation)
		ctx = tflog.SetField(ctx, "attempt", attempt)
		if attempt > 1 {
			tflog.Warn(ctx, "Retrying AWS request")
		}
		tflog.Trace(ctx, "Sending AWS request")
		started := time.Now()
		out, metadata, err := next.HandleFinalize(ctx, in)
		fields := map[string]any{"duration_ms": time.Since(started).Milliseconds(), "outcome": "success"}
		status := 0
		if response, ok := awsmiddleware.GetRawResponse(metadata).(*smithyhttp.Response); ok && response != nil && response.Response != nil {
			status = response.StatusCode
			fields["status"] = status
		}
		code := ""
		if err != nil {
			fields["outcome"] = "failure"
			code = safeAWSCode(err)
			fields["error_code"] = code
			if status == http.StatusTooManyRequests || code == "ThrottlingException" || code == "TooManyRequestsException" || code == "Throttling" {
				tflog.Warn(ctx, "AWS request throttled", fields)
			} else {
				tflog.Debug(ctx, "AWS attempt failed", fields)
			}
		}
		logging.RecordAttempt(ctx, operation, code)
		tflog.Trace(ctx, "Finished AWS request", fields)
		return out, metadata, err
	}), "Signing", middleware.After)
}

// Generic API errors can contain arbitrary server-supplied codes.
func safeAWSCode(err error) string {
	var apiError smithy.APIError
	if errors.As(err, &apiError) {
		switch code := apiError.ErrorCode(); code {
		case "AccessDenied", "AccessDeniedException", "ConditionalOperationFailedException", "ConflictException",
			"ContactFlowNotPublishedException", "DirectoryUnavailableException",
			"DuplicateResourceException", "ExpiredToken", "ExpiredTokenException", "IdempotencyException", "InternalServerException",
			"InternalServiceException", "InvalidActiveRegionException", "InvalidContactFlowException",
			"InvalidContactFlowModuleException", "InvalidParameterException", "InvalidRequestException",
			"LimitExceededException", "MaximumResultReturnedException", "PropertyValidationException",
			"ResourceConflictException", "ResourceInUseException", "ResourceNotFoundException", "ResourceNotReadyException",
			"ServiceQuotaExceededException", "Throttling", "ThrottlingException", "TooManyRequestsException",
			"UnauthorizedException", "UserNotFoundException", "ValidationException":
			return code
		}
		return "UnknownAPIError"
	}
	if errors.Is(err, context.Canceled) {
		return "Canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "DeadlineExceeded"
	}
	return "RequestError"
}
