package directoryservicedata

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ds "github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	dstypes "github.com/aws/aws-sdk-go-v2/service/directoryservicedata/types"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	testDirectoryID = "d-1234567890"
	testGroupName   = "operators"
	testGroupSID    = "S-1-group"
	testMemberName  = "alice"
	testMemberSID   = "S-1-alice"
	testOtherName   = "bob"
	testOtherSID    = "S-1-bob"
)

type groupMemberLifecycleClient struct {
	directoryID                 string
	groupName                   string
	groupSID                    string
	groupRealm                  *string
	members                     []dstypes.Member
	principalSIDs               map[string]string
	describeGroupErr            error
	listMembersErr              error
	confirmationErr             error
	describeUserErr             error
	unsupportedName             string
	addSIDOverride              string
	describeUserCalls           int
	describePrincipalGroupCalls int
	addCalls                    []*ds.AddGroupMemberInput
	removeCalls                 []*ds.RemoveGroupMemberInput
}

func (f *groupMemberLifecycleClient) DescribeGroup(_ context.Context, input *ds.DescribeGroupInput, _ ...func(*ds.Options)) (*ds.DescribeGroupOutput, error) {
	if f.describeGroupErr != nil {
		return nil, f.describeGroupErr
	}
	if aws.ToString(input.DirectoryId) != f.directoryID {
		return nil, errors.New("unexpected DescribeGroup request")
	}
	if !strings.EqualFold(aws.ToString(input.SAMAccountName), f.groupName) {
		f.describePrincipalGroupCalls++
		if strings.EqualFold(aws.ToString(input.SAMAccountName), f.unsupportedName) {
			return nil, &dstypes.ResourceNotFoundException{}
		}
		return nil, errors.New("unexpected DescribeGroup principal")
	}
	return &ds.DescribeGroupOutput{
		DirectoryId:    aws.String(f.directoryID),
		SAMAccountName: aws.String(f.groupName),
		SID:            aws.String(f.groupSID),
		Realm:          f.groupRealm,
	}, nil
}

func (f *groupMemberLifecycleClient) ListGroupMembers(_ context.Context, input *ds.ListGroupMembersInput, _ ...func(*ds.Options)) (*ds.ListGroupMembersOutput, error) {
	if f.listMembersErr != nil {
		return nil, f.listMembersErr
	}
	if f.confirmationErr != nil && len(f.addCalls) > 0 {
		return nil, f.confirmationErr
	}
	if aws.ToString(input.DirectoryId) != f.directoryID || !strings.EqualFold(aws.ToString(input.SAMAccountName), f.groupName) {
		return nil, errors.New("unexpected ListGroupMembers request")
	}
	memberRealm := f.groupRealm
	if input.MemberRealm != nil {
		memberRealm = input.MemberRealm
	}
	return &ds.ListGroupMembersOutput{
		DirectoryId: aws.String(f.directoryID),
		Members:     append([]dstypes.Member(nil), f.members...),
		Realm:       f.groupRealm,
		MemberRealm: memberRealm,
	}, nil
}

func (f *groupMemberLifecycleClient) AddGroupMember(_ context.Context, input *ds.AddGroupMemberInput, _ ...func(*ds.Options)) (*ds.AddGroupMemberOutput, error) {
	f.addCalls = append(f.addCalls, input)
	name := aws.ToString(input.MemberName)
	key := strings.ToLower(name)
	sid := f.principalSIDs[key]
	if sid == "" {
		return nil, errors.New("unexpected AddGroupMember principal")
	}
	if f.addSIDOverride != "" {
		sid = f.addSIDOverride
	}
	f.members = append(f.members, directoryMember(name, sid))
	return &ds.AddGroupMemberOutput{}, nil
}

func (f *groupMemberLifecycleClient) RemoveGroupMember(_ context.Context, input *ds.RemoveGroupMemberInput, _ ...func(*ds.Options)) (*ds.RemoveGroupMemberOutput, error) {
	f.removeCalls = append(f.removeCalls, input)
	name := aws.ToString(input.MemberName)
	kept := f.members[:0]
	for _, member := range f.members {
		if !strings.EqualFold(aws.ToString(member.SAMAccountName), name) {
			kept = append(kept, member)
		}
	}
	f.members = kept
	return &ds.RemoveGroupMemberOutput{}, nil
}

func (f *groupMemberLifecycleClient) DescribeUser(_ context.Context, input *ds.DescribeUserInput, _ ...func(*ds.Options)) (*ds.DescribeUserOutput, error) {
	f.describeUserCalls++
	if f.describeUserErr != nil {
		return nil, f.describeUserErr
	}
	if aws.ToString(input.DirectoryId) != f.directoryID {
		return nil, errors.New("unexpected DescribeUser directory")
	}
	name := aws.ToString(input.SAMAccountName)
	sid := f.principalSIDs[strings.ToLower(name)]
	if sid == "" {
		return nil, errors.New("unexpected DescribeUser principal")
	}
	return &ds.DescribeUserOutput{
		DirectoryId:    aws.String(f.directoryID),
		SAMAccountName: aws.String(name),
		SID:            aws.String(sid),
	}, nil
}

func TestGroupMemberCreateReadDriftAndRecreate(t *testing.T) {
	client := newGroupMemberLifecycleClient()
	client.members = []dstypes.Member{directoryMember(testOtherName, testOtherSID)}
	implementation := &groupMemberResource{client: client}
	plan := groupMemberPlan(t, plannedGroupMember(testMemberName, types.StringNull()))

	created := &resource.CreateResponse{State: groupMemberEmptyState(t)}
	implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, created)
	if created.Diagnostics.HasError() {
		t.Fatalf("create returned diagnostics: %v", created.Diagnostics)
	}
	if len(client.addCalls) != 1 || aws.ToString(client.addCalls[0].MemberName) != testMemberName {
		t.Fatalf("expected one add for %q, got %#v", testMemberName, client.addCalls)
	}
	assertGroupMemberState(t, created.State)
	assertRemoteMembers(t, client, map[string]string{testMemberName: testMemberSID, testOtherName: testOtherSID})

	client.removeMemberExternally(testMemberName)
	readAfterDrift := &resource.ReadResponse{State: created.State}
	implementation.Read(context.Background(), resource.ReadRequest{State: created.State}, readAfterDrift)
	if readAfterDrift.Diagnostics.HasError() {
		t.Fatalf("read after confirmed drift returned diagnostics: %v", readAfterDrift.Diagnostics)
	}
	if !readAfterDrift.State.Raw.IsNull() {
		t.Fatalf("confirmed missing membership should be removed from state, raw=%v", readAfterDrift.State.Raw)
	}
	if len(client.addCalls) != 1 || len(client.removeCalls) != 0 {
		t.Fatalf("read must not mutate membership, add calls=%d remove calls=%d", len(client.addCalls), len(client.removeCalls))
	}
	assertRemoteMembers(t, client, map[string]string{testOtherName: testOtherSID})

	recreated := &resource.CreateResponse{State: groupMemberEmptyState(t)}
	implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, recreated)
	if recreated.Diagnostics.HasError() {
		t.Fatalf("recreate after drift returned diagnostics: %v", recreated.Diagnostics)
	}
	if len(client.addCalls) != 2 {
		t.Fatalf("expected drifted grant to be added again, got %d add calls", len(client.addCalls))
	}
	assertGroupMemberState(t, recreated.State)
	assertRemoteMembers(t, client, map[string]string{testMemberName: testMemberSID, testOtherName: testOtherSID})
}

func TestGroupMemberCreateRetainsResolvedSIDsWhenConfirmationFails(t *testing.T) {
	client := newGroupMemberLifecycleClient()
	client.confirmationErr = errors.New("confirmation list unavailable")
	implementation := &groupMemberResource{client: client}
	plan := groupMemberPlan(t, plannedGroupMember(testMemberName, types.StringNull()))
	created := &resource.CreateResponse{State: groupMemberEmptyState(t)}

	implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, created)

	if !created.Diagnostics.HasError() || len(created.Diagnostics.Errors()) != 1 {
		t.Fatalf("expected one confirmation diagnostic, got %v", created.Diagnostics)
	}
	diagnostic := created.Diagnostics.Errors()[0]
	if diagnostic.Summary() != "Cannot confirm added group member" || !strings.Contains(diagnostic.Detail(), client.confirmationErr.Error()) {
		t.Fatalf("expected the confirmation failure diagnostic, got %v", created.Diagnostics)
	}
	if len(client.addCalls) != 1 || aws.ToString(client.addCalls[0].MemberName) != testMemberName {
		t.Fatalf("expected one acknowledged add for %q, got %#v", testMemberName, client.addCalls)
	}
	assertGroupMemberSIDs(t, created.State, testMemberSID)
	assertRemoteMembers(t, client, map[string]string{testMemberName: testMemberSID})
}

func TestGroupMemberCreateRetainsSIDsWhenConfirmationFindsReplacement(t *testing.T) {
	const replacementSID = "S-1-alice-replacement"
	client := newGroupMemberLifecycleClient()
	client.addSIDOverride = replacementSID
	implementation := &groupMemberResource{client: client}
	plan := groupMemberPlan(t, plannedGroupMember(testMemberName, types.StringNull()))
	created := &resource.CreateResponse{State: groupMemberEmptyState(t)}

	implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, created)

	if !created.Diagnostics.HasError() || len(created.Diagnostics.Errors()) != 1 {
		t.Fatalf("expected one confirmation diagnostic, got %v", created.Diagnostics)
	}
	diagnostic := created.Diagnostics.Errors()[0]
	if diagnostic.Summary() != "Cannot confirm added group member" || !strings.Contains(diagnostic.Detail(), "member identity changed during write confirmation") {
		t.Fatalf("expected a member identity mismatch diagnostic, got %v", created.Diagnostics)
	}
	if len(client.addCalls) != 1 {
		t.Fatalf("expected one acknowledged add, got %d", len(client.addCalls))
	}
	assertGroupMemberSIDs(t, created.State, testMemberSID)
	assertRemoteMembers(t, client, map[string]string{testMemberName: replacementSID})
}

func TestGroupMemberCreateConfirmsComputerFromMembershipList(t *testing.T) {
	const (
		computerName = "workstation$"
		computerSID  = "S-1-workstation"
	)
	client := newGroupMemberLifecycleClient()
	client.unsupportedName = computerName
	client.principalSIDs[strings.ToLower(computerName)] = computerSID
	implementation := &groupMemberResource{client: client}
	plan := groupMemberPlan(t, plannedGroupMember(computerName, types.StringNull()))
	created := &resource.CreateResponse{State: groupMemberEmptyState(t)}

	implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, created)

	if created.Diagnostics.HasError() {
		t.Fatalf("expected the computer membership to be confirmed from the list, got %v", created.Diagnostics)
	}
	if client.describeUserCalls != 0 || client.describePrincipalGroupCalls != 1 {
		t.Fatalf("expected unsupported principal fallback through DescribeGroup, got user lookups=%d group lookups=%d", client.describeUserCalls, client.describePrincipalGroupCalls)
	}
	if len(client.addCalls) != 1 || aws.ToString(client.addCalls[0].MemberName) != computerName {
		t.Fatalf("expected one computer membership add, got %#v", client.addCalls)
	}
	assertGroupMemberSIDs(t, created.State, computerSID)
	assertRemoteMembers(t, client, map[string]string{computerName: computerSID})
}

func TestGroupMemberImportIsReadOnly(t *testing.T) {
	client := newGroupMemberLifecycleClient()
	client.members = []dstypes.Member{directoryMember(testMemberName, testMemberSID)}
	implementation := &groupMemberResource{client: client}
	importable, ok := any(implementation).(resource.ResourceWithImportState)
	if !ok {
		t.Fatal("group member resource must support import")
	}

	response := &resource.ImportStateResponse{State: groupMemberEmptyState(t)}
	importable.ImportState(context.Background(), resource.ImportStateRequest{ID: testDirectoryID + "," + testGroupName + "," + testMemberName + ",trusted.example"}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("import returned diagnostics: %v", response.Diagnostics)
	}
	assertGroupMemberState(t, response.State)
	var imported membership
	response.Diagnostics.Append(response.State.Get(context.Background(), &imported)...)
	if response.Diagnostics.HasError() || imported.MemberRealm.ValueString() != "trusted.example" {
		t.Fatalf("import did not preserve member realm: %#v diagnostics=%v", imported.MemberRealm, response.Diagnostics)
	}
	assertNoMembershipWrites(t, client)

	read := &resource.ReadResponse{State: response.State}
	implementation.Read(context.Background(), resource.ReadRequest{State: response.State}, read)
	if read.Diagnostics.HasError() || read.State.Raw.IsNull() {
		t.Fatalf("imported existing membership should refresh cleanly, state-null=%t diagnostics=%v", read.State.Raw.IsNull(), read.Diagnostics)
	}
	assertNoMembershipWrites(t, client)
}

func TestGroupMemberDeletePreservesUnrelatedMembers(t *testing.T) {
	client := newGroupMemberLifecycleClient()
	client.members = []dstypes.Member{
		directoryMember(testMemberName, testMemberSID),
		directoryMember(testOtherName, testOtherSID),
	}
	implementation := &groupMemberResource{client: client}
	state := groupMemberState(t, storedGroupMember(testMemberName, types.StringNull(), testGroupSID, testMemberSID))
	response := &resource.DeleteResponse{State: state}
	implementation.Delete(context.Background(), resource.DeleteRequest{State: state}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("delete returned diagnostics: %v", response.Diagnostics)
	}
	if len(client.removeCalls) != 1 || aws.ToString(client.removeCalls[0].MemberName) != testMemberName {
		t.Fatalf("expected one removal for the owned member, got %#v", client.removeCalls)
	}
	if len(client.addCalls) != 0 {
		t.Fatalf("delete must not add members, got %#v", client.addCalls)
	}
	assertRemoteMembers(t, client, map[string]string{testOtherName: testOtherSID})
}

func TestGroupMemberReadAndDeleteRefuseSameNameReplacement(t *testing.T) {
	const replacementSID = "S-1-alice-replacement"
	client := newGroupMemberLifecycleClient()
	client.principalSIDs[strings.ToLower(testMemberName)] = replacementSID
	client.members = []dstypes.Member{directoryMember(testMemberName, replacementSID)}
	implementation := &groupMemberResource{client: client}
	state := groupMemberState(t, storedGroupMember(testMemberName, types.StringNull(), testGroupSID, testMemberSID))

	read := &resource.ReadResponse{State: state}
	implementation.Read(context.Background(), resource.ReadRequest{State: state}, read)
	if !read.Diagnostics.HasError() || !strings.Contains(read.Diagnostics.Errors()[0].Detail(), "stored security identifier no longer matches") {
		t.Fatalf("read should report the stored SID mismatch and retain state, got %v", read.Diagnostics)
	}
	if read.State.Raw.IsNull() {
		t.Fatal("read must retain state until the same-name replacement is resolved")
	}
	assertGroupMemberState(t, read.State)

	deleted := &resource.DeleteResponse{State: state}
	implementation.Delete(context.Background(), resource.DeleteRequest{State: state}, deleted)
	if !deleted.Diagnostics.HasError() || !strings.Contains(deleted.Diagnostics.Errors()[0].Detail(), "stored security identifier no longer matches") {
		t.Fatalf("delete should refuse to remove the replacement SID, got %v", deleted.Diagnostics)
	}
	if len(client.removeCalls) != 0 {
		t.Fatalf("delete must not issue RemoveGroupMember for a replacement principal: %#v", client.removeCalls)
	}
	assertRemoteMembers(t, client, map[string]string{testMemberName: replacementSID})
}

func TestGroupMemberReadErrorsRetainState(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		setFail func(*groupMemberLifecycleClient, error)
	}{
		{name: "describe group", setFail: func(client *groupMemberLifecycleClient, err error) { client.describeGroupErr = err }},
		{name: "list members", setFail: func(client *groupMemberLifecycleClient, err error) { client.listMembersErr = err }},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			apiErr := errors.New("directory unavailable")
			client := newGroupMemberLifecycleClient()
			client.members = []dstypes.Member{directoryMember(testMemberName, testMemberSID)}
			testCase.setFail(client, apiErr)
			state := groupMemberState(t, storedGroupMember(testMemberName, types.StringNull(), testGroupSID, testMemberSID))
			response := &resource.ReadResponse{State: state}
			(&groupMemberResource{client: client}).Read(context.Background(), resource.ReadRequest{State: state}, response)
			if !response.Diagnostics.HasError() || !strings.Contains(response.Diagnostics.Errors()[0].Detail(), apiErr.Error()) {
				t.Fatalf("read should report the API error, got %v", response.Diagnostics)
			}
			if response.State.Raw.IsNull() {
				t.Fatal("failed read must retain prior state")
			}
			assertGroupMemberState(t, response.State)
			assertNoMembershipWrites(t, client)
		})
	}
}

func newGroupMemberLifecycleClient() *groupMemberLifecycleClient {
	return &groupMemberLifecycleClient{
		directoryID:   testDirectoryID,
		groupName:     testGroupName,
		groupSID:      testGroupSID,
		groupRealm:    aws.String("corp.example"),
		principalSIDs: map[string]string{strings.ToLower(testMemberName): testMemberSID, strings.ToLower(testOtherName): testOtherSID},
	}
}

func directoryMember(name, sid string) dstypes.Member {
	return dstypes.Member{MemberType: dstypes.MemberTypeUser, SAMAccountName: aws.String(name), SID: aws.String(sid)}
}

func (f *groupMemberLifecycleClient) removeMemberExternally(name string) {
	kept := f.members[:0]
	for _, member := range f.members {
		if !strings.EqualFold(aws.ToString(member.SAMAccountName), name) {
			kept = append(kept, member)
		}
	}
	f.members = kept
}

func plannedGroupMember(memberName string, memberRealm types.String) membership {
	return membership{
		DirectoryID: types.StringValue(testDirectoryID),
		GroupName:   types.StringValue(testGroupName),
		MemberName:  types.StringValue(memberName),
		MemberRealm: memberRealm,
		GroupSID:    types.StringUnknown(),
		MemberSID:   types.StringUnknown(),
	}
}

func storedGroupMember(memberName string, memberRealm types.String, groupSID, memberSID string) membership {
	return membership{
		DirectoryID: types.StringValue(testDirectoryID),
		GroupName:   types.StringValue(testGroupName),
		MemberName:  types.StringValue(memberName),
		MemberRealm: memberRealm,
		GroupSID:    types.StringValue(groupSID),
		MemberSID:   types.StringValue(memberSID),
	}
}

func groupMemberPlan(t *testing.T, model membership) tfsdk.Plan {
	return tfsdk.Plan(groupMemberState(t, model))
}

func groupMemberEmptyState(t *testing.T) tfsdk.State {
	return tfsdk.State{Schema: groupMemberSchema(t)}
}

func groupMemberState(t *testing.T, model membership) tfsdk.State {
	t.Helper()
	schema := groupMemberSchema(t)
	rootAttributes := make(map[string]attr.Type, len(schema.Attributes))
	for name, attribute := range schema.Attributes {
		rootAttributes[name] = attribute.GetType()
	}
	var value attr.Value
	diagnostics := tfsdk.ValueFrom(context.Background(), model, types.ObjectType{AttrTypes: rootAttributes}, &value)
	if diagnostics.HasError() {
		t.Fatalf("unexpected membership model conversion diagnostics: %v", diagnostics)
	}
	raw, err := value.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("unexpected membership state conversion error: %v", err)
	}
	return tfsdk.State{Raw: raw, Schema: schema}
}

func groupMemberSchema(t *testing.T) resourceschema.Schema {
	t.Helper()
	response := &resource.SchemaResponse{}
	(&groupMemberResource{}).Schema(context.Background(), resource.SchemaRequest{}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected group member schema diagnostics: %v", response.Diagnostics)
	}
	return response.Schema
}

func assertGroupMemberState(t *testing.T, state tfsdk.State) {
	t.Helper()
	assertGroupMemberSIDs(t, state, testMemberSID)
}

func assertGroupMemberSIDs(t *testing.T, state tfsdk.State, memberSID string) {
	t.Helper()
	var actual membership
	diagnostics := state.Get(context.Background(), &actual)
	if diagnostics.HasError() {
		t.Fatalf("could not read membership state: %v", diagnostics)
	}
	if actual.GroupSID.ValueString() != testGroupSID || actual.MemberSID.ValueString() != memberSID {
		t.Fatalf("unexpected stored SIDs: group=%q member=%q, want group=%q member=%q", actual.GroupSID.ValueString(), actual.MemberSID.ValueString(), testGroupSID, memberSID)
	}
}

func assertRemoteMembers(t *testing.T, client *groupMemberLifecycleClient, want map[string]string) {
	t.Helper()
	got := make(map[string]string, len(client.members))
	for _, member := range client.members {
		got[aws.ToString(member.SAMAccountName)] = aws.ToString(member.SID)
	}
	if len(got) != len(want) {
		t.Fatalf("unexpected remote membership set: got %#v want %#v", got, want)
	}
	for name, sid := range want {
		if got[name] != sid {
			t.Fatalf("unexpected SID for remote member %q: got %q want %q (all members %#v)", name, got[name], sid, got)
		}
	}
}

func assertNoMembershipWrites(t *testing.T, client *groupMemberLifecycleClient) {
	t.Helper()
	if len(client.addCalls) != 0 || len(client.removeCalls) != 0 {
		t.Fatalf("expected read-only behavior, add calls=%d remove calls=%d", len(client.addCalls), len(client.removeCalls))
	}
}
