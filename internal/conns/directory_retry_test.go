package conns

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	"github.com/aws/aws-sdk-go-v2/service/directoryservicedata/types"
)

const testDirectoryID = "d-1234567890"

func TestDirectoryServiceDataRetryAttempts(t *testing.T) {
	tests := []struct {
		name               string
		configuredAttempts int
		throttledResponses int
		wantAttempts       int
		wantError          bool
	}{
		{
			name:               "raises configured one attempt to six and succeeds",
			configuredAttempts: 1,
			throttledResponses: 5,
			wantAttempts:       6,
		},
		{
			name:               "stops after six total attempts when configured with one",
			configuredAttempts: 1,
			throttledResponses: 6,
			wantAttempts:       6,
			wantError:          true,
		},
		{
			name:               "honors a higher configured attempt limit",
			configuredAttempts: 8,
			throttledResponses: 7,
			wantAttempts:       8,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			httpClient := &scriptedDirectoryServiceDataHTTPClient{
				throttledResponses: test.throttledResponses,
			}
			client := newTestDirectoryServiceDataClient(httpClient, test.configuredAttempts)

			output, err := client.DescribeGroup(context.Background(), &directoryservicedata.DescribeGroupInput{
				DirectoryId:    aws.String(testDirectoryID),
				SAMAccountName: aws.String("example-group"),
			})

			if test.wantError {
				if err == nil {
					t.Fatal("expected the SDK to return the final throttling error")
				}
				var maxAttemptsError *retry.MaxAttemptsError
				if !errors.As(err, &maxAttemptsError) {
					t.Fatalf("expected the SDK maximum-attempts error, got %T: %v", err, err)
				}
				if maxAttemptsError.Attempt != test.wantAttempts {
					t.Fatalf("expected the SDK error to report %d attempts, got %d", test.wantAttempts, maxAttemptsError.Attempt)
				}
				var throttlingError *types.ThrottlingException
				if !errors.As(err, &throttlingError) {
					t.Fatalf("expected a modeled throttling error, got %T: %v", err, err)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected DescribeGroup error: %v", err)
				}
				if got := aws.ToString(output.DirectoryId); got != testDirectoryID {
					t.Fatalf("expected response directory ID %q, got %q", testDirectoryID, got)
				}
			}

			if got := httpClient.attemptCount; got != test.wantAttempts {
				t.Fatalf("expected %d HTTP attempts, got %d", test.wantAttempts, got)
			}
			if httpClient.requestShapeError != "" {
				t.Fatalf("unexpected request shape: %s", httpClient.requestShapeError)
			}
		})
	}
}

func newTestDirectoryServiceDataClient(
	httpClient *scriptedDirectoryServiceDataHTTPClient,
	configuredAttempts int,
) *directoryservicedata.Client {
	return (&Client{
		awsConfig: aws.Config{
			Region:           "us-east-1",
			Credentials:      aws.AnonymousCredentials{},
			HTTPClient:       httpClient,
			RetryMaxAttempts: configuredAttempts,
			Retryer: func() aws.Retryer {
				return retry.NewStandard(func(options *retry.StandardOptions) {
					options.MaxAttempts = configuredAttempts
					options.Backoff = retry.BackoffDelayerFunc(func(int, error) (time.Duration, error) {
						return 0, nil
					})
				})
			},
		},
	}).DirectoryServiceData()
}

type scriptedDirectoryServiceDataHTTPClient struct {
	attemptCount       int
	throttledResponses int
	requestShapeError  string
}

func (c *scriptedDirectoryServiceDataHTTPClient) Do(request *http.Request) (*http.Response, error) {
	c.attemptCount++
	if request.Method != http.MethodPost || request.URL.Path != "/Groups/DescribeGroup" {
		c.requestShapeError = "unexpected method or path: " + request.Method + " " + request.URL.Path
	}
	if got := request.URL.Query().Get("DirectoryId"); got != testDirectoryID {
		c.requestShapeError = "unexpected DirectoryId query value: " + got
	}

	if c.attemptCount <= c.throttledResponses {
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header: http.Header{
				"Content-Type":     []string{"application/json"},
				"X-Amzn-Errortype": []string{"ThrottlingException"},
				"X-Amzn-Requestid": []string{"test-request"},
			},
			Body:    io.NopCloser(strings.NewReader(`{"message":"throttled"}`)),
			Request: request,
		}, nil
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":     []string{"application/json"},
			"X-Amzn-Requestid": []string{"test-request"},
		},
		Body:    io.NopCloser(strings.NewReader(`{"DirectoryId":"` + testDirectoryID + `","SAMAccountName":"example-group"}`)),
		Request: request,
	}, nil
}
