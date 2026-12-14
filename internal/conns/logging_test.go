package conns

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	awsconnect "github.com/aws/aws-sdk-go-v2/service/connect"
	"github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	"github.com/aws/smithy-go"
	providerlogging "github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-log/tflogtest"
)

func TestConnectAttemptLoggingRecordsRetriesAndPropagatesCaller(t *testing.T) {
	const (
		instanceID = "sensitive-instance-id"
		nextToken  = "sensitive-next-token"
	)

	transport := &scriptedAttemptHTTPClient{responses: []attemptHTTPResponse{
		{
			statusCode: http.StatusTooManyRequests,
			errorCode:  "ThrottlingException",
			body:       `{"message":"sensitive-response-detail"}`,
		},
		{
			statusCode: http.StatusOK,
			body:       `{"QueueSummaryList":[],"NextToken":"` + nextToken + `"}`,
		},
	}}
	client := newTestConnectClient(transport, 2)

	var output bytes.Buffer
	ctx := tflogtest.RootLogger(context.Background(), &output)
	var diagnostics diag.Diagnostics
	ctx, finish := providerlogging.Start(ctx, "queuesDataSource.Read", &diagnostics)
	result, err := client.ListQueues(ctx, &awsconnect.ListQueuesInput{InstanceId: aws.String(instanceID)})
	finish()
	if err != nil {
		t.Fatalf("unexpected ListQueues error: %v", err)
	}
	if got := aws.ToString(result.NextToken); got != nextToken {
		t.Fatalf("expected mock response token %q, got %q", nextToken, got)
	}
	if transport.attemptCount != 2 {
		t.Fatalf("expected two HTTP attempts, got %d", transport.attemptCount)
	}
	if !strings.Contains(strings.Join(transport.requestPaths, " "), instanceID) {
		t.Fatal("mock transport did not receive the request containing the test instance ID")
	}

	entries := decodeAttemptLogs(t, bytes.NewReader(output.Bytes()))
	attemptEvents := logsWithMessage(entries, "Finished AWS request")
	if len(attemptEvents) != 2 {
		t.Fatalf("expected two finished attempt log events, got %d", len(attemptEvents))
	}
	assertAttemptLog(t, attemptEvents[0], "Connect", "ListQueues", 1, "failure", http.StatusTooManyRequests, "queuesDataSource.Read")
	if got := attemptEvents[0]["error_code"]; got != "ThrottlingException" {
		t.Fatalf("expected allowlisted throttling code in first attempt log, got %v", got)
	}
	assertAttemptLog(t, attemptEvents[1], "Connect", "ListQueues", 2, "success", http.StatusOK, "queuesDataSource.Read")
	if got := len(logsWithMessage(entries, "Retrying AWS request")); got != 1 {
		t.Fatalf("expected one retry warning, got %d", got)
	}

	actionEvents := logsWithMessage(entries, "Finished provider action")
	if len(actionEvents) != 1 || actionEvents[0]["outcome"] != "success" {
		t.Fatalf("expected a successful provider action log after retry, got %v events", len(actionEvents))
	}
	if _, ok := actionEvents[0]["last_aws_error_code"]; ok {
		t.Fatal("successful retry retained the earlier failed-attempt summary")
	}
	assertLogExcludes(t, output.String(), instanceID, nextToken, "sensitive-response-detail")
}

func TestDirectoryServiceDataAttemptLoggingRecordsCallerAndStatus(t *testing.T) {
	const (
		directoryID = "d-1234567890"
		groupName   = "sensitive-group-name"
	)
	transport := &scriptedAttemptHTTPClient{responses: []attemptHTTPResponse{{
		statusCode: http.StatusOK,
		body:       `{"DirectoryId":"` + directoryID + `","SAMAccountName":"` + groupName + `"}`,
	}}}
	client := (&Client{awsConfig: testAttemptAWSConfig(transport, 1)}).DirectoryServiceData()

	var output bytes.Buffer
	ctx := tflogtest.RootLogger(context.Background(), &output)
	var diagnostics diag.Diagnostics
	ctx, finish := providerlogging.Start(ctx, "groupMemberResource.Read", &diagnostics)
	result, err := client.DescribeGroup(ctx, &directoryservicedata.DescribeGroupInput{
		DirectoryId:    aws.String(directoryID),
		SAMAccountName: aws.String(groupName),
	})
	finish()
	if err != nil {
		t.Fatalf("unexpected DescribeGroup error: %v", err)
	}
	if got := aws.ToString(result.DirectoryId); got != directoryID {
		t.Fatalf("expected mock response directory ID %q, got %q", directoryID, got)
	}
	if transport.attemptCount != 1 {
		t.Fatalf("expected one HTTP attempt, got %d", transport.attemptCount)
	}

	entries := decodeAttemptLogs(t, bytes.NewReader(output.Bytes()))
	attemptEvents := logsWithMessage(entries, "Finished AWS request")
	if len(attemptEvents) != 1 {
		t.Fatalf("expected one finished attempt log event, got %d", len(attemptEvents))
	}
	assertAttemptLog(t, attemptEvents[0], "Directory Service Data", "DescribeGroup", 1, "success", http.StatusOK, "groupMemberResource.Read")
	assertLogExcludes(t, output.String(), directoryID, groupName)
}

func TestAttemptLoggingRedactsUnrecognizedAWSCodeAndMessage(t *testing.T) {
	const (
		instanceID = "sensitive-resource-id"
		serverCode = "SensitiveServerErrorCode"
		serverText = "sensitive-server-error-message"
	)
	transport := &scriptedAttemptHTTPClient{responses: []attemptHTTPResponse{{
		statusCode: http.StatusBadRequest,
		errorCode:  serverCode,
		body:       `{"message":"` + serverText + `"}`,
	}}}
	client := newTestConnectClient(transport, 1)

	var output bytes.Buffer
	ctx := tflogtest.RootLogger(context.Background(), &output)
	ctx = tflog.SetField(ctx, "caller", "queuesDataSource.Read")
	_, err := client.ListQueues(ctx, &awsconnect.ListQueuesInput{InstanceId: aws.String(instanceID)})
	if err == nil {
		t.Fatal("expected ListQueues to return the scripted AWS error")
	}
	if transport.attemptCount != 1 {
		t.Fatalf("expected one HTTP attempt, got %d", transport.attemptCount)
	}

	entries := decodeAttemptLogs(t, bytes.NewReader(output.Bytes()))
	attemptEvents := logsWithMessage(entries, "Finished AWS request")
	if len(attemptEvents) != 1 {
		t.Fatalf("expected one finished attempt log event, got %d", len(attemptEvents))
	}
	assertAttemptLog(t, attemptEvents[0], "Connect", "ListQueues", 1, "failure", http.StatusBadRequest, "queuesDataSource.Read")
	if got := attemptEvents[0]["error_code"]; got != "UnknownAPIError" {
		t.Fatalf("expected unknown API errors to use a safe code, got %v", got)
	}
	assertLogExcludes(t, output.String(), instanceID, serverCode, serverText)
}

func TestSafeAWSCode(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "allowlisted API code", err: &smithy.GenericAPIError{Code: "ResourceNotFoundException", Message: "detail"}, want: "ResourceNotFoundException"},
		{name: "unknown API code", err: &smithy.GenericAPIError{Code: "SensitiveServerErrorCode", Message: "detail"}, want: "UnknownAPIError"},
		{name: "canceled", err: context.Canceled, want: "Canceled"},
		{name: "deadline", err: context.DeadlineExceeded, want: "DeadlineExceeded"},
		{name: "transport error", err: errors.New("sensitive transport detail"), want: "RequestError"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := safeAWSCode(test.err); got != test.want {
				t.Fatalf("expected safe code %q, got %q", test.want, got)
			}
		})
	}
}

func newTestConnectClient(transport *scriptedAttemptHTTPClient, maxAttempts int) *awsconnect.Client {
	return (&Client{
		awsConfig:        testAttemptAWSConfig(transport, maxAttempts),
		connectScheduler: newConnectSchedulerWithOptions(0),
	}).Connect()
}

func testAttemptAWSConfig(transport *scriptedAttemptHTTPClient, maxAttempts int) aws.Config {
	return aws.Config{
		Region:           "us-east-1",
		Credentials:      aws.AnonymousCredentials{},
		HTTPClient:       transport,
		RetryMaxAttempts: maxAttempts,
		Retryer: func() aws.Retryer {
			return retry.NewStandard(func(options *retry.StandardOptions) {
				options.MaxAttempts = maxAttempts
				options.Backoff = retry.BackoffDelayerFunc(func(int, error) (time.Duration, error) {
					return 0, nil
				})
			})
		},
	}
}

type attemptHTTPResponse struct {
	statusCode int
	errorCode  string
	body       string
}

type scriptedAttemptHTTPClient struct {
	responses    []attemptHTTPResponse
	attemptCount int
	requestPaths []string
}

func (c *scriptedAttemptHTTPClient) Do(request *http.Request) (*http.Response, error) {
	c.attemptCount++
	c.requestPaths = append(c.requestPaths, request.URL.Path)

	response := c.responses[min(c.attemptCount-1, len(c.responses)-1)]
	headers := http.Header{
		"Content-Type":     []string{"application/json"},
		"X-Amzn-Requestid": []string{"test-request"},
	}
	if response.errorCode != "" {
		headers.Set("X-Amzn-ErrorType", response.errorCode)
	}

	return &http.Response{
		StatusCode: response.statusCode,
		Header:     headers,
		Body:       io.NopCloser(strings.NewReader(response.body)),
		Request:    request,
	}, nil
}

func decodeAttemptLogs(t *testing.T, output io.Reader) []map[string]interface{} {
	t.Helper()
	entries, err := tflogtest.MultilineJSONDecode(output)
	if err != nil {
		t.Fatalf("failed to decode provider log output: %v", err)
	}
	return entries
}

func logsWithMessage(entries []map[string]interface{}, message string) []map[string]interface{} {
	var matches []map[string]interface{}
	for _, entry := range entries {
		if entry["@message"] == message {
			matches = append(matches, entry)
		}
	}
	return matches
}

func assertAttemptLog(
	t *testing.T,
	entry map[string]interface{},
	service, operation string,
	attempt int,
	outcome string,
	status int,
	caller string,
) {
	t.Helper()
	if entry["service"] != service {
		t.Errorf("expected logged service %q, got %v", service, entry["service"])
	}
	if entry["operation"] != operation {
		t.Errorf("expected logged operation %q, got %v", operation, entry["operation"])
	}
	if entry["attempt"] != float64(attempt) {
		t.Errorf("expected logged attempt %d, got %v", attempt, entry["attempt"])
	}
	if entry["outcome"] != outcome {
		t.Errorf("expected logged outcome %q, got %v", outcome, entry["outcome"])
	}
	if entry["status"] != float64(status) {
		t.Errorf("expected logged HTTP status %d, got %v", status, entry["status"])
	}
	if entry["caller"] != caller {
		t.Errorf("expected propagated caller %q, got %v", caller, entry["caller"])
	}
}

func assertLogExcludes(t *testing.T, output string, values ...string) {
	t.Helper()
	for _, value := range values {
		if strings.Contains(output, value) {
			t.Error("provider attempt logs contained request, response, or error detail")
		}
	}
}
