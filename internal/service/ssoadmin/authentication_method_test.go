package ssoadmin

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsssoadmin "github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	awsssoadmintypes "github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const authenticationMethodTestApplicationARN = "arn:aws:sso::123456789012:application/ins-1234567890abcdef/apl-1234567890abcdef"

type authenticationMethodTestClient struct {
	method      awsssoadmintypes.AuthenticationMethod
	getErr      error
	putErr      error
	deleteErr   error
	getCalls    []*awsssoadmin.GetApplicationAuthenticationMethodInput
	putCalls    []*awsssoadmin.PutApplicationAuthenticationMethodInput
	deleteCalls []*awsssoadmin.DeleteApplicationAuthenticationMethodInput
}

func (f *authenticationMethodTestClient) GetApplicationAuthenticationMethod(_ context.Context, input *awsssoadmin.GetApplicationAuthenticationMethodInput, _ ...func(*awsssoadmin.Options)) (*awsssoadmin.GetApplicationAuthenticationMethodOutput, error) {
	f.getCalls = append(f.getCalls, input)
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.method == nil {
		return nil, &awsssoadmintypes.ResourceNotFoundException{}
	}
	return &awsssoadmin.GetApplicationAuthenticationMethodOutput{AuthenticationMethod: f.method}, nil
}

func (f *authenticationMethodTestClient) PutApplicationAuthenticationMethod(_ context.Context, input *awsssoadmin.PutApplicationAuthenticationMethodInput, _ ...func(*awsssoadmin.Options)) (*awsssoadmin.PutApplicationAuthenticationMethodOutput, error) {
	f.putCalls = append(f.putCalls, input)
	if f.putErr != nil {
		return nil, f.putErr
	}
	f.method = input.AuthenticationMethod
	return &awsssoadmin.PutApplicationAuthenticationMethodOutput{}, nil
}

func (f *authenticationMethodTestClient) DeleteApplicationAuthenticationMethod(_ context.Context, input *awsssoadmin.DeleteApplicationAuthenticationMethodInput, _ ...func(*awsssoadmin.Options)) (*awsssoadmin.DeleteApplicationAuthenticationMethodOutput, error) {
	f.deleteCalls = append(f.deleteCalls, input)
	if f.deleteErr != nil {
		return nil, f.deleteErr
	}
	f.method = nil
	return &awsssoadmin.DeleteApplicationAuthenticationMethodOutput{}, nil
}

func TestApplicationAuthenticationMethodCreatePrecheck(t *testing.T) {
	const policy = `{"Version":"2012-10-17","Statement":[]}`

	t.Run("creates after not found", func(t *testing.T) {
		client := &authenticationMethodTestClient{}
		implementation := &applicationAuthenticationMethodResource{client: client}
		plan := authenticationMethodTestPlan(t, authenticationMethodTestModel(policy))
		response := &resource.CreateResponse{State: authenticationMethodTestEmptyState(t)}

		implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, response)

		if response.Diagnostics.HasError() {
			t.Fatalf("create returned diagnostics: %v", response.Diagnostics)
		}
		if len(client.getCalls) != 1 || len(client.putCalls) != 1 {
			t.Fatalf("expected one existence check and one put, got get=%d put=%d", len(client.getCalls), len(client.putCalls))
		}
		authenticationMethodTestAssertIAMInput(t, client.getCalls[0].ApplicationArn, client.getCalls[0].AuthenticationMethodType)
		authenticationMethodTestAssertIAMPut(t, client.putCalls[0], authenticationMethodTestApplicationARN, policy)
	})

	t.Run("requires import when method exists", func(t *testing.T) {
		client := &authenticationMethodTestClient{method: authenticationMethodTestRemoteMethod(t, policy)}
		implementation := &applicationAuthenticationMethodResource{client: client}
		plan := authenticationMethodTestPlan(t, authenticationMethodTestModel(policy))
		response := &resource.CreateResponse{State: authenticationMethodTestEmptyState(t)}

		implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, response)

		if !response.Diagnostics.HasError() || len(response.Diagnostics.Errors()) != 1 {
			t.Fatalf("expected one import-required diagnostic, got %v", response.Diagnostics)
		}
		if response.Diagnostics.Errors()[0].Summary() != "IAM Authentication Method Already Exists" {
			t.Fatalf("unexpected diagnostic: %v", response.Diagnostics)
		}
		if len(client.getCalls) != 1 || len(client.putCalls) != 0 {
			t.Fatalf("existing method must not be overwritten, got get=%d put=%d", len(client.getCalls), len(client.putCalls))
		}
	})

	t.Run("does not write after failed precheck", func(t *testing.T) {
		client := &authenticationMethodTestClient{getErr: errors.New("request failed")}
		implementation := &applicationAuthenticationMethodResource{client: client}
		plan := authenticationMethodTestPlan(t, authenticationMethodTestModel(policy))
		response := &resource.CreateResponse{State: authenticationMethodTestEmptyState(t)}

		implementation.Create(context.Background(), resource.CreateRequest{Plan: plan}, response)

		if !response.Diagnostics.HasError() || len(client.getCalls) != 1 || len(client.putCalls) != 0 {
			t.Fatalf("failed precheck must stop before put, got diagnostics=%v get=%d put=%d", response.Diagnostics, len(client.getCalls), len(client.putCalls))
		}
	})
}

func TestApplicationAuthenticationMethodImportReadUpdateDelete(t *testing.T) {
	const (
		initialPolicy = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"sso-oauth:CreateTokenWithIAM","Resource":"*"}]}`
		updatedPolicy = `{"Version":"2012-10-17","Statement":[{"Effect":"Deny","Action":"sso-oauth:CreateTokenWithIAM","Resource":"*"}]}`
	)
	client := &authenticationMethodTestClient{method: authenticationMethodTestRemoteMethod(t, initialPolicy)}
	implementation := &applicationAuthenticationMethodResource{client: client}
	importable, ok := any(implementation).(resource.ResourceWithImportState)
	if !ok {
		t.Fatal("application authentication method must support import")
	}

	imported := &resource.ImportStateResponse{State: authenticationMethodTestEmptyState(t)}
	importable.ImportState(context.Background(), resource.ImportStateRequest{ID: authenticationMethodTestApplicationARN}, imported)
	if imported.Diagnostics.HasError() {
		t.Fatalf("import returned diagnostics: %v", imported.Diagnostics)
	}
	importedModel := authenticationMethodTestReadModel(t, imported.State)
	if importedModel.ApplicationARN.ValueString() != authenticationMethodTestApplicationARN || !importedModel.IAM.IsNull() {
		t.Fatalf("import should populate only application ARN, got %#v", importedModel)
	}
	if len(client.getCalls) != 0 || len(client.putCalls) != 0 || len(client.deleteCalls) != 0 {
		t.Fatalf("import must not call AWS, got get=%d put=%d delete=%d", len(client.getCalls), len(client.putCalls), len(client.deleteCalls))
	}

	read := &resource.ReadResponse{State: imported.State}
	implementation.Read(context.Background(), resource.ReadRequest{State: imported.State}, read)
	if read.Diagnostics.HasError() {
		t.Fatalf("read after import returned diagnostics: %v", read.Diagnostics)
	}
	actual := authenticationMethodTestReadModel(t, read.State)
	equivalent, err := equivalentIAMPolicies(authenticationMethodTestReadPolicy(t, actual.IAM), initialPolicy)
	if err != nil || !equivalent {
		t.Fatalf("read did not hydrate imported policy, got %#v", actual)
	}
	if len(client.getCalls) != 1 || len(client.putCalls) != 0 {
		t.Fatalf("read after import should only get the method, got get=%d put=%d", len(client.getCalls), len(client.putCalls))
	}
	authenticationMethodTestAssertIAMInput(t, client.getCalls[0].ApplicationArn, client.getCalls[0].AuthenticationMethodType)

	updated := authenticationMethodTestModel(updatedPolicy)
	update := &resource.UpdateResponse{State: read.State}
	implementation.Update(context.Background(), resource.UpdateRequest{
		Plan:  authenticationMethodTestPlan(t, updated),
		State: read.State,
	}, update)
	if update.Diagnostics.HasError() {
		t.Fatalf("update returned diagnostics: %v", update.Diagnostics)
	}
	if len(client.putCalls) != 1 {
		t.Fatalf("expected one in-place put, got %d", len(client.putCalls))
	}
	authenticationMethodTestAssertIAMPut(t, client.putCalls[0], authenticationMethodTestApplicationARN, updatedPolicy)
	if actual := authenticationMethodTestReadModel(t, update.State); authenticationMethodTestReadPolicy(t, actual.IAM) != updatedPolicy {
		t.Fatalf("update did not retain planned policy, got %q", authenticationMethodTestReadPolicy(t, actual.IAM))
	}

	deleted := &resource.DeleteResponse{}
	implementation.Delete(context.Background(), resource.DeleteRequest{State: update.State}, deleted)
	if deleted.Diagnostics.HasError() {
		t.Fatalf("delete returned diagnostics: %v", deleted.Diagnostics)
	}
	if len(client.deleteCalls) != 1 {
		t.Fatalf("expected one delete, got %d", len(client.deleteCalls))
	}
	authenticationMethodTestAssertIAMInput(t, client.deleteCalls[0].ApplicationArn, client.deleteCalls[0].AuthenticationMethodType)
	if aws.ToString(client.deleteCalls[0].ApplicationArn) != authenticationMethodTestApplicationARN {
		t.Fatalf("delete used the wrong application ARN: %#v", client.deleteCalls[0])
	}
}

func TestApplicationAuthenticationMethodReadPreservesFormattingAndDetectsDrift(t *testing.T) {
	const (
		priorPolicy   = "{\n  \"Statement\": [],\n  \"Version\": \"2012-10-17\"\n}"
		remotePolicy  = `{"Version":"2012-10-17","Statement":[]}`
		driftedPolicy = `{"Version":"2012-10-17","Statement":[{"Effect":"Deny","Action":"sso-oauth:CreateTokenWithIAM","Resource":"*"}]}`
	)
	client := &authenticationMethodTestClient{method: authenticationMethodTestRemoteMethod(t, remotePolicy)}
	implementation := &applicationAuthenticationMethodResource{client: client}
	state := authenticationMethodTestState(t, authenticationMethodTestModel(priorPolicy))

	read := &resource.ReadResponse{State: state}
	implementation.Read(context.Background(), resource.ReadRequest{State: state}, read)
	if read.Diagnostics.HasError() {
		t.Fatalf("formatting-only read returned diagnostics: %v", read.Diagnostics)
	}
	actual := authenticationMethodTestReadModel(t, read.State)
	if got := authenticationMethodTestReadPolicy(t, actual.IAM); got != priorPolicy {
		t.Fatalf("formatting-only remote difference should preserve policy text: got %q, want %q", got, priorPolicy)
	}

	client.method = authenticationMethodTestRemoteMethod(t, driftedPolicy)
	drifted := &resource.ReadResponse{State: read.State}
	implementation.Read(context.Background(), resource.ReadRequest{State: read.State}, drifted)
	if drifted.Diagnostics.HasError() {
		t.Fatalf("drift read returned diagnostics: %v", drifted.Diagnostics)
	}
	actual = authenticationMethodTestReadModel(t, drifted.State)
	gotPolicy := authenticationMethodTestReadPolicy(t, actual.IAM)
	equivalent, err := equivalentIAMPolicies(gotPolicy, driftedPolicy)
	if err != nil || !equivalent || gotPolicy == priorPolicy {
		t.Fatalf("semantic remote policy drift was not reflected in state: got %q, equivalent=%t err=%v", gotPolicy, equivalent, err)
	}

	client.method = nil
	missing := &resource.ReadResponse{State: drifted.State}
	implementation.Read(context.Background(), resource.ReadRequest{State: drifted.State}, missing)
	if missing.Diagnostics.HasError() || !missing.State.Raw.IsNull() {
		t.Fatalf("read should remove externally deleted method from state, diagnostics=%v raw=%v", missing.Diagnostics, missing.State.Raw)
	}
}

func TestIAMActorPolicyValidationAndPlanFormatting(t *testing.T) {
	valid := []string{
		`{}`,
		`{"Version":"2012-10-17","Statement":[]}`,
	}
	invalid := []string{
		``,
		`[]`,
		`{"Statement":[]} {}`,
		`{"Statement":`,
	}
	for _, raw := range valid {
		response := &validator.StringResponse{}
		iamActorPolicyValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("actor_policy"),
			ConfigValue: types.StringValue(raw),
		}, response)
		if response.Diagnostics.HasError() {
			t.Errorf("valid policy %q returned diagnostics: %v", raw, response.Diagnostics)
		}
	}
	for _, raw := range invalid {
		response := &validator.StringResponse{}
		iamActorPolicyValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("actor_policy"),
			ConfigValue: types.StringValue(raw),
		}, response)
		if !response.Diagnostics.HasError() {
			t.Errorf("invalid policy %q should be rejected", raw)
		}
	}

	prior := "{\n  \"Statement\": [],\n  \"Version\": \"2012-10-17\"\n}"
	formatted := `{"Version":"2012-10-17","Statement":[]}`
	response := &planmodifier.StringResponse{PlanValue: types.StringValue(formatted)}
	iamActorPolicyPlanModifier{}.PlanModifyString(context.Background(), planmodifier.StringRequest{
		StateValue: types.StringValue(prior),
		PlanValue:  types.StringValue(formatted),
	}, response)
	if response.Diagnostics.HasError() || response.PlanValue.ValueString() != prior {
		t.Fatalf("formatting-only plan should retain prior text, got %q diagnostics=%v", response.PlanValue.ValueString(), response.Diagnostics)
	}

	changed := `{"Version":"2012-10-17","Statement":[{"Effect":"Deny"}]}`
	response = &planmodifier.StringResponse{PlanValue: types.StringValue(changed)}
	iamActorPolicyPlanModifier{}.PlanModifyString(context.Background(), planmodifier.StringRequest{
		StateValue: types.StringValue(prior),
		PlanValue:  types.StringValue(changed),
	}, response)
	if response.Diagnostics.HasError() || response.PlanValue.ValueString() != changed {
		t.Fatalf("semantic policy change should remain in the plan, got %q diagnostics=%v", response.PlanValue.ValueString(), response.Diagnostics)
	}
}

func authenticationMethodTestRemoteMethod(t *testing.T, policy string) awsssoadmintypes.AuthenticationMethod {
	t.Helper()
	document, err := iamPolicyDocument(policy)
	if err != nil {
		t.Fatalf("could not construct remote policy: %v", err)
	}
	return &awsssoadmintypes.AuthenticationMethodMemberIam{
		Value: awsssoadmintypes.IamAuthenticationMethod{ActorPolicy: document},
	}
}

func authenticationMethodTestAssertIAMPut(t *testing.T, input *awsssoadmin.PutApplicationAuthenticationMethodInput, applicationARN, policy string) {
	t.Helper()
	if input == nil || aws.ToString(input.ApplicationArn) != applicationARN || input.AuthenticationMethodType != awsssoadmintypes.AuthenticationMethodTypeIam {
		t.Fatalf("unexpected IAM put request: %#v", input)
	}
	iam, ok := input.AuthenticationMethod.(*awsssoadmintypes.AuthenticationMethodMemberIam)
	if !ok || iam == nil || iam.Value.ActorPolicy == nil {
		t.Fatalf("put request did not carry an IAM actor policy: %#v", input.AuthenticationMethod)
	}
	encoded, err := iam.Value.ActorPolicy.MarshalSmithyDocument()
	if err != nil {
		t.Fatalf("could not decode put policy: %v", err)
	}
	equivalent, err := equivalentIAMPolicies(string(encoded), policy)
	if err != nil || !equivalent {
		t.Fatalf("put policy differed from plan: got %s want %s, equivalent=%t err=%v", encoded, policy, equivalent, err)
	}
}

func authenticationMethodTestAssertIAMInput(t *testing.T, applicationARN *string, methodType awsssoadmintypes.AuthenticationMethodType) {
	t.Helper()
	if aws.ToString(applicationARN) != authenticationMethodTestApplicationARN || methodType != awsssoadmintypes.AuthenticationMethodTypeIam {
		t.Fatalf("unexpected IAM method request: application_arn=%q method_type=%q", aws.ToString(applicationARN), methodType)
	}
}

func authenticationMethodTestModel(policy string) applicationAuthenticationMethodModel {
	iam, _ := iamObjectValue(policy)
	return applicationAuthenticationMethodModel{ApplicationARN: types.StringValue(authenticationMethodTestApplicationARN), IAM: iam}
}

func authenticationMethodTestPlan(t *testing.T, model applicationAuthenticationMethodModel) tfsdk.Plan {
	return tfsdk.Plan(authenticationMethodTestState(t, model))
}

func authenticationMethodTestState(t *testing.T, model applicationAuthenticationMethodModel) tfsdk.State {
	t.Helper()
	response := &resource.SchemaResponse{}
	(&applicationAuthenticationMethodResource{}).Schema(context.Background(), resource.SchemaRequest{}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected authentication method schema diagnostics: %v", response.Diagnostics)
	}
	rootAttributes := make(map[string]attr.Type, len(response.Schema.Attributes))
	for name, attribute := range response.Schema.Attributes {
		rootAttributes[name] = attribute.GetType()
	}
	var value attr.Value
	diagnostics := tfsdk.ValueFrom(context.Background(), model, types.ObjectType{AttrTypes: rootAttributes}, &value)
	if diagnostics.HasError() {
		t.Fatalf("unexpected authentication method model conversion diagnostics: %v", diagnostics)
	}
	raw, err := value.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("unexpected authentication method state conversion error: %v", err)
	}
	return tfsdk.State{Raw: raw, Schema: response.Schema}
}

func authenticationMethodTestEmptyState(t *testing.T) tfsdk.State {
	return authenticationMethodTestState(t, applicationAuthenticationMethodModel{
		ApplicationARN: types.StringNull(),
		IAM:            types.ObjectNull(map[string]attr.Type{"actor_policy": types.StringType}),
	})
}

func authenticationMethodTestReadModel(t *testing.T, state tfsdk.State) applicationAuthenticationMethodModel {
	t.Helper()
	var model applicationAuthenticationMethodModel
	diagnostics := state.Get(context.Background(), &model)
	if diagnostics.HasError() {
		t.Fatalf("could not read authentication method state: %v", diagnostics)
	}
	return model
}

func authenticationMethodTestReadPolicy(t *testing.T, iam types.Object) string {
	t.Helper()
	var model iamAuthenticationMethodModel
	diagnostics := iam.As(context.Background(), &model, basetypes.ObjectAsOptions{})
	if diagnostics.HasError() {
		t.Fatalf("could not read IAM method state: %v", diagnostics)
	}
	return model.ActorPolicy.ValueString()
}
