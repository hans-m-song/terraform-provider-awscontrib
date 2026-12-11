package directoryservicedata

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	dsdata "github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	dsdatatypes "github.com/aws/aws-sdk-go-v2/service/directoryservicedata/types"
)

type principalAPI interface {
	DescribeUser(context.Context, *dsdata.DescribeUserInput, ...func(*dsdata.Options)) (*dsdata.DescribeUserOutput, error)
	DescribeGroup(context.Context, *dsdata.DescribeGroupInput, ...func(*dsdata.Options)) (*dsdata.DescribeGroupOutput, error)
}

var describeUserNamePattern = regexp.MustCompile(`^[\w.\-]{1,20}$`)

// resolveMemberSID returns an empty SID without an error when neither supported
// principal lookup finds the member, as can happen for computers.
func resolveMemberSID(ctx context.Context, client principalAPI, directoryID, memberName string, memberRealm *string) (string, error) {
	if client == nil {
		return "", errors.New("cannot resolve the group member because the Directory Service Data client is nil")
	}
	if directoryID == "" || memberName == "" {
		return "", errors.New("cannot resolve the group member without a directory ID and member name")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if describeUserNamePattern.MatchString(memberName) {
		user, err := client.DescribeUser(ctx, &dsdata.DescribeUserInput{
			DirectoryId:    aws.String(directoryID),
			SAMAccountName: aws.String(memberName),
			Realm:          memberRealm,
		})
		if err == nil {
			if user == nil {
				return "", errors.New("DescribeUser returned a nil response")
			}
			sid, identityErr := describedPrincipalSID("DescribeUser", directoryID, memberName, memberRealm, user.DirectoryId, user.SAMAccountName, user.Realm, user.SID)
			if identityErr != nil {
				return "", identityErr
			}
			return sid, nil
		}
		if !isPrincipalNotFound(err) {
			return "", fmt.Errorf("DescribeUser: %w", err)
		}
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	group, err := client.DescribeGroup(ctx, &dsdata.DescribeGroupInput{
		DirectoryId:    aws.String(directoryID),
		SAMAccountName: aws.String(memberName),
		Realm:          memberRealm,
	})
	if err != nil {
		if isPrincipalNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("DescribeGroup: %w", err)
	}
	if group == nil {
		return "", errors.New("DescribeGroup returned a nil response")
	}
	return describedPrincipalSID("DescribeGroup", directoryID, memberName, memberRealm, group.DirectoryId, group.SAMAccountName, group.Realm, group.SID)
}

func describedPrincipalSID(api, directoryID, memberName string, memberRealm, returnedDirectoryID, returnedName, returnedRealm, sid *string) (string, error) {
	if returnedName != nil && !strings.EqualFold(*returnedName, memberName) {
		return "", fmt.Errorf("%s returned a different SAM account name for member %q", api, memberName)
	}
	if returnedDirectoryID != nil && *returnedDirectoryID != directoryID {
		return "", fmt.Errorf("%s returned a different directory ID for member %q", api, memberName)
	}
	if memberRealm != nil && returnedRealm != nil && !sameRealm(*memberRealm, *returnedRealm) {
		return "", fmt.Errorf("%s returned a different realm for member %q", api, memberName)
	}
	if sid == nil || strings.TrimSpace(*sid) == "" {
		return "", fmt.Errorf("%s returned no SID for member %q in directory %q", api, memberName, directoryID)
	}
	return *sid, nil
}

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

	resolvedSID, err := resolveMemberSID(ctx, client, directoryID, memberName, memberRealm)
	if err != nil {
		return fmt.Errorf("could not verify member %q in directory %q with %w; refusing to clear state", memberName, directoryID, err)
	}
	if resolvedSID == "" {
		if !describeUserNamePattern.MatchString(memberName) {
			return fmt.Errorf("could not verify member %q in directory %q: DescribeGroup returned ResourceNotFoundException, and the name does not meet DescribeUser's SAMAccountName constraints; this may be an unsupported principal type such as a computer, so Terraform state was retained", memberName, directoryID)
		}
		return fmt.Errorf("could not verify member %q in directory %q: DescribeUser and DescribeGroup both returned ResourceNotFoundException; this may be an unsupported principal type such as a computer, so Terraform state was retained", memberName, directoryID)
	}
	if resolvedSID != expectedSID {
		return memberSIDMismatch(memberName, directoryID, expectedSID, fmt.Sprintf("principal SID %q", resolvedSID))
	}
	return nil
}

func isPrincipalNotFound(err error) bool {
	var notFound *dsdatatypes.ResourceNotFoundException
	return errors.As(err, &notFound)
}

func memberSIDMismatch(memberName, directoryID, expectedSID, found string) error {
	return fmt.Errorf("member %q in directory %q resolved to %s, but Terraform state records SID %q; refresh has not cleared state. Verify the intended principal, then either restore the original principal or remove this resource from Terraform state and apply again to explicitly grant the current principal", memberName, directoryID, found, expectedSID)
}
