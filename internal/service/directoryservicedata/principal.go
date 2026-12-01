package directoryservicedata

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/aws/aws-sdk-go-v2/aws"
	dsdata "github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	dsdatatypes "github.com/aws/aws-sdk-go-v2/service/directoryservicedata/types"
)

type principalAPI interface {
	DescribeUser(context.Context, *dsdata.DescribeUserInput, ...func(*dsdata.Options)) (*dsdata.DescribeUserOutput, error)
	DescribeGroup(context.Context, *dsdata.DescribeGroupInput, ...func(*dsdata.Options)) (*dsdata.DescribeGroupOutput, error)
}

var describeUserNamePattern = regexp.MustCompile(`^[\w.\-]{1,20}$`)

// verifyAbsentMember confirms that the named principal still has the SID in state
// before a caller clears state after confirming that membership is absent.
func verifyAbsentMember(ctx context.Context, client principalAPI, directoryID, memberName string, memberRealm *string, expectedSID string) error {
	if client == nil {
		return errors.New("cannot verify the absent group member because the Directory Service Data client is nil")
	}
	if directoryID == "" || memberName == "" || expectedSID == "" {
		return errors.New("cannot verify the absent group member without a directory ID, member name, and stored SID")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	userNameSupported := describeUserNamePattern.MatchString(memberName)
	if userNameSupported {
		user, userErr := client.DescribeUser(ctx, &dsdata.DescribeUserInput{
			DirectoryId:    aws.String(directoryID),
			SAMAccountName: aws.String(memberName),
			Realm:          memberRealm,
		})
		if userErr == nil {
			if user == nil || user.SID == nil || aws.ToString(user.SID) == "" {
				return fmt.Errorf("DescribeUser returned no SID for member %q in directory %q; refusing to clear state because the principal identity cannot be verified", memberName, directoryID)
			}
			userSID := aws.ToString(user.SID)
			if userSID != expectedSID {
				return memberSIDMismatch(memberName, directoryID, expectedSID, fmt.Sprintf("user SID %q", userSID))
			}
			return nil
		}
		if !isPrincipalNotFound(userErr) {
			return fmt.Errorf("could not verify member %q in directory %q with DescribeUser; refusing to clear state: %w", memberName, directoryID, userErr)
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	group, groupErr := client.DescribeGroup(ctx, &dsdata.DescribeGroupInput{
		DirectoryId:    aws.String(directoryID),
		SAMAccountName: aws.String(memberName),
		Realm:          memberRealm,
	})
	if groupErr == nil {
		if group == nil || group.SID == nil || aws.ToString(group.SID) == "" {
			return fmt.Errorf("DescribeGroup returned no SID for member %q in directory %q; refusing to clear state because the principal identity cannot be verified", memberName, directoryID)
		}
		groupSID := aws.ToString(group.SID)
		if groupSID != expectedSID {
			return memberSIDMismatch(memberName, directoryID, expectedSID, fmt.Sprintf("group SID %q", groupSID))
		}
		return nil
	}
	if !isPrincipalNotFound(groupErr) {
		return fmt.Errorf("could not verify member %q in directory %q with DescribeGroup; refusing to clear state: %w", memberName, directoryID, groupErr)
	}
	if !userNameSupported {
		return fmt.Errorf("could not verify member %q in directory %q: DescribeGroup returned ResourceNotFoundException, and the name does not meet DescribeUser's SAMAccountName constraints; this may be an unsupported principal type such as a computer, so Terraform state was retained", memberName, directoryID)
	}

	return fmt.Errorf("could not verify member %q in directory %q: DescribeUser and DescribeGroup both returned ResourceNotFoundException; this may be an unsupported principal type such as a computer, so Terraform state was retained", memberName, directoryID)
}

func isPrincipalNotFound(err error) bool {
	var notFound *dsdatatypes.ResourceNotFoundException
	return errors.As(err, &notFound)
}

func memberSIDMismatch(memberName, directoryID, expectedSID, found string) error {
	return fmt.Errorf("member %q in directory %q resolved to %s, but Terraform state records SID %q; refresh has not cleared state. Verify the intended principal, then either restore the original principal or remove this resource from Terraform state and apply again to explicitly grant the current principal", memberName, directoryID, found, expectedSID)
}
