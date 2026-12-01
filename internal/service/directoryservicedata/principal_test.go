package directoryservicedata

import (
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	dsdata "github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	dsdatatypes "github.com/aws/aws-sdk-go-v2/service/directoryservicedata/types"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type principalTestClient struct {
	describeUser  func(context.Context, *dsdata.DescribeUserInput) (*dsdata.DescribeUserOutput, error)
	describeGroup func(context.Context, *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error)
	listMembers   func(context.Context, *dsdata.ListGroupMembersInput) (*dsdata.ListGroupMembersOutput, error)
	userCalls     int
	groupCalls    int
}

func (c *principalTestClient) DescribeUser(ctx context.Context, input *dsdata.DescribeUserInput, _ ...func(*dsdata.Options)) (*dsdata.DescribeUserOutput, error) {
	c.userCalls++
	return c.describeUser(ctx, input)
}

func (c *principalTestClient) DescribeGroup(ctx context.Context, input *dsdata.DescribeGroupInput, _ ...func(*dsdata.Options)) (*dsdata.DescribeGroupOutput, error) {
	c.groupCalls++
	return c.describeGroup(ctx, input)
}

func (c *principalTestClient) ListGroupMembers(ctx context.Context, input *dsdata.ListGroupMembersInput, _ ...func(*dsdata.Options)) (*dsdata.ListGroupMembersOutput, error) {
	return c.listMembers(ctx, input)
}

func (*principalTestClient) AddGroupMember(context.Context, *dsdata.AddGroupMemberInput, ...func(*dsdata.Options)) (*dsdata.AddGroupMemberOutput, error) {
	return &dsdata.AddGroupMemberOutput{}, nil
}

func (*principalTestClient) RemoveGroupMember(context.Context, *dsdata.RemoveGroupMemberInput, ...func(*dsdata.Options)) (*dsdata.RemoveGroupMemberOutput, error) {
	return &dsdata.RemoveGroupMemberOutput{}, nil
}

func TestVerifyAbsentMemberPassesMemberRealmAndMatchesStoredSID(t *testing.T) {
	const (
		directoryID = "principal-directory"
		memberName  = "principal-user"
		memberSID   = "principal-user-sid"
	)
	memberRealm := "PRINCIPAL.TRUSTED.EXAMPLE."
	client := &principalTestClient{
		describeUser: func(_ context.Context, input *dsdata.DescribeUserInput) (*dsdata.DescribeUserOutput, error) {
			if aws.ToString(input.DirectoryId) != directoryID || aws.ToString(input.SAMAccountName) != memberName || aws.ToString(input.Realm) != memberRealm {
				t.Fatalf("unexpected principal user lookup: %#v", input)
			}
			return &dsdata.DescribeUserOutput{SID: aws.String(memberSID)}, nil
		},
	}

	if err := verifyAbsentMember(context.Background(), client, directoryID, memberName, aws.String(memberRealm), memberSID); err != nil {
		t.Fatalf("expected matching principal identity to verify: %v", err)
	}
	if client.userCalls != 1 || client.groupCalls != 0 {
		t.Fatalf("expected one user lookup and no group fallback, got user=%d group=%d", client.userCalls, client.groupCalls)
	}
}

func TestVerifyAbsentMemberRejectsReusedNameWithDifferentSID(t *testing.T) {
	const (
		directoryID = "principal-directory"
		memberName  = "principal-user"
		oldSID      = "principal-original-sid"
		newSID      = "principal-replacement-sid"
	)
	client := &principalTestClient{
		describeUser: func(_ context.Context, input *dsdata.DescribeUserInput) (*dsdata.DescribeUserOutput, error) {
			if aws.ToString(input.SAMAccountName) != memberName {
				t.Fatalf("unexpected principal name: %q", aws.ToString(input.SAMAccountName))
			}
			return &dsdata.DescribeUserOutput{SID: aws.String(newSID)}, nil
		},
	}

	err := verifyAbsentMember(context.Background(), client, directoryID, memberName, nil, oldSID)
	if err == nil {
		t.Fatal("expected a diagnostic when the same name resolves to a different SID")
	}
	for _, expected := range []string{oldSID, newSID, "refresh has not cleared state"} {
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected error to contain %q, got %v", expected, err)
		}
	}
	if client.userCalls != 1 || client.groupCalls != 0 {
		t.Fatalf("a name that resolves to a different user must not fall through to group lookup: user=%d group=%d", client.userCalls, client.groupCalls)
	}
}

func TestVerifyAbsentMemberFallsBackToGroupForTrustedRealm(t *testing.T) {
	const (
		directoryID = "principal-directory"
		memberName  = "principal-group"
		memberSID   = "principal-group-sid"
	)
	memberRealm := "PRINCIPAL.TRUSTED.EXAMPLE."
	client := &principalTestClient{
		describeUser: func(_ context.Context, input *dsdata.DescribeUserInput) (*dsdata.DescribeUserOutput, error) {
			if aws.ToString(input.Realm) != memberRealm {
				t.Fatalf("trusted realm was not forwarded to user lookup: %#v", input)
			}
			return nil, &dsdatatypes.ResourceNotFoundException{}
		},
		describeGroup: func(_ context.Context, input *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error) {
			if aws.ToString(input.DirectoryId) != directoryID || aws.ToString(input.SAMAccountName) != memberName || aws.ToString(input.Realm) != memberRealm {
				t.Fatalf("trusted realm was not forwarded to group lookup: %#v", input)
			}
			return &dsdata.DescribeGroupOutput{SID: aws.String(memberSID)}, nil
		},
	}

	if err := verifyAbsentMember(context.Background(), client, directoryID, memberName, aws.String(memberRealm), memberSID); err != nil {
		t.Fatalf("expected matching group identity to verify: %v", err)
	}
	if client.userCalls != 1 || client.groupCalls != 1 {
		t.Fatalf("expected user then group lookup, got user=%d group=%d", client.userCalls, client.groupCalls)
	}
}

func TestVerifyAbsentMemberFailsClosedWhenPrincipalCannotBeFound(t *testing.T) {
	client := &principalTestClient{
		describeUser: func(_ context.Context, _ *dsdata.DescribeUserInput) (*dsdata.DescribeUserOutput, error) {
			return nil, &dsdatatypes.ResourceNotFoundException{}
		},
		describeGroup: func(_ context.Context, _ *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error) {
			return nil, &dsdatatypes.ResourceNotFoundException{}
		},
	}

	err := verifyAbsentMember(context.Background(), client, "principal-directory", "principal-user", nil, "principal-stored-sid")
	if err == nil || !strings.Contains(err.Error(), "state was retained") {
		t.Fatalf("expected an unverifiable identity error that retains state, got %v", err)
	}
}

func TestGroupMemberReadClearsStateOnlyAfterVerifyingAbsentPrincipal(t *testing.T) {
	const (
		directoryID = "principal-directory"
		groupName   = "principal-group"
		groupSID    = "principal-group-sid"
		memberName  = "principal-user"
		storedSID   = "principal-stored-sid"
	)
	groupRealm := "PRINCIPAL.CORP.EXAMPLE."
	memberRealm := "PRINCIPAL.TRUSTED.EXAMPLE."
	cases := []struct {
		name           string
		resolvedSID    string
		wantDiagnostic bool
		wantRemoved    bool
	}{
		{name: "principal is unchanged", resolvedSID: storedSID, wantRemoved: true},
		{name: "same name now belongs to another principal", resolvedSID: "principal-new-sid", wantDiagnostic: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			client := &principalTestClient{
				describeGroup: func(_ context.Context, input *dsdata.DescribeGroupInput) (*dsdata.DescribeGroupOutput, error) {
					if aws.ToString(input.DirectoryId) != directoryID || aws.ToString(input.SAMAccountName) != groupName {
						t.Fatalf("unexpected group lookup: %#v", input)
					}
					return &dsdata.DescribeGroupOutput{
						DirectoryId:    aws.String(directoryID),
						SAMAccountName: aws.String(groupName),
						SID:            aws.String(groupSID),
						Realm:          aws.String(groupRealm),
					}, nil
				},
				listMembers: func(_ context.Context, input *dsdata.ListGroupMembersInput) (*dsdata.ListGroupMembersOutput, error) {
					if aws.ToString(input.Realm) != groupRealm || aws.ToString(input.MemberRealm) != memberRealm {
						t.Fatalf("unexpected group or member realm in list request: %#v", input)
					}
					return &dsdata.ListGroupMembersOutput{
						DirectoryId: aws.String(directoryID),
						Realm:       aws.String("principal.corp.example"),
						MemberRealm: aws.String("principal.trusted.example"),
					}, nil
				},
				describeUser: func(_ context.Context, input *dsdata.DescribeUserInput) (*dsdata.DescribeUserOutput, error) {
					if aws.ToString(input.DirectoryId) != directoryID || aws.ToString(input.SAMAccountName) != memberName || aws.ToString(input.Realm) != memberRealm {
						t.Fatalf("unexpected absent-member lookup: %#v", input)
					}
					return &dsdata.DescribeUserOutput{SID: aws.String(testCase.resolvedSID)}, nil
				},
			}
			state := principalTestState(t, membership{
				DirectoryID: types.StringValue(directoryID),
				GroupName:   types.StringValue(groupName),
				MemberName:  types.StringValue(memberName),
				MemberRealm: types.StringValue(memberRealm),
				GroupSID:    types.StringValue(groupSID),
				MemberSID:   types.StringValue(storedSID),
			})
			response := &resource.ReadResponse{State: state}
			(&groupMemberResource{client: client}).Read(context.Background(), resource.ReadRequest{State: state}, response)

			if response.Diagnostics.HasError() != testCase.wantDiagnostic {
				t.Fatalf("expected diagnostic=%t, got %v", testCase.wantDiagnostic, response.Diagnostics)
			}
			if response.State.Raw.IsNull() != testCase.wantRemoved {
				t.Fatalf("expected removed state=%t, got raw state %v", testCase.wantRemoved, response.State.Raw)
			}
			if !testCase.wantRemoved {
				var remaining membership
				stateDiagnostics := response.State.Get(context.Background(), &remaining)
				if stateDiagnostics.HasError() {
					t.Fatalf("could not read retained state: %v", stateDiagnostics)
				}
				if remaining.MemberSID.ValueString() != storedSID {
					t.Fatalf("expected stored member SID %q to remain, got %q", storedSID, remaining.MemberSID.ValueString())
				}
			}
		})
	}
}

func principalTestState(t *testing.T, model membership) tfsdk.State {
	t.Helper()
	response := &resource.SchemaResponse{}
	NewGroupMemberResource().Schema(context.Background(), resource.SchemaRequest{}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", response.Diagnostics)
	}
	rootAttributes := make(map[string]attr.Type, len(response.Schema.Attributes))
	for name, attribute := range response.Schema.Attributes {
		rootAttributes[name] = attribute.GetType()
	}
	var value attr.Value
	diagnostics := tfsdk.ValueFrom(context.Background(), model, types.ObjectType{AttrTypes: rootAttributes}, &value)
	if diagnostics.HasError() {
		t.Fatalf("unexpected model conversion diagnostics: %v", diagnostics)
	}
	raw, err := value.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("unexpected Terraform conversion error: %v", err)
	}
	return tfsdk.State{Raw: raw, Schema: response.Schema}
}
