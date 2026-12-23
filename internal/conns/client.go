package conns

import (
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	awsconnect "github.com/aws/aws-sdk-go-v2/service/connect"
	"github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	"github.com/aws/aws-sdk-go-v2/service/ssoadmin"
)

const directoryServiceDataMinRetryAttempts = 6

type Client struct {
	awsConfig aws.Config
	TagConfig TagConfig

	ssoAdminOnce   sync.Once
	ssoAdminClient *ssoadmin.Client

	connectOnce      sync.Once
	connectClient    *awsconnect.Client
	connectScheduler *connectScheduler

	directoryServiceDataOnce   sync.Once
	directoryServiceDataClient *directoryservicedata.Client
}

func (c *Client) Connect() *awsconnect.Client {
	c.connectOnce.Do(func() {
		if c.connectScheduler == nil {
			c.connectScheduler = newConnectScheduler()
		}

		c.connectClient = awsconnect.NewFromConfig(c.awsConfig, func(options *awsconnect.Options) {
			options.APIOptions = append(options.APIOptions, connectSchedulingAPIOption(c.connectScheduler), logAWSAttempts)
		})
	})

	return c.connectClient
}

func (c *Client) DirectoryServiceData() *directoryservicedata.Client {
	c.directoryServiceDataOnce.Do(func() {
		scheduler := newDirectoryServiceDataScheduler()
		c.directoryServiceDataClient = directoryservicedata.NewFromConfig(c.awsConfig, func(options *directoryservicedata.Options) {
			// The SDK treats a zero maximum as unlimited; preserve that retryer.
			if retryerMaxAttempts := options.Retryer.MaxAttempts(); retryerMaxAttempts > 0 {
				options.RetryMaxAttempts = max(options.RetryMaxAttempts, retryerMaxAttempts, directoryServiceDataMinRetryAttempts)
			}
			options.APIOptions = append(options.APIOptions, directoryServiceDataSchedulingAPIOption(scheduler), logAWSAttempts)
		})
	})

	return c.directoryServiceDataClient
}

func (c *Client) SSOAdmin() *ssoadmin.Client {
	c.ssoAdminOnce.Do(func() {
		c.ssoAdminClient = ssoadmin.NewFromConfig(c.awsConfig, func(options *ssoadmin.Options) {
			// SSO Admin reports a conflict while an earlier write propagates.
			options.Retryer = retry.AddWithErrorCodes(options.Retryer, "ConflictException")
			options.APIOptions = append(options.APIOptions, logAWSAttempts)
		})
	})
	return c.ssoAdminClient
}
