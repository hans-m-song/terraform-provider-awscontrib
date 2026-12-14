package directoryservicedata

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	ds "github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const groupMemberPageSize = 250

type groupMemberAPI interface {
	DescribeGroup(context.Context, *ds.DescribeGroupInput, ...func(*ds.Options)) (*ds.DescribeGroupOutput, error)
	ListGroupMembers(context.Context, *ds.ListGroupMembersInput, ...func(*ds.Options)) (*ds.ListGroupMembersOutput, error)
	AddGroupMember(context.Context, *ds.AddGroupMemberInput, ...func(*ds.Options)) (*ds.AddGroupMemberOutput, error)
	RemoveGroupMember(context.Context, *ds.RemoveGroupMemberInput, ...func(*ds.Options)) (*ds.RemoveGroupMemberOutput, error)
}

func lookupMembership(
	ctx context.Context,
	client groupMemberAPI,
	directoryID string,
	groupName string,
	memberName string,
	memberRealm *string,
) (groupSID, memberSID string, err error) {
	if client == nil {
		return "", "", errors.New("directory service data client is not configured")
	}
	if directoryID == "" || groupName == "" || memberName == "" {
		return "", "", errors.New("directory ID, group name, and member name must be non-empty")
	}
	if memberRealm != nil && strings.TrimSpace(*memberRealm) == "" {
		return "", "", errors.New("member realm must be non-empty when specified")
	}

	group, err := client.DescribeGroup(ctx, &ds.DescribeGroupInput{
		DirectoryId:    &directoryID,
		SAMAccountName: &groupName,
	})
	if err != nil {
		// ResourceNotFoundException is not specific to a group in the published API,
		// and AccessDeniedException can also indicate a missing directory. Preserve
		// both errors instead of treating either as confirmed group absence.
		return "", "", fmt.Errorf("describe Directory Service Data group: %w", err)
	}
	if group == nil {
		return "", "", errors.New("describe Directory Service Data group returned a nil response")
	}
	if group.SAMAccountName == nil || !strings.EqualFold(*group.SAMAccountName, groupName) {
		return "", "", errors.New("describe Directory Service Data group returned an unexpected or missing SAM account name")
	}
	if group.DirectoryId != nil && *group.DirectoryId != directoryID {
		return "", "", errors.New("describe Directory Service Data group returned a different directory ID")
	}
	if group.SID == nil || strings.TrimSpace(*group.SID) == "" {
		return "", "", errors.New("describe Directory Service Data group returned a missing security identifier")
	}
	groupSID = *group.SID

	var nextToken *string
	seenTokens := make(map[string]struct{})
	foundMemberSID := ""
	var observedGroupRealm *string
	var observedMemberRealm *string

	for {
		members, listErr := client.ListGroupMembers(ctx, &ds.ListGroupMembersInput{
			DirectoryId:    &directoryID,
			SAMAccountName: &groupName,
			Realm:          group.Realm,
			MemberRealm:    memberRealm,
			MaxResults:     aws.Int32(groupMemberPageSize),
			NextToken:      nextToken,
		})
		if listErr != nil {
			return "", "", fmt.Errorf("list Directory Service Data group members: %w", listErr)
		}
		if members == nil {
			return "", "", errors.New("list Directory Service Data group members returned a nil response")
		}
		if members.DirectoryId != nil && *members.DirectoryId != directoryID {
			return "", "", errors.New("list Directory Service Data group members returned a different directory ID")
		}
		if members.Realm != nil {
			if group.Realm != nil && !sameRealm(*members.Realm, *group.Realm) {
				return "", "", errors.New("list Directory Service Data group members returned a different group realm")
			}
			if observedGroupRealm != nil && !sameRealm(*members.Realm, *observedGroupRealm) {
				return "", "", errors.New("list Directory Service Data group members changed group realm across pages")
			}
			observedGroupRealm = members.Realm
		}
		if members.MemberRealm != nil {
			if strings.TrimSpace(*members.MemberRealm) == "" {
				return "", "", errors.New("list Directory Service Data group members returned an empty member realm")
			}
			expectedMemberRealm := memberRealm
			if expectedMemberRealm == nil {
				expectedMemberRealm = group.Realm
			}
			if expectedMemberRealm != nil && !sameRealm(*members.MemberRealm, *expectedMemberRealm) {
				return "", "", errors.New("list Directory Service Data group members returned a different member realm")
			}
			if observedMemberRealm != nil && !sameRealm(*members.MemberRealm, *observedMemberRealm) {
				return "", "", errors.New("list Directory Service Data group members changed member realm across pages")
			}
			observedMemberRealm = members.MemberRealm
		}

		for _, member := range members.Members {
			if member.SAMAccountName == nil || strings.TrimSpace(*member.SAMAccountName) == "" {
				return "", "", errors.New("list Directory Service Data group members returned a member without a SAM account name")
			}
			if member.SID == nil || strings.TrimSpace(*member.SID) == "" {
				return "", "", errors.New("list Directory Service Data group members returned a member without a security identifier")
			}
			if strings.EqualFold(*member.SAMAccountName, memberName) {
				if foundMemberSID != "" {
					return "", "", errors.New("list Directory Service Data group members returned more than one matching member")
				}
				foundMemberSID = *member.SID
			}
		}

		token := aws.ToString(members.NextToken)
		logging.Page(ctx, "ListGroupMembers", len(seenTokens)+1, len(members.Members), token != "")
		if token == "" {
			break
		}
		if strings.TrimSpace(token) == "" {
			return "", "", errors.New("list Directory Service Data group members returned an invalid pagination token")
		}
		if _, ok := seenTokens[token]; ok {
			return "", "", errors.New("list Directory Service Data group members returned a repeated pagination token")
		}
		seenTokens[token] = struct{}{}
		nextToken = &token
	}

	tflog.Debug(ctx, "Checked direct membership", map[string]any{"present": foundMemberSID != ""})
	return groupSID, foundMemberSID, nil
}

func sameRealm(left, right string) bool {
	return strings.EqualFold(strings.TrimSuffix(left, "."), strings.TrimSuffix(right, "."))
}
