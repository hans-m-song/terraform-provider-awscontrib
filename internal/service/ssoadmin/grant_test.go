package ssoadmin

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	sdktypes "github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const grantTestApplicationARN = "arn:aws:sso::123456789012:application/ins-1234567890abcdef/apl-1234567890abcdef"

type grantTestClient struct {
	getError    error
	remote      map[sdktypes.GrantType]sdktypes.Grant
	getCalls    []*ssoadmin.GetApplicationGrantInput
	putCalls    []*ssoadmin.PutApplicationGrantInput
	deleteCalls []*ssoadmin.DeleteApplicationGrantInput
	listCalls   []*ssoadmin.ListApplicationGrantsInput
	listFunc    func(*ssoadmin.ListApplicationGrantsInput) (*ssoadmin.ListApplicationGrantsOutput, error)
	putErrorAt  int
	putError    error
}

func newGrantTestClient() *grantTestClient {
	return &grantTestClient{remote: make(map[sdktypes.GrantType]sdktypes.Grant)}
}

func (f *grantTestClient) GetApplicationGrant(_ context.Context, input *ssoadmin.GetApplicationGrantInput, _ ...func(*ssoadmin.Options)) (*ssoadmin.GetApplicationGrantOutput, error) {
	f.getCalls = append(f.getCalls, input)
	if f.getError != nil {
		return nil, f.getError
	}
	grant, ok := f.remote[input.GrantType]
	if !ok {
		return nil, &sdktypes.ResourceNotFoundException{}
	}
	return &ssoadmin.GetApplicationGrantOutput{Grant: grant}, nil
}

func (f *grantTestClient) PutApplicationGrant(_ context.Context, input *ssoadmin.PutApplicationGrantInput, _ ...func(*ssoadmin.Options)) (*ssoadmin.PutApplicationGrantOutput, error) {
	f.putCalls = append(f.putCalls, input)
	if f.putErrorAt > 0 && len(f.putCalls) == f.putErrorAt {
		return nil, f.putError
	}
	if f.remote == nil {
		f.remote = make(map[sdktypes.GrantType]sdktypes.Grant)
	}
	f.remote[input.GrantType] = input.Grant
	return &ssoadmin.PutApplicationGrantOutput{}, nil
}

func (f *grantTestClient) DeleteApplicationGrant(_ context.Context, input *ssoadmin.DeleteApplicationGrantInput, _ ...func(*ssoadmin.Options)) (*ssoadmin.DeleteApplicationGrantOutput, error) {
	f.deleteCalls = append(f.deleteCalls, input)
	delete(f.remote, input.GrantType)
	return &ssoadmin.DeleteApplicationGrantOutput{}, nil
}

func (f *grantTestClient) ListApplicationGrants(_ context.Context, input *ssoadmin.ListApplicationGrantsInput, _ ...func(*ssoadmin.Options)) (*ssoadmin.ListApplicationGrantsOutput, error) {
	snapshot := *input
	f.listCalls = append(f.listCalls, &snapshot)
	if f.listFunc != nil {
		return f.listFunc(input)
	}
	items := make([]sdktypes.GrantItem, 0, len(f.remote))
	for _, kind := range grantOrder {
		if grant, ok := f.remote[kind]; ok {
			items = append(items, sdktypes.GrantItem{GrantType: kind, Grant: grant})
		}
	}
	return &ssoadmin.ListApplicationGrantsOutput{Grants: items}, nil
}

func grantTestSchema(t *testing.T, implementation resource.Resource) resourceschema.Schema {
	t.Helper()
	response := &resource.SchemaResponse{}
	implementation.Schema(context.Background(), resource.SchemaRequest{}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("resource schema returned diagnostics: %v", response.Diagnostics)
	}
	return response.Schema
}

func grantTestValue(t *testing.T, schema resourceschema.Schema, model grantModel) tfsdk.State {
	t.Helper()
	attributeTypes := make(map[string]attr.Type, len(schema.Attributes))
	for name, attribute := range schema.Attributes {
		attributeTypes[name] = attribute.GetType()
	}
	var value attr.Value
	diagnostics := tfsdk.ValueFrom(context.Background(), model, types.ObjectType{AttrTypes: attributeTypes}, &value)
	if diagnostics.HasError() {
		t.Fatalf("grant model conversion returned diagnostics: %v", diagnostics)
	}
	raw, err := value.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("grant model conversion failed: %v", err)
	}
	return tfsdk.State{Raw: raw, Schema: schema}
}

func grantTestPlan(t *testing.T, schema resourceschema.Schema, model grantModel) tfsdk.Plan {
	return tfsdk.Plan(grantTestValue(t, schema, model))
}

func grantTestState(t *testing.T, schema resourceschema.Schema, model grantModel) tfsdk.State {
	return grantTestValue(t, schema, model)
}

func grantTestCode(uris ...string) *authorizationCode {
	return &authorizationCode{RedirectURIs: uris}
}

func grantTestModel(code *authorizationCode, refresh, exchange *bool) grantModel {
	return grantModel{
		ARN:               types.StringValue(grantTestApplicationARN),
		AuthorizationCode: code,
		RefreshToken:      refresh,
		TokenExchange:     exchange,
	}
}

func grantTestBool(value bool) *bool {
	return aws.Bool(value)
}

func readGrantTestModel(t *testing.T, state tfsdk.State) grantModel {
	t.Helper()
	var model grantModel
	diagnostics := state.Get(context.Background(), &model)
	if diagnostics.HasError() {
		t.Fatalf("grant state decode returned diagnostics: %v", diagnostics)
	}
	return model
}

func TestApplicationGrantCreateUpdateAndReadTrackGrantDrift(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	implementation := &applicationGrantResource{client: client}
	schema := grantTestSchema(t, implementation)
	initial := grantTestModel(grantTestCode("https://b.example/callback", "https://a.example/callback"), nil, nil)

	created := &resource.CreateResponse{State: grantTestState(t, schema, grantModel{ARN: types.StringNull()})}
	implementation.Create(ctx, resource.CreateRequest{Plan: grantTestPlan(t, schema, initial)}, created)
	if created.Diagnostics.HasError() {
		t.Fatalf("create returned diagnostics: %v", created.Diagnostics)
	}
	if len(client.getCalls) != 1 || len(client.putCalls) != 1 {
		t.Fatalf("expected one existence check and one write, got get=%d put=%d", len(client.getCalls), len(client.putCalls))
	}
	if client.getCalls[0].GrantType != sdktypes.GrantTypeAuthorizationCode || client.putCalls[0].GrantType != sdktypes.GrantTypeAuthorizationCode {
		t.Fatalf("create used an unexpected grant type: get=%s put=%s", client.getCalls[0].GrantType, client.putCalls[0].GrantType)
	}

	read := &resource.ReadResponse{State: created.State}
	implementation.Read(ctx, resource.ReadRequest{State: created.State}, read)
	if read.Diagnostics.HasError() {
		t.Fatalf("read returned diagnostics: %v", read.Diagnostics)
	}
	if got := readGrantTestModel(t, read.State).AuthorizationCode.RedirectURIs; !reflect.DeepEqual(got, []string{"https://a.example/callback", "https://b.example/callback"}) {
		t.Fatalf("read did not normalize unordered redirect URIs: %v", got)
	}

	updated := grantTestModel(grantTestCode("https://c.example/callback"), nil, nil)
	update := &resource.UpdateResponse{State: read.State}
	implementation.Update(ctx, resource.UpdateRequest{State: read.State, Plan: grantTestPlan(t, schema, updated)}, update)
	if update.Diagnostics.HasError() {
		t.Fatalf("update returned diagnostics: %v", update.Diagnostics)
	}
	if len(client.putCalls) != 2 || client.putCalls[1].GrantType != sdktypes.GrantTypeAuthorizationCode {
		t.Fatalf("expected one in-place authorization code update, puts=%#v", client.putCalls)
	}

	client.remote[sdktypes.GrantTypeAuthorizationCode] = &sdktypes.GrantMemberAuthorizationCode{Value: sdktypes.AuthorizationCodeGrant{RedirectUris: []string{"https://external.example/callback"}}}
	drifted := &resource.ReadResponse{State: update.State}
	implementation.Read(ctx, resource.ReadRequest{State: update.State}, drifted)
	if drifted.Diagnostics.HasError() {
		t.Fatalf("read after external change returned diagnostics: %v", drifted.Diagnostics)
	}
	if got := readGrantTestModel(t, drifted.State).AuthorizationCode.RedirectURIs; !reflect.DeepEqual(got, []string{"https://external.example/callback"}) {
		t.Fatalf("read did not expose remote drift: %v", got)
	}

	delete(client.remote, sdktypes.GrantTypeAuthorizationCode)
	missing := &resource.ReadResponse{State: drifted.State}
	implementation.Read(ctx, resource.ReadRequest{State: drifted.State}, missing)
	if missing.Diagnostics.HasError() || !missing.State.Raw.IsNull() {
		t.Fatalf("read did not remove state for an externally deleted grant: raw=%v diagnostics=%v", missing.State.Raw, missing.Diagnostics)
	}
}

func TestApplicationGrantCreateRejectsExistingGrant(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	client.remote[sdktypes.GrantTypeRefreshToken] = &sdktypes.GrantMemberRefreshToken{}
	implementation := &applicationGrantResource{client: client}
	schema := grantTestSchema(t, implementation)
	plan := grantTestModel(nil, grantTestBool(true), nil)
	response := &resource.CreateResponse{State: grantTestState(t, schema, grantModel{ARN: types.StringNull()})}

	implementation.Create(ctx, resource.CreateRequest{Plan: grantTestPlan(t, schema, plan)}, response)

	if !response.Diagnostics.HasError() || len(client.getCalls) != 1 || len(client.putCalls) != 0 {
		t.Fatalf("expected an existing grant precheck to stop writes, diagnostics=%v get=%d put=%d", response.Diagnostics, len(client.getCalls), len(client.putCalls))
	}
	if _, ok := client.remote[sdktypes.GrantTypeRefreshToken]; !ok {
		t.Fatal("precheck changed the existing remote grant")
	}
}

func TestApplicationGrantImportReadsAndDeletesOnlySelectedType(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	client.remote[sdktypes.GrantTypeAuthorizationCode] = &sdktypes.GrantMemberAuthorizationCode{Value: sdktypes.AuthorizationCodeGrant{RedirectUris: []string{"https://app.example/callback"}}}
	client.remote[sdktypes.GrantTypeRefreshToken] = &sdktypes.GrantMemberRefreshToken{}
	implementation := &applicationGrantResource{client: client}
	schema := grantTestSchema(t, implementation)
	importable, ok := any(implementation).(resource.ResourceWithImportState)
	if !ok {
		t.Fatal("application grant resource must support import")
	}
	response := &resource.ImportStateResponse{State: grantTestState(t, schema, grantModel{ARN: types.StringNull()})}
	importable.ImportState(ctx, resource.ImportStateRequest{ID: grantTestApplicationARN + "," + string(sdktypes.GrantTypeRefreshToken)}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("import returned diagnostics: %v", response.Diagnostics)
	}
	if len(client.getCalls) != 1 || client.getCalls[0].GrantType != sdktypes.GrantTypeRefreshToken || len(client.putCalls) != 0 {
		t.Fatalf("import should read the selected type without writing: get=%#v put=%d", client.getCalls, len(client.putCalls))
	}
	if model := readGrantTestModel(t, response.State); model.kind() != sdktypes.GrantTypeRefreshToken || !aws.ToBool(model.RefreshToken) {
		t.Fatalf("import did not populate the selected refresh token grant: %#v", model)
	}

	deleted := &resource.DeleteResponse{}
	implementation.Delete(ctx, resource.DeleteRequest{State: response.State}, deleted)
	if deleted.Diagnostics.HasError() || len(client.deleteCalls) != 1 || client.deleteCalls[0].GrantType != sdktypes.GrantTypeRefreshToken {
		t.Fatalf("delete did not remove only the imported grant: diagnostics=%v calls=%#v", deleted.Diagnostics, client.deleteCalls)
	}
	if _, ok := client.remote[sdktypes.GrantTypeAuthorizationCode]; !ok {
		t.Fatal("delete removed an unrelated authorization code grant")
	}
	if _, ok := client.remote[sdktypes.GrantTypeRefreshToken]; ok {
		t.Fatal("delete retained the imported refresh token grant")
	}
}

func TestApplicationGrantTypeChangeRequiresReplacement(t *testing.T) {
	ctx := context.Background()
	implementation := &applicationGrantResource{}
	schema := grantTestSchema(t, NewApplicationGrantResource())
	prior := grantTestState(t, schema, grantTestModel(grantTestCode("https://app.example/callback"), nil, nil))
	planned := grantTestPlan(t, schema, grantTestModel(nil, grantTestBool(true), nil))
	response := &resource.ModifyPlanResponse{}

	implementation.ModifyPlan(ctx, resource.ModifyPlanRequest{State: prior, Plan: planned}, response)

	if response.Diagnostics.HasError() || len(response.RequiresReplace) != 1 {
		t.Fatalf("expected a grant type change to require replacement, paths=%v diagnostics=%v", response.RequiresReplace, response.Diagnostics)
	}
}

func TestApplicationGrantCreateReportsPrecheckErrorsWithoutWriting(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	client.getError = errors.New("lookup unavailable")
	implementation := &applicationGrantResource{client: client}
	schema := grantTestSchema(t, implementation)
	response := &resource.CreateResponse{State: grantTestState(t, schema, grantModel{ARN: types.StringNull()})}
	implementation.Create(ctx, resource.CreateRequest{
		Plan: grantTestPlan(t, schema, grantTestModel(nil, grantTestBool(true), nil)),
	}, response)
	if !response.Diagnostics.HasError() || len(client.putCalls) != 0 {
		t.Fatalf("expected a failed existence check to prevent writes, diagnostics=%v puts=%d", response.Diagnostics, len(client.putCalls))
	}
}

func TestApplicationGrantSelection(t *testing.T) {
	r := &applicationGrantResource{}
	schema := grantTestSchema(t, r)
	for _, tc := range []struct {
		name    string
		model   grantModel
		invalid bool
	}{
		{"none", grantTestModel(nil, nil, nil), true},
		{"two", grantTestModel(nil, aws.Bool(true), aws.Bool(true)), true},
		{"false", grantTestModel(nil, nil, aws.Bool(false)), true},
		{"exchange", grantTestModel(nil, nil, aws.Bool(true)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tfsdk.Config(grantTestValue(t, schema, tc.model))
			resp := &resource.ValidateConfigResponse{}
			r.ValidateConfig(t.Context(), resource.ValidateConfigRequest{Config: cfg}, resp)
			if resp.Diagnostics.HasError() != tc.invalid {
				t.Fatalf("expected invalid=%t, got %v", tc.invalid, resp.Diagnostics)
			}
		})
	}
}

func TestApplicationGrantJWTIssuerReadback(t *testing.T) {
	client := newGrantTestClient()
	r := &applicationGrantResource{client: client}
	schema := grantTestSchema(t, r)
	const issuer = "arn:aws:sso::123456789012:trustedTokenIssuer/ins-1234567890abcdef/tti-01234567-89ab-cdef-0123-456789abcdef"
	m := grantTestModel(nil, nil, nil)
	m.JWTBearer = &jwtBearer{Issuers: []tokenIssuer{{ARN: issuer, Audiences: []string{"b", "a"}}}}
	created := &resource.CreateResponse{State: tfsdk.State{Schema: schema}}
	r.Create(t.Context(), resource.CreateRequest{Plan: grantTestPlan(t, schema, m)}, created)
	if created.Diagnostics.HasError() {
		t.Fatal(created.Diagnostics)
	}
	remote, ok := client.remote[sdktypes.GrantTypeJwtBearer].(*sdktypes.GrantMemberJwtBearer)
	if !ok || len(remote.Value.AuthorizedTokenIssuers) != 1 || aws.ToString(remote.Value.AuthorizedTokenIssuers[0].TrustedTokenIssuerArn) != issuer {
		t.Fatal("missing JWT issuer")
	}
	remote.Value.AuthorizedTokenIssuers[0].AuthorizedAudiences = []string{"a", "b", "a"}
	read := &resource.ReadResponse{State: created.State}
	r.Read(t.Context(), resource.ReadRequest{State: created.State}, read)
	if read.Diagnostics.HasError() || !read.State.Raw.Equal(created.State.Raw) {
		t.Fatalf("audience order or duplicates caused drift: %v", read.Diagnostics)
	}
}
