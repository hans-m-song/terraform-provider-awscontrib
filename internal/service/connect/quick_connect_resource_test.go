package connect

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconnect "github.com/aws/aws-sdk-go-v2/service/connect"
	connecttypes "github.com/aws/aws-sdk-go-v2/service/connect/types"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	quickConnectResourceInstanceID = "00000000-0000-0000-0000-000000000101"
	quickConnectResourceID         = "00000000-0000-0000-0000-000000000102"
	quickConnectResourceName       = "Customer support"
	quickConnectResourceUserID     = "00000000-0000-0000-0000-000000000103"
	quickConnectResourceFlowID     = "00000000-0000-0000-0000-000000000104"
)

type fakeQuickConnectResourceClient struct {
	create       func(context.Context, *awsconnect.CreateQuickConnectInput) (*awsconnect.CreateQuickConnectOutput, error)
	delete       func(context.Context, *awsconnect.DeleteQuickConnectInput) (*awsconnect.DeleteQuickConnectOutput, error)
	describe     func(context.Context, *awsconnect.DescribeQuickConnectInput) (*awsconnect.DescribeQuickConnectOutput, error)
	list         func(context.Context, *awsconnect.ListQuickConnectsInput) (*awsconnect.ListQuickConnectsOutput, error)
	updateConfig func(context.Context, *awsconnect.UpdateQuickConnectConfigInput) (*awsconnect.UpdateQuickConnectConfigOutput, error)
	updateName   func(context.Context, *awsconnect.UpdateQuickConnectNameInput) (*awsconnect.UpdateQuickConnectNameOutput, error)
	tag          func(context.Context, *awsconnect.TagResourceInput) (*awsconnect.TagResourceOutput, error)
	untag        func(context.Context, *awsconnect.UntagResourceInput) (*awsconnect.UntagResourceOutput, error)
}

func (f *fakeQuickConnectResourceClient) CreateQuickConnect(ctx context.Context, input *awsconnect.CreateQuickConnectInput, _ ...func(*awsconnect.Options)) (*awsconnect.CreateQuickConnectOutput, error) {
	if f.create == nil {
		return nil, errors.New("unexpected CreateQuickConnect call")
	}
	return f.create(ctx, input)
}

func (f *fakeQuickConnectResourceClient) DeleteQuickConnect(ctx context.Context, input *awsconnect.DeleteQuickConnectInput, _ ...func(*awsconnect.Options)) (*awsconnect.DeleteQuickConnectOutput, error) {
	if f.delete == nil {
		return &awsconnect.DeleteQuickConnectOutput{}, nil
	}
	return f.delete(ctx, input)
}

func (f *fakeQuickConnectResourceClient) DescribeQuickConnect(ctx context.Context, input *awsconnect.DescribeQuickConnectInput, _ ...func(*awsconnect.Options)) (*awsconnect.DescribeQuickConnectOutput, error) {
	if f.describe == nil {
		return nil, errors.New("unexpected DescribeQuickConnect call")
	}
	return f.describe(ctx, input)
}

func (f *fakeQuickConnectResourceClient) ListQuickConnects(ctx context.Context, input *awsconnect.ListQuickConnectsInput, _ ...func(*awsconnect.Options)) (*awsconnect.ListQuickConnectsOutput, error) {
	if f.list == nil {
		return &awsconnect.ListQuickConnectsOutput{}, nil
	}
	return f.list(ctx, input)
}

func (f *fakeQuickConnectResourceClient) UpdateQuickConnectConfig(ctx context.Context, input *awsconnect.UpdateQuickConnectConfigInput, _ ...func(*awsconnect.Options)) (*awsconnect.UpdateQuickConnectConfigOutput, error) {
	if f.updateConfig == nil {
		return &awsconnect.UpdateQuickConnectConfigOutput{}, nil
	}
	return f.updateConfig(ctx, input)
}

func (f *fakeQuickConnectResourceClient) UpdateQuickConnectName(ctx context.Context, input *awsconnect.UpdateQuickConnectNameInput, _ ...func(*awsconnect.Options)) (*awsconnect.UpdateQuickConnectNameOutput, error) {
	if f.updateName == nil {
		return &awsconnect.UpdateQuickConnectNameOutput{}, nil
	}
	return f.updateName(ctx, input)
}

func (f *fakeQuickConnectResourceClient) TagResource(ctx context.Context, input *awsconnect.TagResourceInput, _ ...func(*awsconnect.Options)) (*awsconnect.TagResourceOutput, error) {
	if f.tag == nil {
		return &awsconnect.TagResourceOutput{}, nil
	}
	return f.tag(ctx, input)
}

func (f *fakeQuickConnectResourceClient) UntagResource(ctx context.Context, input *awsconnect.UntagResourceInput, _ ...func(*awsconnect.Options)) (*awsconnect.UntagResourceOutput, error) {
	if f.untag == nil {
		return &awsconnect.UntagResourceOutput{}, nil
	}
	return f.untag(ctx, input)
}

func TestQuickConnectResourceCreateAdoptsExactNameAcrossPages(t *testing.T) {
	var pageTokens []string
	var createCalls, describeCalls, updateCalls, deleteCalls int
	client := &fakeQuickConnectResourceClient{
		list: func(_ context.Context, input *awsconnect.ListQuickConnectsInput) (*awsconnect.ListQuickConnectsOutput, error) {
			if aws.ToString(input.InstanceId) != quickConnectResourceInstanceID || aws.ToInt32(input.MaxResults) != maxQuickConnectsPerListPage {
				t.Fatalf("unexpected list request: %#v", input)
			}
			pageTokens = append(pageTokens, aws.ToString(input.NextToken))
			if input.NextToken == nil {
				return &awsconnect.ListQuickConnectsOutput{
					QuickConnectSummaryList: []connecttypes.QuickConnectSummary{
						{Id: aws.String("00000000-0000-0000-0000-000000000199"), Name: aws.String("Customer support team")},
						{Id: aws.String("00000000-0000-0000-0000-000000000198"), Name: aws.String("customer support")},
					},
					NextToken: aws.String("page-2"),
				}, nil
			}
			return &awsconnect.ListQuickConnectsOutput{
				QuickConnectSummaryList: []connecttypes.QuickConnectSummary{
					{Id: aws.String(quickConnectResourceID), Name: aws.String(quickConnectResourceName), QuickConnectType: connecttypes.QuickConnectTypeUser},
					{Id: aws.String("00000000-0000-0000-0000-000000000197"), Name: aws.String("Customer service")},
				},
			}, nil
		},
		describe: func(_ context.Context, input *awsconnect.DescribeQuickConnectInput) (*awsconnect.DescribeQuickConnectOutput, error) {
			describeCalls++
			if aws.ToString(input.InstanceId) != quickConnectResourceInstanceID || aws.ToString(input.QuickConnectId) != quickConnectResourceID {
				t.Fatalf("unexpected describe request: %#v", input)
			}
			return &awsconnect.DescribeQuickConnectOutput{QuickConnect: quickConnectResourceRemote(quickConnectResourceID, quickConnectResourceName, connecttypes.QuickConnectTypeUser)}, nil
		},
		create: func(context.Context, *awsconnect.CreateQuickConnectInput) (*awsconnect.CreateQuickConnectOutput, error) {
			createCalls++
			return nil, errors.New("unexpected create during adoption")
		},
		updateConfig: func(context.Context, *awsconnect.UpdateQuickConnectConfigInput) (*awsconnect.UpdateQuickConnectConfigOutput, error) {
			updateCalls++
			return &awsconnect.UpdateQuickConnectConfigOutput{}, nil
		},
		updateName: func(context.Context, *awsconnect.UpdateQuickConnectNameInput) (*awsconnect.UpdateQuickConnectNameOutput, error) {
			updateCalls++
			return &awsconnect.UpdateQuickConnectNameOutput{}, nil
		},
		delete: func(context.Context, *awsconnect.DeleteQuickConnectInput) (*awsconnect.DeleteQuickConnectOutput, error) {
			deleteCalls++
			return &awsconnect.DeleteQuickConnectOutput{}, nil
		},
	}
	implementation := &quickConnectResource{client: client}
	model := quickConnectResourceTestModel(true)
	response := &resource.CreateResponse{State: quickConnectResourceState(t, model)}
	implementation.Create(context.Background(), resource.CreateRequest{Plan: quickConnectResourcePlan(t, model)}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected create diagnostics: %v", response.Diagnostics)
	}
	if !reflect.DeepEqual(pageTokens, []string{"", "page-2"}) {
		t.Fatalf("expected complete exact-name lookup across two pages, got tokens %#v", pageTokens)
	}
	if createCalls != 0 || describeCalls != 1 || updateCalls != 0 {
		t.Fatalf("expected one describe and no create or reconciliation updates; got create=%d describe=%d updates=%d", createCalls, describeCalls, updateCalls)
	}
	var actual quickConnectResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &actual)...)
	if response.Diagnostics.HasError() {
		t.Fatalf("could not read adopted state: %v", response.Diagnostics)
	}
	if actual.QuickConnectID.ValueString() != quickConnectResourceID || !actual.Adopted.ValueBool() || actual.DestroyAdopted.ValueBool() {
		t.Fatalf("expected adopted identity %q retained by default, got id=%q adopted=%s destroy_adopted=%s", quickConnectResourceID, actual.QuickConnectID.ValueString(), actual.Adopted, actual.DestroyAdopted)
	}

	deleteResponse := &resource.DeleteResponse{}
	implementation.Delete(context.Background(), resource.DeleteRequest{State: response.State}, deleteResponse)
	if deleteResponse.Diagnostics.HasError() || deleteCalls != 0 {
		t.Fatalf("expected destroy to retain the adopted quick connect; deletes=%d diagnostics=%v", deleteCalls, deleteResponse.Diagnostics)
	}
}

func TestQuickConnectResourceCreateWhenAdoptionFindsNoMatch(t *testing.T) {
	var listCalls, createCalls int
	client := &fakeQuickConnectResourceClient{
		list: func(_ context.Context, input *awsconnect.ListQuickConnectsInput) (*awsconnect.ListQuickConnectsOutput, error) {
			listCalls++
			if aws.ToString(input.InstanceId) != quickConnectResourceInstanceID {
				t.Fatalf("unexpected list instance: %#v", input)
			}
			return &awsconnect.ListQuickConnectsOutput{QuickConnectSummaryList: []connecttypes.QuickConnectSummary{
				{Id: aws.String("other-id"), Name: aws.String("Customer support team")},
			}}, nil
		},
		create: func(_ context.Context, input *awsconnect.CreateQuickConnectInput) (*awsconnect.CreateQuickConnectOutput, error) {
			createCalls++
			if aws.ToString(input.InstanceId) != quickConnectResourceInstanceID || aws.ToString(input.Name) != quickConnectResourceName {
				t.Fatalf("unexpected create identity: %#v", input)
			}
			if input.QuickConnectConfig == nil || input.QuickConnectConfig.QuickConnectType != connecttypes.QuickConnectTypeUser || input.QuickConnectConfig.UserConfig == nil || aws.ToString(input.QuickConnectConfig.UserConfig.UserId) != quickConnectResourceUserID || aws.ToString(input.QuickConnectConfig.UserConfig.ContactFlowId) != quickConnectResourceFlowID {
				t.Fatalf("unexpected create target: %#v", input.QuickConnectConfig)
			}
			return &awsconnect.CreateQuickConnectOutput{QuickConnectId: aws.String(quickConnectResourceID)}, nil
		},
	}
	implementation := &quickConnectResource{client: client}
	model := quickConnectResourceTestModel(true)
	response := &resource.CreateResponse{State: quickConnectResourceState(t, model)}
	implementation.Create(context.Background(), resource.CreateRequest{Plan: quickConnectResourcePlan(t, model)}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected create diagnostics: %v", response.Diagnostics)
	}
	if listCalls != 1 || createCalls != 1 {
		t.Fatalf("expected one adoption lookup followed by one create, got list=%d create=%d", listCalls, createCalls)
	}
	var actual quickConnectResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &actual)...)
	if response.Diagnostics.HasError() {
		t.Fatalf("could not read created state: %v", response.Diagnostics)
	}
	if actual.QuickConnectID.ValueString() != quickConnectResourceID || actual.Adopted.ValueBool() {
		t.Fatalf("expected created identity %q with adopted=false, got id=%q adopted=%s", quickConnectResourceID, actual.QuickConnectID.ValueString(), actual.Adopted)
	}
}

func TestQuickConnectResourceCreateRejectsAmbiguousAdoption(t *testing.T) {
	var listCalls, describeCalls, createCalls int
	client := &fakeQuickConnectResourceClient{
		list: func(_ context.Context, input *awsconnect.ListQuickConnectsInput) (*awsconnect.ListQuickConnectsOutput, error) {
			listCalls++
			if input.NextToken == nil {
				return &awsconnect.ListQuickConnectsOutput{
					QuickConnectSummaryList: []connecttypes.QuickConnectSummary{{Id: aws.String(quickConnectResourceID), Name: aws.String(quickConnectResourceName)}},
					NextToken:               aws.String("page-2"),
				}, nil
			}
			return &awsconnect.ListQuickConnectsOutput{QuickConnectSummaryList: []connecttypes.QuickConnectSummary{
				{Id: aws.String("00000000-0000-0000-0000-000000000105"), Name: aws.String(quickConnectResourceName)},
			}}, nil
		},
		describe: func(context.Context, *awsconnect.DescribeQuickConnectInput) (*awsconnect.DescribeQuickConnectOutput, error) {
			describeCalls++
			return nil, errors.New("unexpected describe for ambiguous adoption")
		},
		create: func(context.Context, *awsconnect.CreateQuickConnectInput) (*awsconnect.CreateQuickConnectOutput, error) {
			createCalls++
			return nil, errors.New("unexpected create for ambiguous adoption")
		},
	}
	implementation := &quickConnectResource{client: client}
	model := quickConnectResourceTestModel(true)
	response := &resource.CreateResponse{State: quickConnectResourceState(t, model)}
	implementation.Create(context.Background(), resource.CreateRequest{Plan: quickConnectResourcePlan(t, model)}, response)
	if !response.Diagnostics.HasError() || response.Diagnostics[0].Summary() != "Ambiguous Quick Connect Adoption" {
		t.Fatalf("expected an ambiguity diagnostic, got %v", response.Diagnostics)
	}
	if listCalls != 2 || describeCalls != 0 || createCalls != 0 {
		t.Fatalf("expected full lookup and no mutation for ambiguity, got list=%d describe=%d create=%d", listCalls, describeCalls, createCalls)
	}
}

func TestQuickConnectResourceCreateRejectsWrongTypeForAdoption(t *testing.T) {
	for _, testCase := range []struct {
		name          string
		summaryType   connecttypes.QuickConnectType
		describedType connecttypes.QuickConnectType
	}{
		{name: "summary reports another type", summaryType: connecttypes.QuickConnectTypeQueue},
		{name: "description confirms another type", describedType: connecttypes.QuickConnectTypeQueue},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var describeCalls, createCalls int
			client := &fakeQuickConnectResourceClient{
				list: func(context.Context, *awsconnect.ListQuickConnectsInput) (*awsconnect.ListQuickConnectsOutput, error) {
					return &awsconnect.ListQuickConnectsOutput{QuickConnectSummaryList: []connecttypes.QuickConnectSummary{{
						Id: aws.String(quickConnectResourceID), Name: aws.String(quickConnectResourceName), QuickConnectType: testCase.summaryType,
					}}}, nil
				},
				describe: func(_ context.Context, input *awsconnect.DescribeQuickConnectInput) (*awsconnect.DescribeQuickConnectOutput, error) {
					describeCalls++
					if aws.ToString(input.QuickConnectId) != quickConnectResourceID {
						t.Fatalf("unexpected description ID: %#v", input)
					}
					return &awsconnect.DescribeQuickConnectOutput{QuickConnect: quickConnectResourceRemote(quickConnectResourceID, quickConnectResourceName, testCase.describedType)}, nil
				},
				create: func(context.Context, *awsconnect.CreateQuickConnectInput) (*awsconnect.CreateQuickConnectOutput, error) {
					createCalls++
					return nil, errors.New("unexpected create for wrong-type quick connect")
				},
			}
			implementation := &quickConnectResource{client: client}
			model := quickConnectResourceTestModel(true)
			response := &resource.CreateResponse{State: quickConnectResourceState(t, model)}
			implementation.Create(context.Background(), resource.CreateRequest{Plan: quickConnectResourcePlan(t, model)}, response)
			if !response.Diagnostics.HasError() || response.Diagnostics[0].Summary() != "Quick Connect Type Mismatch" {
				t.Fatalf("expected wrong-type diagnostic, got %v", response.Diagnostics)
			}
			if createCalls != 0 {
				t.Fatalf("expected no create for wrong-type object, got %d", createCalls)
			}
			if testCase.summaryType != "" && describeCalls != 0 {
				t.Fatalf("expected summary type mismatch to stop before describe, got %d describes", describeCalls)
			}
			if testCase.summaryType == "" && describeCalls != 1 {
				t.Fatalf("expected detail type verification, got %d describes", describeCalls)
			}
		})
	}
}

func TestQuickConnectResourceCreateReportsDuplicateWhenAdoptionIsDisabled(t *testing.T) {
	var listCalls int
	client := &fakeQuickConnectResourceClient{
		list: func(context.Context, *awsconnect.ListQuickConnectsInput) (*awsconnect.ListQuickConnectsOutput, error) {
			listCalls++
			return &awsconnect.ListQuickConnectsOutput{}, nil
		},
		create: func(context.Context, *awsconnect.CreateQuickConnectInput) (*awsconnect.CreateQuickConnectOutput, error) {
			return nil, &connecttypes.DuplicateResourceException{}
		},
	}
	implementation := &quickConnectResource{client: client}
	model := quickConnectResourceTestModel(false)
	response := &resource.CreateResponse{State: quickConnectResourceState(t, model)}
	implementation.Create(context.Background(), resource.CreateRequest{Plan: quickConnectResourcePlan(t, model)}, response)
	if !response.Diagnostics.HasError() || response.Diagnostics[0].Summary() != "Quick Connect Already Exists" {
		t.Fatalf("expected duplicate diagnostic, got %v", response.Diagnostics)
	}
	if listCalls != 0 {
		t.Fatalf("expected adoption lookup to be skipped when disabled, got %d calls", listCalls)
	}
}

func TestQuickConnectResourceDeleteRetainsImportedAndDeletesCreated(t *testing.T) {
	t.Run("imported quick connect is retained", func(t *testing.T) {
		var deleteCalls int
		implementation := &quickConnectResource{client: &fakeQuickConnectResourceClient{
			delete: func(context.Context, *awsconnect.DeleteQuickConnectInput) (*awsconnect.DeleteQuickConnectOutput, error) {
				deleteCalls++
				return &awsconnect.DeleteQuickConnectOutput{}, nil
			},
		}}
		imported := &resource.ImportStateResponse{State: quickConnectResourceState(t, quickConnectResourceTestModel(false))}
		implementation.ImportState(context.Background(), resource.ImportStateRequest{ID: quickConnectResourceInstanceID + ":" + quickConnectResourceID}, imported)
		if imported.Diagnostics.HasError() {
			t.Fatalf("unexpected import diagnostics: %v", imported.Diagnostics)
		}
		var actual quickConnectResourceModel
		imported.Diagnostics.Append(imported.State.Get(context.Background(), &actual)...)
		if imported.Diagnostics.HasError() || !actual.Adopted.ValueBool() || actual.QuickConnectID.ValueString() != quickConnectResourceID || actual.DestroyAdopted.ValueBool() {
			t.Fatalf("unexpected imported ownership state: %#v diagnostics=%v", actual, imported.Diagnostics)
		}
		response := &resource.DeleteResponse{}
		implementation.Delete(context.Background(), resource.DeleteRequest{State: imported.State}, response)
		if response.Diagnostics.HasError() || deleteCalls != 0 {
			t.Fatalf("expected imported quick connect to be retained, deletes=%d diagnostics=%v", deleteCalls, response.Diagnostics)
		}
	})

	t.Run("opted-in adopted quick connect is deleted by its recorded identity", func(t *testing.T) {
		var deleteCalls int
		client := &fakeQuickConnectResourceClient{
			delete: func(_ context.Context, input *awsconnect.DeleteQuickConnectInput) (*awsconnect.DeleteQuickConnectOutput, error) {
				deleteCalls++
				if aws.ToString(input.InstanceId) != quickConnectResourceInstanceID || aws.ToString(input.QuickConnectId) != quickConnectResourceID {
					t.Fatalf("unexpected delete identity: %#v", input)
				}
				return &awsconnect.DeleteQuickConnectOutput{}, nil
			},
		}
		implementation := &quickConnectResource{client: client}
		model := quickConnectResourceTestModel(true)
		model.QuickConnectID = types.StringValue(quickConnectResourceID)
		model.Adopted = types.BoolValue(true)
		model.DestroyAdopted = types.BoolValue(true)
		response := &resource.DeleteResponse{}
		implementation.Delete(context.Background(), resource.DeleteRequest{State: quickConnectResourceState(t, model)}, response)
		if response.Diagnostics.HasError() || deleteCalls != 1 {
			t.Fatalf("expected opted-in adopted quick connect deletion, deletes=%d diagnostics=%v", deleteCalls, response.Diagnostics)
		}
	})

	t.Run("created quick connect is deleted", func(t *testing.T) {
		var deleteCalls int
		client := &fakeQuickConnectResourceClient{
			delete: func(_ context.Context, input *awsconnect.DeleteQuickConnectInput) (*awsconnect.DeleteQuickConnectOutput, error) {
				deleteCalls++
				if aws.ToString(input.InstanceId) != quickConnectResourceInstanceID || aws.ToString(input.QuickConnectId) != quickConnectResourceID {
					t.Fatalf("unexpected delete identity: %#v", input)
				}
				return &awsconnect.DeleteQuickConnectOutput{}, nil
			},
		}
		implementation := &quickConnectResource{client: client}
		model := quickConnectResourceTestModel(false)
		model.QuickConnectID = types.StringValue(quickConnectResourceID)
		model.Adopted = types.BoolValue(false)
		response := &resource.DeleteResponse{}
		implementation.Delete(context.Background(), resource.DeleteRequest{State: quickConnectResourceState(t, model)}, response)
		if response.Diagnostics.HasError() || deleteCalls != 1 {
			t.Fatalf("expected created quick connect to be deleted once, deletes=%d diagnostics=%v", deleteCalls, response.Diagnostics)
		}
	})
}

func TestQuickConnectResourceReadPreservesDestroyAdopted(t *testing.T) {
	var describeCalls int
	client := &fakeQuickConnectResourceClient{
		describe: func(_ context.Context, input *awsconnect.DescribeQuickConnectInput) (*awsconnect.DescribeQuickConnectOutput, error) {
			describeCalls++
			if aws.ToString(input.InstanceId) != quickConnectResourceInstanceID || aws.ToString(input.QuickConnectId) != quickConnectResourceID {
				t.Fatalf("unexpected describe identity: %#v", input)
			}
			return &awsconnect.DescribeQuickConnectOutput{QuickConnect: quickConnectResourceRemote(quickConnectResourceID, quickConnectResourceName, connecttypes.QuickConnectTypeUser)}, nil
		},
	}
	implementation := &quickConnectResource{client: client}
	model := quickConnectResourceTestModel(true)
	model.QuickConnectID = types.StringValue(quickConnectResourceID)
	model.Adopted = types.BoolValue(true)
	model.DestroyAdopted = types.BoolValue(true)
	state := quickConnectResourceState(t, model)
	response := &resource.ReadResponse{State: state}
	implementation.Read(context.Background(), resource.ReadRequest{State: state}, response)
	if response.Diagnostics.HasError() || describeCalls != 1 {
		t.Fatalf("expected one successful refresh, describes=%d diagnostics=%v", describeCalls, response.Diagnostics)
	}
	var refreshed quickConnectResourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &refreshed)...)
	if response.Diagnostics.HasError() || !refreshed.Adopted.ValueBool() || !refreshed.DestroyAdopted.ValueBool() {
		t.Fatalf("expected refresh to preserve adopted ownership opt-in, adopted=%s destroy_adopted=%s diagnostics=%v", refreshed.Adopted, refreshed.DestroyAdopted, response.Diagnostics)
	}
}

func quickConnectResourceTestModel(adoptExisting bool) quickConnectResourceModel {
	return quickConnectResourceModel{
		InstanceID:     types.StringValue(quickConnectResourceInstanceID),
		QuickConnectID: types.StringUnknown(),
		Name:           types.StringValue(quickConnectResourceName),
		Description:    types.StringNull(),
		Type:           types.StringValue("USER"),
		Config: types.ObjectValueMust(quickConnectConfigAttributeTypes, map[string]attr.Value{
			"user_id":         types.StringValue(quickConnectResourceUserID),
			"queue_id":        types.StringNull(),
			"phone_number":    types.StringNull(),
			"contact_flow_id": types.StringValue(quickConnectResourceFlowID),
		}),
		Tags:           types.MapNull(types.StringType),
		TagsAll:        types.MapUnknown(types.StringType),
		AdoptExisting:  types.BoolValue(adoptExisting),
		Adopted:        types.BoolUnknown(),
		DestroyAdopted: types.BoolValue(false),
	}
}

func quickConnectResourceRemote(id, name string, quickConnectType connecttypes.QuickConnectType) *connecttypes.QuickConnect {
	remote := &connecttypes.QuickConnect{
		QuickConnectId:     aws.String(id),
		Name:               aws.String(name),
		QuickConnectConfig: &connecttypes.QuickConnectConfig{QuickConnectType: quickConnectType},
	}
	if quickConnectType == connecttypes.QuickConnectTypeUser {
		remote.QuickConnectConfig.UserConfig = &connecttypes.UserQuickConnectConfig{
			UserId:        aws.String(quickConnectResourceUserID),
			ContactFlowId: aws.String(quickConnectResourceFlowID),
		}
	}
	return remote
}

func quickConnectResourcePlan(t *testing.T, model quickConnectResourceModel) tfsdk.Plan {
	return tfsdk.Plan(quickConnectResourceState(t, model))
}

func quickConnectResourceState(t *testing.T, model quickConnectResourceModel) tfsdk.State {
	t.Helper()
	response := &resource.SchemaResponse{}
	(&quickConnectResource{}).Schema(context.Background(), resource.SchemaRequest{}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected quick-connect schema diagnostics: %v", response.Diagnostics)
	}
	rootAttributes := make(map[string]attr.Type, len(response.Schema.Attributes))
	for name, attribute := range response.Schema.Attributes {
		rootAttributes[name] = attribute.GetType()
	}
	var value attr.Value
	diagnostics := tfsdk.ValueFrom(context.Background(), model, types.ObjectType{AttrTypes: rootAttributes}, &value)
	if diagnostics.HasError() {
		t.Fatalf("unexpected quick-connect model conversion diagnostics: %v", diagnostics)
	}
	raw, err := value.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("unexpected quick-connect state conversion error: %v", err)
	}
	return tfsdk.State{Raw: raw, Schema: response.Schema}
}
