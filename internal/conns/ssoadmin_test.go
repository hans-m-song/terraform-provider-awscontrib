package conns

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	"github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
)

func TestSSOAdminClientRetryPolicy(t *testing.T) {
	factory := &Client{awsConfig: aws.Config{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, RetryMaxAttempts: 4}}
	client := factory.SSOAdmin()
	if client != factory.SSOAdmin() {
		t.Fatal("expected a shared SSO Admin client")
	}
	retryer := client.Options().Retryer
	if retryer.MaxAttempts() != 4 {
		t.Fatalf("configured retry limit changed to %d", retryer.MaxAttempts())
	}
	if !retryer.IsErrorRetryable(&types.ConflictException{}) {
		t.Fatal("write propagation conflicts must be retried")
	}
	if retryer.IsErrorRetryable(&types.AccessDeniedException{}) {
		t.Fatal("access denied must not be retried")
	}
}

func TestSSOAdminGrantWriteRetriesConflict(t *testing.T) {
	transport := &scriptedAttemptHTTPClient{responses: []attemptHTTPResponse{
		{statusCode: 400, errorCode: "ConflictException", body: `{"__type":"ConflictException","Message":"prior write propagating"}`},
		{statusCode: 200, body: "{}"},
	}}
	client := (&Client{awsConfig: testAttemptAWSConfig(transport, 2)}).SSOAdmin()
	_, err := client.PutApplicationGrant(t.Context(), &ssoadmin.PutApplicationGrantInput{
		ApplicationArn: aws.String("arn:aws:sso::123456789012:application/ssoins-1234567890abcdef/apl-1234567890abcdef"),
		GrantType:      types.GrantTypeRefreshToken,
		Grant:          &types.GrantMemberRefreshToken{},
	})
	if err != nil || transport.attemptCount != 2 {
		t.Fatalf("expected success after one conflict, got %d attempts and error %v", transport.attemptCount, err)
	}
}
