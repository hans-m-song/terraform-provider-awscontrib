package directoryservicedata

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	dsdata "github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	dsdatatypes "github.com/aws/aws-sdk-go-v2/service/directoryservicedata/types"
)

type lookupTestClient struct {
	describeGroup func(context.Context, *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error)
	listMembers   func(context.Context, *dsdata.ListGroupMembersInput) (*dsdata.ListGroupMembersOutput, error)
}

func (c *lookupTestClient) DescribeGroup(ctx context.Context, input *dsdata.DescribeGroupInput, _ ...func(*dsdata.Options)) (*dsdata.DescribeGroupOutput, error) {
	return c.describeGroup(ctx, input)
}

func (c *lookupTestClient) ListGroupMembers(ctx context.Context, input *dsdata.ListGroupMembersInput, _ ...func(*dsdata.Options)) (*dsdata.ListGroupMembersOutput, error) {
	return c.listMembers(ctx, input)
}

func (*lookupTestClient) AddGroupMember(context.Context, *dsdata.AddGroupMemberInput, ...func(*dsdata.Options)) (*dsdata.AddGroupMemberOutput, error) {
	return &dsdata.AddGroupMemberOutput{}, nil
}

func (*lookupTestClient) RemoveGroupMember(context.Context, *dsdata.RemoveGroupMemberInput, ...func(*dsdata.Options)) (*dsdata.RemoveGroupMemberOutput, error) {
	return &dsdata.RemoveGroupMemberOutput{}, nil
}

func TestLookupMembershipPaginatesAndPreservesRealms(t *testing.T) {
	const (
		directoryID = "lookup-directory"
		groupName   = "lookup-group"
		memberName  = "lookup-member"
		groupSID    = "lookup-group-sid"
		memberSID   = "lookup-member-sid"
	)
	groupRealm := "LOOKUP.CORP.EXAMPLE."
	memberRealm := "LOOKUP.TRUSTED.EXAMPLE."
	listInputs := make([]*dsdata.ListGroupMembersInput, 0, 2)
	client := &lookupTestClient{
		describeGroup: func(_ context.Context, input *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error) {
			if aws.ToString(input.DirectoryId) != directoryID || aws.ToString(input.SAMAccountName) != groupName {
				t.Fatalf("unexpected group lookup input: %#v", input)
			}
			return &dsdata.DescribeGroupOutput{
				DirectoryId:    aws.String(directoryID),
				SAMAccountName: aws.String(groupName),
				SID:            aws.String(groupSID),
				Realm:          aws.String(groupRealm),
			}, nil
		},
		listMembers: func(_ context.Context, input *dsdata.ListGroupMembersInput) (*dsdata.ListGroupMembersOutput, error) {
			listInputs = append(listInputs, input)
			if aws.ToString(input.Realm) != groupRealm || aws.ToString(input.MemberRealm) != memberRealm {
				t.Fatalf("group and trusted member realms were not preserved: %#v", input)
			}
			if aws.ToInt32(input.MaxResults) != groupMemberPageSize {
				t.Fatalf("expected page size %d, got %#v", groupMemberPageSize, input.MaxResults)
			}
			switch len(listInputs) {
			case 1:
				if input.NextToken != nil {
					t.Fatalf("first page unexpectedly has a token: %q", aws.ToString(input.NextToken))
				}
				return &dsdata.ListGroupMembersOutput{
					DirectoryId: aws.String(directoryID),
					Realm:       aws.String("lookup.corp.example"),
					MemberRealm: aws.String("lookup.trusted.example"),
					Members: []dsdatatypes.Member{{
						SAMAccountName: aws.String("lookup-other-member"),
						SID:            aws.String("lookup-other-sid"),
					}},
					NextToken: aws.String("lookup-next-page"),
				}, nil
			case 2:
				if aws.ToString(input.NextToken) != "lookup-next-page" {
					t.Fatalf("second page did not receive the next token: %q", aws.ToString(input.NextToken))
				}
				return &dsdata.ListGroupMembersOutput{
					DirectoryId: aws.String(directoryID),
					Realm:       aws.String("Lookup.Corp.Example."),
					MemberRealm: aws.String("Lookup.Trusted.Example."),
					Members: []dsdatatypes.Member{{
						SAMAccountName: aws.String("LOOKUP-MEMBER"),
						SID:            aws.String(memberSID),
					}},
				}, nil
			default:
				t.Fatalf("unexpected list page %d", len(listInputs))
				return nil, nil
			}
		},
	}

	gotGroupSID, gotMemberSID, err := lookupMembership(context.Background(), client, directoryID, groupName, memberName, aws.String(memberRealm))
	if err != nil {
		t.Fatalf("lookupMembership returned an error: %v", err)
	}
	if gotGroupSID != groupSID || gotMemberSID != memberSID {
		t.Fatalf("unexpected SIDs: group=%q member=%q", gotGroupSID, gotMemberSID)
	}
	if len(listInputs) != 2 {
		t.Fatalf("expected two member pages, got %d", len(listInputs))
	}
}

func TestLookupMembershipRejectsRepeatedPaginationToken(t *testing.T) {
	calls := 0
	client := &lookupTestClient{
		describeGroup: func(_ context.Context, _ *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error) {
			return &dsdata.DescribeGroupOutput{SAMAccountName: aws.String("lookup-group"), SID: aws.String("lookup-group-sid")}, nil
		},
		listMembers: func(_ context.Context, input *dsdata.ListGroupMembersInput) (*dsdata.ListGroupMembersOutput, error) {
			calls++
			if calls == 1 && input.NextToken != nil {
				t.Fatalf("first response request unexpectedly has a token: %q", aws.ToString(input.NextToken))
			}
			if calls == 2 && aws.ToString(input.NextToken) != "lookup-repeated-token" {
				t.Fatalf("second request did not receive the token: %q", aws.ToString(input.NextToken))
			}
			return &dsdata.ListGroupMembersOutput{NextToken: aws.String("lookup-repeated-token")}, nil
		},
	}

	_, _, err := lookupMembership(context.Background(), client, "lookup-directory", "lookup-group", "lookup-member", nil)
	if err == nil || !strings.Contains(err.Error(), "repeated pagination token") {
		t.Fatalf("expected repeated-token error, got %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected lookup to stop after detecting the repeated token, got %d calls", calls)
	}
}

func TestLookupMembershipPreservesListErrorCause(t *testing.T) {
	listErr := errors.New("lookup list failed")
	client := &lookupTestClient{
		describeGroup: func(_ context.Context, _ *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error) {
			return &dsdata.DescribeGroupOutput{SAMAccountName: aws.String("lookup-group"), SID: aws.String("lookup-group-sid")}, nil
		},
		listMembers: func(_ context.Context, _ *dsdata.ListGroupMembersInput) (*dsdata.ListGroupMembersOutput, error) {
			return nil, listErr
		},
	}

	_, _, err := lookupMembership(context.Background(), client, "lookup-directory", "lookup-group", "lookup-member", nil)
	if !errors.Is(err, listErr) {
		t.Fatalf("expected the original list error to remain discoverable, got %v", err)
	}
	if !strings.Contains(err.Error(), "list Directory Service Data group members") {
		t.Fatalf("expected lookup context in the error, got %v", err)
	}
}

func TestLookupMembershipPreservesDescribeGroupErrorCause(t *testing.T) {
	describeErr := errors.New("lookup group describe failed")
	client := &lookupTestClient{
		describeGroup: func(_ context.Context, _ *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error) {
			return nil, describeErr
		},
		listMembers: func(_ context.Context, _ *dsdata.ListGroupMembersInput) (*dsdata.ListGroupMembersOutput, error) {
			t.Fatal("member listing must not run after group description fails")
			return nil, nil
		},
	}

	_, _, err := lookupMembership(context.Background(), client, "lookup-directory", "lookup-group", "lookup-member", nil)
	if !errors.Is(err, describeErr) {
		t.Fatalf("expected the original describe error to remain discoverable, got %v", err)
	}
	if !strings.Contains(err.Error(), "describe Directory Service Data group") {
		t.Fatalf("expected lookup context in the error, got %v", err)
	}
}
