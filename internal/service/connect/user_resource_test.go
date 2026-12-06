package connect

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconnect "github.com/aws/aws-sdk-go-v2/service/connect"
	connecttypes "github.com/aws/aws-sdk-go-v2/service/connect/types"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/conns"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	userResourceTestInstanceID       = "00000000-0000-0000-0000-000000000010"
	userResourceTestUserID           = "00000000-0000-0000-0000-000000000011"
	userResourceTestRoutingProfileID = "00000000-0000-0000-0000-000000000012"
	userResourceTestSecurityProfile  = "00000000-0000-0000-0000-000000000013"
	userResourceTestSecurityProfile2 = "00000000-0000-0000-0000-000000000014"
	userResourceTestUsername         = "terraform-user"
	userResourceTestPasswordMarker   = "synthetic-test-value-not-a-credential"
)

type fakeUserResourceClient struct {
	createUser   func(context.Context, *awsconnect.CreateUserInput) (*awsconnect.CreateUserOutput, error)
	describeUser func(context.Context, *awsconnect.DescribeUserInput) (*awsconnect.DescribeUserOutput, error)
	listUsers    func(context.Context, *awsconnect.ListUsersInput) (*awsconnect.ListUsersOutput, error)
	deleteUser   func(context.Context, *awsconnect.DeleteUserInput) (*awsconnect.DeleteUserOutput, error)

	createCalls   int
	describeCalls int
	listCalls     int
	deleteCalls   int
	updateCalls   int
	tagCalls      int
}

func (f *fakeUserResourceClient) CreateUser(ctx context.Context, input *awsconnect.CreateUserInput, _ ...func(*awsconnect.Options)) (*awsconnect.CreateUserOutput, error) {
	f.createCalls++
	if f.createUser != nil {
		return f.createUser(ctx, input)
	}
	return &awsconnect.CreateUserOutput{UserId: aws.String(userResourceTestUserID), UserArn: aws.String("arn:aws:connect:region:account:user/instance/user")}, nil
}

func (f *fakeUserResourceClient) DescribeUser(ctx context.Context, input *awsconnect.DescribeUserInput, _ ...func(*awsconnect.Options)) (*awsconnect.DescribeUserOutput, error) {
	f.describeCalls++
	if f.describeUser != nil {
		return f.describeUser(ctx, input)
	}
	return &awsconnect.DescribeUserOutput{User: userResourceTestRemoteUser()}, nil
}

func (f *fakeUserResourceClient) ListUsers(ctx context.Context, input *awsconnect.ListUsersInput, _ ...func(*awsconnect.Options)) (*awsconnect.ListUsersOutput, error) {
	f.listCalls++
	if f.listUsers != nil {
		return f.listUsers(ctx, input)
	}
	return &awsconnect.ListUsersOutput{}, nil
}

func (f *fakeUserResourceClient) UpdateUserIdentityInfo(context.Context, *awsconnect.UpdateUserIdentityInfoInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserIdentityInfoOutput, error) {
	f.updateCalls++
	return &awsconnect.UpdateUserIdentityInfoOutput{}, nil
}

func (f *fakeUserResourceClient) UpdateUserPhoneConfig(context.Context, *awsconnect.UpdateUserPhoneConfigInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserPhoneConfigOutput, error) {
	f.updateCalls++
	return &awsconnect.UpdateUserPhoneConfigOutput{}, nil
}

func (f *fakeUserResourceClient) UpdateUserRoutingProfile(context.Context, *awsconnect.UpdateUserRoutingProfileInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserRoutingProfileOutput, error) {
	f.updateCalls++
	return &awsconnect.UpdateUserRoutingProfileOutput{}, nil
}

func (f *fakeUserResourceClient) UpdateUserSecurityProfiles(context.Context, *awsconnect.UpdateUserSecurityProfilesInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserSecurityProfilesOutput, error) {
	f.updateCalls++
	return &awsconnect.UpdateUserSecurityProfilesOutput{}, nil
}

func (f *fakeUserResourceClient) UpdateUserHierarchy(context.Context, *awsconnect.UpdateUserHierarchyInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserHierarchyOutput, error) {
	f.updateCalls++
	return &awsconnect.UpdateUserHierarchyOutput{}, nil
}

func (f *fakeUserResourceClient) DeleteUser(ctx context.Context, input *awsconnect.DeleteUserInput, _ ...func(*awsconnect.Options)) (*awsconnect.DeleteUserOutput, error) {
	f.deleteCalls++
	if f.deleteUser != nil {
		return f.deleteUser(ctx, input)
	}
	return &awsconnect.DeleteUserOutput{}, nil
}

func (f *fakeUserResourceClient) TagResource(context.Context, *awsconnect.TagResourceInput, ...func(*awsconnect.Options)) (*awsconnect.TagResourceOutput, error) {
	f.tagCalls++
	return &awsconnect.TagResourceOutput{}, nil
}

func (f *fakeUserResourceClient) UntagResource(context.Context, *awsconnect.UntagResourceInput, ...func(*awsconnect.Options)) (*awsconnect.UntagResourceOutput, error) {
	f.tagCalls++
	return &awsconnect.UntagResourceOutput{}, nil
}

func TestUserResourceCreateAdoptsExactMatchFromLaterPage(t *testing.T) {
	configured := userResourceTestModel(true)
	configured.PasswordWO = types.StringValue(userResourceTestPasswordMarker)
	planned := userResourceTestPlan(configured)

	var tokens []types.String
	remote := userResourceTestRemoteUser()
	client := &fakeUserResourceClient{
		listUsers: func(_ context.Context, input *awsconnect.ListUsersInput) (*awsconnect.ListUsersOutput, error) {
			if aws.ToString(input.InstanceId) != userResourceTestInstanceID || aws.ToInt32(input.MaxResults) != userMaxUsersPerPage {
				t.Fatalf("unexpected ListUsers request: %#v", input)
			}
			if input.NextToken == nil {
				tokens = append(tokens, types.StringNull())
				return &awsconnect.ListUsersOutput{
					UserSummaryList: []connecttypes.UserSummary{{Id: aws.String("near-match"), Username: aws.String(userResourceTestUsername + "-other")}},
					NextToken:       aws.String("page-2"),
				}, nil
			}
			tokens = append(tokens, types.StringValue(aws.ToString(input.NextToken)))
			if aws.ToString(input.NextToken) != "page-2" {
				t.Fatalf("unexpected continuation token %q", aws.ToString(input.NextToken))
			}
			return &awsconnect.ListUsersOutput{UserSummaryList: []connecttypes.UserSummary{{Id: aws.String(userResourceTestUserID), Username: aws.String(userResourceTestUsername)}}}, nil
		},
		describeUser: func(_ context.Context, input *awsconnect.DescribeUserInput) (*awsconnect.DescribeUserOutput, error) {
			if aws.ToString(input.InstanceId) != userResourceTestInstanceID || aws.ToString(input.UserId) != userResourceTestUserID {
				t.Fatalf("adoption must describe the exact listed user: %#v", input)
			}
			return &awsconnect.DescribeUserOutput{User: remote}, nil
		},
	}
	implementation := &userResource{client: client}
	response := &resource.CreateResponse{State: userResourceTestEmptyState(t)}
	implementation.Create(context.Background(), resource.CreateRequest{Config: userResourceTestConfig(t, configured), Plan: userResourceTestPlanValue(t, planned)}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected adoption diagnostics: %v", response.Diagnostics)
	}
	if !reflect.DeepEqual(tokens, []types.String{types.StringNull(), types.StringValue("page-2")}) {
		t.Fatalf("expected all ListUsers pages to be queried in order, got %v", tokens)
	}
	if client.createCalls != 0 || client.listCalls != 2 || client.describeCalls != 2 || client.updateCalls != 0 {
		t.Fatalf("unexpected adoption calls: create=%d list=%d describe=%d updates=%d", client.createCalls, client.listCalls, client.describeCalls, client.updateCalls)
	}
	var state userResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &state)...)
	if response.Diagnostics.HasError() || state.UserID.ValueString() != userResourceTestUserID || !state.Adopted.ValueBool() || !state.PasswordWO.IsNull() {
		t.Fatalf("expected adopted identity with no stored write-only password, got %#v diagnostics=%v", state, response.Diagnostics)
	}

	deleteResponse := &resource.DeleteResponse{State: response.State}
	implementation.Delete(context.Background(), resource.DeleteRequest{State: response.State}, deleteResponse)
	if deleteResponse.Diagnostics.HasError() || client.deleteCalls != 0 {
		t.Fatalf("destroy must retain an adopted user, delete calls=%d diagnostics=%v", client.deleteCalls, deleteResponse.Diagnostics)
	}
}

func TestUserResourceCreateAdoptsWithoutManagingOmittedProfilesOrTags(t *testing.T) {
	configured := userResourceTestModel(true)
	configured.RoutingProfileID = types.StringNull()
	configured.SecurityProfileIDs = types.SetNull(types.StringType)
	configured.PhoneConfig = types.ObjectNull(userPhoneConfigAttributeTypes)
	planned := userResourceTestPlan(configured)
	planned.RoutingProfileID = types.StringUnknown()
	planned.SecurityProfileIDs = types.SetUnknown(types.StringType)

	remote := userResourceTestRemoteUser()
	remote.SecurityProfileIds = []string{userResourceTestSecurityProfile, userResourceTestSecurityProfile2}
	remote.Tags = map[string]string{"team": "remote-team", "owner": "existing-owner"}
	client := &fakeUserResourceClient{
		listUsers: func(_ context.Context, input *awsconnect.ListUsersInput) (*awsconnect.ListUsersOutput, error) {
			if aws.ToString(input.InstanceId) != userResourceTestInstanceID || input.NextToken != nil {
				t.Fatalf("unexpected adoption lookup: %#v", input)
			}
			return &awsconnect.ListUsersOutput{UserSummaryList: []connecttypes.UserSummary{{Id: aws.String(userResourceTestUserID), Username: aws.String(userResourceTestUsername)}}}, nil
		},
		describeUser: func(_ context.Context, input *awsconnect.DescribeUserInput) (*awsconnect.DescribeUserOutput, error) {
			if aws.ToString(input.InstanceId) != userResourceTestInstanceID || aws.ToString(input.UserId) != userResourceTestUserID {
				t.Fatalf("adoption must use the instance-scoped user identity: %#v", input)
			}
			return &awsconnect.DescribeUserOutput{User: remote}, nil
		},
	}
	implementation := &userResource{
		client: client,
		tagConfig: conns.TagConfig{
			DefaultTags: map[string]string{"team": "provider-default"},
		},
	}
	response := &resource.CreateResponse{State: userResourceTestEmptyState(t)}
	implementation.Create(context.Background(), resource.CreateRequest{Config: userResourceTestConfig(t, configured), Plan: userResourceTestPlanValue(t, planned)}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected adoption diagnostics with omitted profiles: %v", response.Diagnostics)
	}
	if client.createCalls != 0 || client.listCalls != 1 || client.describeCalls != 2 || client.updateCalls != 0 || client.tagCalls != 0 {
		t.Fatalf("omitted settings must remain unmanaged: create=%d list=%d describe=%d updates=%d tag mutations=%d", client.createCalls, client.listCalls, client.describeCalls, client.updateCalls, client.tagCalls)
	}

	var state userResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &state)...)
	var securityProfileIDs []string
	response.Diagnostics.Append(state.SecurityProfileIDs.ElementsAs(context.Background(), &securityProfileIDs, false)...)
	wantProfiles := []string{userResourceTestSecurityProfile, userResourceTestSecurityProfile2}
	if response.Diagnostics.HasError() || state.UserID.ValueString() != userResourceTestUserID || state.RoutingProfileID.ValueString() != userResourceTestRoutingProfileID || !reflect.DeepEqual(securityProfileIDs, wantProfiles) {
		t.Fatalf("expected remote profiles in adopted state, route=%s profiles=%v diagnostics=%v", state.RoutingProfileID, securityProfileIDs, response.Diagnostics)
	}
	if !state.Tags.IsNull() || !reflect.DeepEqual(mapStringValues(state.TagsAll), remote.Tags) {
		t.Fatalf("expected omitted tags to remain unmanaged while tags_all reflects remote tags: tags=%v tags_all=%v", state.Tags, mapStringValues(state.TagsAll))
	}
}

func TestUserResourceCreateSendsWriteOnlyPasswordAndDoesNotStoreIt(t *testing.T) {
	configured := userResourceTestModel(false)
	configured.PasswordWO = types.StringValue(userResourceTestPasswordMarker)
	planned := userResourceTestPlan(configured)
	client := &fakeUserResourceClient{
		createUser: func(_ context.Context, input *awsconnect.CreateUserInput) (*awsconnect.CreateUserOutput, error) {
			if aws.ToString(input.InstanceId) != userResourceTestInstanceID || aws.ToString(input.Username) != userResourceTestUsername {
				t.Fatalf("unexpected CreateUser identity: %#v", input)
			}
			if aws.ToString(input.Password) != userResourceTestPasswordMarker {
				t.Fatal("expected the configured write-only value in CreateUser")
			}
			if input.PhoneConfig == nil || input.PhoneConfig.PhoneType != connecttypes.PhoneTypeSoftPhone {
				t.Fatalf("expected configured phone type in CreateUser: %#v", input.PhoneConfig)
			}
			return &awsconnect.CreateUserOutput{UserId: aws.String(userResourceTestUserID), UserArn: aws.String("arn:aws:connect:region:account:user/instance/user")}, nil
		},
	}
	implementation := &userResource{client: client}
	response := &resource.CreateResponse{State: userResourceTestEmptyState(t)}
	implementation.Create(context.Background(), resource.CreateRequest{Config: userResourceTestConfig(t, configured), Plan: userResourceTestPlanValue(t, planned)}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected create diagnostics: %v", response.Diagnostics)
	}
	if client.listCalls != 0 || client.createCalls != 1 || client.describeCalls != 1 {
		t.Fatalf("unexpected create calls: list=%d create=%d describe=%d", client.listCalls, client.createCalls, client.describeCalls)
	}
	var state userResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &state)...)
	if response.Diagnostics.HasError() || state.UserID.ValueString() != userResourceTestUserID || state.Adopted.ValueBool() || !state.PasswordWO.IsNull() {
		t.Fatalf("expected created identity and a null write-only state value, got %#v diagnostics=%v", state, response.Diagnostics)
	}

	schema := userResourceTestSchema(t)
	passwordAttribute, ok := schema.Attributes["password_wo"].(resourceschema.StringAttribute)
	if !ok || !passwordAttribute.WriteOnly || !passwordAttribute.Optional || passwordAttribute.Computed {
		t.Fatalf("password_wo must be an optional write-only string: %#v", schema.Attributes["password_wo"])
	}
}

func TestUserResourceCreateRecoversDuplicateWithExactUser(t *testing.T) {
	configured := userResourceTestModel(true)
	planned := userResourceTestPlan(configured)
	remote := userResourceTestRemoteUser()
	listCall := 0
	client := &fakeUserResourceClient{
		createUser: func(context.Context, *awsconnect.CreateUserInput) (*awsconnect.CreateUserOutput, error) {
			return nil, &connecttypes.DuplicateResourceException{}
		},
		listUsers: func(_ context.Context, input *awsconnect.ListUsersInput) (*awsconnect.ListUsersOutput, error) {
			listCall++
			if input.NextToken != nil {
				t.Fatalf("unexpected extra page token: %q", aws.ToString(input.NextToken))
			}
			// The first lookup precedes create; the next confirms the raced creation.
			if listCall == 1 {
				return &awsconnect.ListUsersOutput{}, nil
			}
			return &awsconnect.ListUsersOutput{UserSummaryList: []connecttypes.UserSummary{{Id: aws.String(userResourceTestUserID), Username: aws.String(userResourceTestUsername)}}}, nil
		},
		describeUser: func(context.Context, *awsconnect.DescribeUserInput) (*awsconnect.DescribeUserOutput, error) {
			return &awsconnect.DescribeUserOutput{User: remote}, nil
		},
	}
	response := &resource.CreateResponse{State: userResourceTestEmptyState(t)}
	(&userResource{client: client}).Create(context.Background(), resource.CreateRequest{Config: userResourceTestConfig(t, configured), Plan: userResourceTestPlanValue(t, planned)}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("expected duplicate recovery to adopt the exact user: %v", response.Diagnostics)
	}
	var state userResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &state)...)
	if response.Diagnostics.HasError() || !state.Adopted.ValueBool() || state.UserID.ValueString() != userResourceTestUserID || client.createCalls != 1 || client.listCalls != 2 {
		t.Fatalf("unexpected duplicate recovery state/calls: state=%#v create=%d list=%d diagnostics=%v", state, client.createCalls, client.listCalls, response.Diagnostics)
	}
}

func TestUserResourceCreateReportsLookupAndCreateFailures(t *testing.T) {
	t.Run("lookup failure stops before creation", func(t *testing.T) {
		configured := userResourceTestModel(true)
		planned := userResourceTestPlan(configured)
		client := &fakeUserResourceClient{
			listUsers: func(context.Context, *awsconnect.ListUsersInput) (*awsconnect.ListUsersOutput, error) {
				return nil, errors.New("list unavailable")
			},
		}
		response := &resource.CreateResponse{State: userResourceTestEmptyState(t)}
		(&userResource{client: client}).Create(context.Background(), resource.CreateRequest{Config: userResourceTestConfig(t, configured), Plan: userResourceTestPlanValue(t, planned)}, response)
		if !response.Diagnostics.HasError() || client.createCalls != 0 {
			t.Fatalf("expected lookup failure without a create call, calls=%d diagnostics=%v", client.createCalls, response.Diagnostics)
		}
	})

	t.Run("create failure does not expose supplied write-only value", func(t *testing.T) {
		configured := userResourceTestModel(false)
		configured.PasswordWO = types.StringValue(userResourceTestPasswordMarker)
		planned := userResourceTestPlan(configured)
		client := &fakeUserResourceClient{
			createUser: func(context.Context, *awsconnect.CreateUserInput) (*awsconnect.CreateUserOutput, error) {
				return nil, fmt.Errorf("synthetic upstream error containing %s", userResourceTestPasswordMarker)
			},
		}
		response := &resource.CreateResponse{State: userResourceTestEmptyState(t)}
		(&userResource{client: client}).Create(context.Background(), resource.CreateRequest{Config: userResourceTestConfig(t, configured), Plan: userResourceTestPlanValue(t, planned)}, response)
		if !response.Diagnostics.HasError() || client.createCalls != 1 {
			t.Fatalf("expected create failure diagnostic, calls=%d diagnostics=%v", client.createCalls, response.Diagnostics)
		}
		diagnosticText := fmt.Sprint(response.Diagnostics)
		if strings.Contains(diagnosticText, userResourceTestPasswordMarker) {
			t.Fatal("create diagnostics exposed the supplied write-only value")
		}
		if !strings.Contains(diagnosticText, "password_wo was supplied") {
			t.Fatalf("expected password-specific redaction detail, got %v", response.Diagnostics)
		}
	})
}

func TestUserResourceCreateReportsMissingProfilesAfterAdoptionMiss(t *testing.T) {
	configured := userResourceTestModel(true)
	configured.RoutingProfileID = types.StringNull()
	configured.SecurityProfileIDs = types.SetNull(types.StringType)
	configured.PhoneConfig = types.ObjectNull(userPhoneConfigAttributeTypes)
	planned := userResourceTestPlan(configured)
	planned.RoutingProfileID = types.StringUnknown()
	planned.SecurityProfileIDs = types.SetUnknown(types.StringType)
	client := &fakeUserResourceClient{
		listUsers: func(_ context.Context, input *awsconnect.ListUsersInput) (*awsconnect.ListUsersOutput, error) {
			if aws.ToString(input.InstanceId) != userResourceTestInstanceID {
				t.Fatalf("unexpected instance ID in adoption lookup: %#v", input)
			}
			return &awsconnect.ListUsersOutput{}, nil
		},
	}
	response := &resource.CreateResponse{State: userResourceTestEmptyState(t)}
	(&userResource{client: client}).Create(context.Background(), resource.CreateRequest{Config: userResourceTestConfig(t, configured), Plan: userResourceTestPlanValue(t, planned)}, response)
	if !response.Diagnostics.HasError() {
		t.Fatal("expected missing user profile diagnostics after an adoption miss")
	}
	diagnosticText := fmt.Sprint(response.Diagnostics)
	for _, want := range []string{"Missing Connect User Routing Profile", "Missing Connect User Security Profiles"} {
		if !strings.Contains(diagnosticText, want) {
			t.Errorf("expected %q diagnostic after adoption miss, got %v", want, response.Diagnostics)
		}
	}
	if client.listCalls != 1 || client.createCalls != 0 {
		t.Fatalf("expected one lookup and no creation without profiles, list=%d create=%d", client.listCalls, client.createCalls)
	}
}

func TestUserResourceImportRetainsRemoteUserOnDelete(t *testing.T) {
	client := &fakeUserResourceClient{}
	implementation := &userResource{client: client}
	var genericResource resource.Resource = implementation
	importable, ok := genericResource.(resource.ResourceWithImportState)
	if !ok {
		t.Fatal("expected user resource to support import")
	}
	response := &resource.ImportStateResponse{State: userResourceTestEmptyState(t)}
	importable.ImportState(context.Background(), resource.ImportStateRequest{ID: userResourceTestInstanceID + ":" + userResourceTestUserID}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected import diagnostics: %v", response.Diagnostics)
	}
	var imported userResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &imported)...)
	if response.Diagnostics.HasError() || imported.InstanceID.ValueString() != userResourceTestInstanceID || imported.UserID.ValueString() != userResourceTestUserID || !imported.Adopted.ValueBool() || imported.AdoptExisting.ValueBool() {
		t.Fatalf("unexpected imported state: %#v diagnostics=%v", imported, response.Diagnostics)
	}

	deleteResponse := &resource.DeleteResponse{State: response.State}
	implementation.Delete(context.Background(), resource.DeleteRequest{State: response.State}, deleteResponse)
	if deleteResponse.Diagnostics.HasError() || client.deleteCalls != 0 {
		t.Fatalf("destroy must retain an imported user, delete calls=%d diagnostics=%v", client.deleteCalls, deleteResponse.Diagnostics)
	}
}

func TestUserResourceDeleteUsesSavedDestroyAdoptedValue(t *testing.T) {
	tests := []struct {
		name           string
		destroyAdopted types.Bool
		wantDeletes    int
	}{
		{name: "saved opt-in", destroyAdopted: types.BoolValue(true), wantDeletes: 1},
		{name: "saved false restores retention", destroyAdopted: types.BoolValue(false)},
		{name: "legacy state defaults to retention", destroyAdopted: types.BoolNull()},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := userResourceTestModel(false)
			state.UserID = types.StringValue(userResourceTestUserID)
			state.Adopted = types.BoolValue(true)
			state.DestroyAdopted = test.destroyAdopted
			client := &fakeUserResourceClient{
				deleteUser: func(_ context.Context, input *awsconnect.DeleteUserInput) (*awsconnect.DeleteUserOutput, error) {
					if aws.ToString(input.InstanceId) != userResourceTestInstanceID || aws.ToString(input.UserId) != userResourceTestUserID {
						t.Fatalf("unexpected DeleteUser identity: %#v", input)
					}
					return &awsconnect.DeleteUserOutput{}, nil
				},
			}
			requestState := userResourceTestState(t, state)
			response := &resource.DeleteResponse{State: requestState}
			(&userResource{client: client}).Delete(context.Background(), resource.DeleteRequest{State: requestState}, response)
			if response.Diagnostics.HasError() || client.deleteCalls != test.wantDeletes {
				t.Fatalf("unexpected destroy result: calls=%d want=%d diagnostics=%v", client.deleteCalls, test.wantDeletes, response.Diagnostics)
			}
		})
	}
}

func userResourceTestModel(adoptExisting bool) userResourceModel {
	return userResourceModel{
		InstanceID:         types.StringValue(userResourceTestInstanceID),
		UserID:             types.StringNull(),
		ARN:                types.StringNull(),
		Username:           types.StringValue(userResourceTestUsername),
		IdentityInfo:       types.ObjectNull(userIdentityInfoAttributeTypes),
		RoutingProfileID:   types.StringValue(userResourceTestRoutingProfileID),
		SecurityProfileIDs: userStringSet([]string{userResourceTestSecurityProfile}),
		PhoneConfig: types.ObjectValueMust(userPhoneConfigAttributeTypes, map[string]attr.Value{
			"phone_type":                    types.StringValue("SOFT_PHONE"),
			"auto_accept":                   types.BoolNull(),
			"after_contact_work_time_limit": types.Int64Null(),
			"desk_phone_number":             types.StringNull(),
			"persistent_connection":         types.BoolNull(),
		}),
		HierarchyGroupID: types.StringNull(),
		DirectoryUserID:  types.StringNull(),
		AdoptExisting:    types.BoolValue(adoptExisting),
		Adopted:          types.BoolNull(),
		DestroyAdopted:   types.BoolValue(false),
		PasswordWO:       types.StringNull(),
		Tags:             types.MapNull(types.StringType),
		TagsAll:          types.MapNull(types.StringType),
	}
}

func userResourceTestPlan(configured userResourceModel) userResourceModel {
	planned := configured
	planned.UserID = types.StringUnknown()
	planned.ARN = types.StringUnknown()
	planned.Adopted = types.BoolUnknown()
	planned.PasswordWO = types.StringNull()
	planned.TagsAll = types.MapUnknown(types.StringType)
	return planned
}

func userResourceTestRemoteUser() *connecttypes.User {
	return &connecttypes.User{
		Id:                 aws.String(userResourceTestUserID),
		Arn:                aws.String("arn:aws:connect:region:account:user/instance/user"),
		Username:           aws.String(userResourceTestUsername),
		RoutingProfileId:   aws.String(userResourceTestRoutingProfileID),
		SecurityProfileIds: []string{userResourceTestSecurityProfile},
		PhoneConfig:        &connecttypes.UserPhoneConfig{PhoneType: connecttypes.PhoneTypeSoftPhone},
	}
}

func userResourceTestSchema(t *testing.T) resourceschema.Schema {
	t.Helper()
	response := &resource.SchemaResponse{}
	(&userResource{}).Schema(context.Background(), resource.SchemaRequest{}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected user resource schema diagnostics: %v", response.Diagnostics)
	}
	return response.Schema
}

func userResourceTestState(t *testing.T, model userResourceModel) tfsdk.State {
	t.Helper()
	schema := userResourceTestSchema(t)
	attributeTypes := make(map[string]attr.Type, len(schema.Attributes))
	for name, attribute := range schema.Attributes {
		attributeTypes[name] = attribute.GetType()
	}
	var value attr.Value
	diagnostics := tfsdk.ValueFrom(context.Background(), model, types.ObjectType{AttrTypes: attributeTypes}, &value)
	if diagnostics.HasError() {
		t.Fatalf("unexpected user model conversion diagnostics: %v", diagnostics)
	}
	raw, err := value.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("unexpected user model Terraform conversion error: %v", err)
	}
	return tfsdk.State{Raw: raw, Schema: schema}
}

func userResourceTestEmptyState(t *testing.T) tfsdk.State {
	t.Helper()
	return userResourceTestState(t, userResourceModel{
		InstanceID:         types.StringNull(),
		UserID:             types.StringNull(),
		ARN:                types.StringNull(),
		Username:           types.StringNull(),
		IdentityInfo:       types.ObjectNull(userIdentityInfoAttributeTypes),
		RoutingProfileID:   types.StringNull(),
		SecurityProfileIDs: types.SetNull(types.StringType),
		PhoneConfig:        types.ObjectNull(userPhoneConfigAttributeTypes),
		HierarchyGroupID:   types.StringNull(),
		DirectoryUserID:    types.StringNull(),
		AdoptExisting:      types.BoolNull(),
		Adopted:            types.BoolNull(),
		DestroyAdopted:     types.BoolNull(),
		PasswordWO:         types.StringNull(),
		Tags:               types.MapNull(types.StringType),
		TagsAll:            types.MapNull(types.StringType),
	})
}

func userResourceTestConfig(t *testing.T, model userResourceModel) tfsdk.Config {
	return tfsdk.Config(userResourceTestState(t, model))
}

func userResourceTestPlanValue(t *testing.T, model userResourceModel) tfsdk.Plan {
	return tfsdk.Plan(userResourceTestState(t, model))
}

var _ userResourceClient = (*fakeUserResourceClient)(nil)
