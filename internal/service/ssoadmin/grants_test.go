package ssoadmin

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	sdktypes "github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func grantTestItem(kind sdktypes.GrantType, grant sdktypes.Grant) sdktypes.GrantItem {
	return sdktypes.GrantItem{GrantType: kind, Grant: grant}
}

func grantTestListOutput(items []sdktypes.GrantItem, nextToken string) *ssoadmin.ListApplicationGrantsOutput {
	output := &ssoadmin.ListApplicationGrantsOutput{Grants: items}
	if nextToken != "" {
		output.NextToken = aws.String(nextToken)
	}
	return output
}

func TestApplicationGrantsCreateEmptySetAndReconcileChanges(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	implementation := &applicationGrantsResource{client: client}
	schema := grantTestSchema(t, implementation)
	empty := grantTestModel(nil, grantTestBool(false), grantTestBool(false))
	created := &resource.CreateResponse{State: grantTestState(t, schema, empty)}

	implementation.Create(ctx, resource.CreateRequest{Plan: grantTestPlan(t, schema, empty)}, created)
	if created.Diagnostics.HasError() {
		t.Fatalf("empty create returned diagnostics: %v", created.Diagnostics)
	}
	if len(client.putCalls) != 0 || len(client.deleteCalls) != 0 {
		t.Fatalf("empty create should not mutate an empty remote set: puts=%d deletes=%d", len(client.putCalls), len(client.deleteCalls))
	}
	if got := readGrantTestModel(t, created.State); got.ARN.ValueString() != grantTestApplicationARN || got.AuthorizationCode != nil || aws.ToBool(got.RefreshToken) || aws.ToBool(got.TokenExchange) {
		t.Fatalf("empty create did not retain the ARN and disabled switches: %#v", got)
	}

	initial := grantTestModel(grantTestCode("https://app.example/callback"), grantTestBool(true), grantTestBool(false))
	added := &resource.UpdateResponse{State: created.State}
	implementation.Update(ctx, resource.UpdateRequest{State: created.State, Plan: grantTestPlan(t, schema, initial)}, added)
	if added.Diagnostics.HasError() {
		t.Fatalf("grant additions returned diagnostics: %v", added.Diagnostics)
	}
	if len(client.putCalls) != 2 {
		t.Fatalf("expected authorization code and refresh token additions, got %d puts", len(client.putCalls))
	}
	if _, ok := client.remote[sdktypes.GrantTypeAuthorizationCode]; !ok {
		t.Fatal("authorization code grant was not added")
	}
	if _, ok := client.remote[sdktypes.GrantTypeRefreshToken]; !ok {
		t.Fatal("refresh token grant was not added")
	}

	changed := grantTestModel(nil, grantTestBool(false), grantTestBool(true))
	changedResponse := &resource.UpdateResponse{State: added.State}
	implementation.Update(ctx, resource.UpdateRequest{State: added.State, Plan: grantTestPlan(t, schema, changed)}, changedResponse)
	if changedResponse.Diagnostics.HasError() {
		t.Fatalf("grant removal and addition returned diagnostics: %v", changedResponse.Diagnostics)
	}
	if len(client.putCalls) != 3 || client.putCalls[2].GrantType != sdktypes.GrantTypeTokenExchange {
		t.Fatalf("expected token exchange to be added before removals, puts=%#v", client.putCalls)
	}
	if len(client.deleteCalls) != 2 || client.deleteCalls[0].GrantType != sdktypes.GrantTypeRefreshToken || client.deleteCalls[1].GrantType != sdktypes.GrantTypeAuthorizationCode {
		t.Fatalf("expected false refresh switch and omitted code block to remove both grants, deletes=%#v", client.deleteCalls)
	}
	if len(client.remote) != 1 {
		t.Fatalf("expected only token exchange after reconciliation, got %v", client.remote)
	}
	if _, ok := client.remote[sdktypes.GrantTypeTokenExchange]; !ok {
		t.Fatal("token exchange grant was not retained")
	}

	cleared := grantTestModel(nil, grantTestBool(false), grantTestBool(false))
	clearedResponse := &resource.UpdateResponse{State: changedResponse.State}
	implementation.Update(ctx, resource.UpdateRequest{State: changedResponse.State, Plan: grantTestPlan(t, schema, cleared)}, clearedResponse)
	if clearedResponse.Diagnostics.HasError() || len(client.remote) != 0 {
		t.Fatalf("ARN-only configuration should enforce an empty set: remote=%v diagnostics=%v", client.remote, clearedResponse.Diagnostics)
	}
}

func TestApplicationGrantsImportAndReadAllPages(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	var receivedTokens []string
	client.listFunc = func(input *ssoadmin.ListApplicationGrantsInput) (*ssoadmin.ListApplicationGrantsOutput, error) {
		token := aws.ToString(input.NextToken)
		receivedTokens = append(receivedTokens, token)
		if token == "" {
			return grantTestListOutput([]sdktypes.GrantItem{
				grantTestItem(sdktypes.GrantTypeAuthorizationCode, &sdktypes.GrantMemberAuthorizationCode{Value: sdktypes.AuthorizationCodeGrant{RedirectUris: []string{"https://app.example/callback"}}}),
			}, "next-page"), nil
		}
		if token == "next-page" {
			return grantTestListOutput([]sdktypes.GrantItem{
				grantTestItem(sdktypes.GrantTypeRefreshToken, &sdktypes.GrantMemberRefreshToken{}),
			}, ""), nil
		}
		return nil, errors.New("unexpected pagination token")
	}

	implementation := &applicationGrantsResource{client: client}
	schema := grantTestSchema(t, implementation)
	importable, ok := any(implementation).(resource.ResourceWithImportState)
	if !ok {
		t.Fatal("application grants resource must support import")
	}
	imported := &resource.ImportStateResponse{State: grantTestState(t, schema, grantModel{ARN: types.StringNull()})}
	importable.ImportState(ctx, resource.ImportStateRequest{ID: grantTestApplicationARN}, imported)
	if imported.Diagnostics.HasError() || len(client.listCalls) != 0 {
		t.Fatalf("import should record only the ARN without reading AWS: diagnostics=%v list calls=%d", imported.Diagnostics, len(client.listCalls))
	}

	read := &resource.ReadResponse{State: imported.State}
	implementation.Read(ctx, resource.ReadRequest{State: imported.State}, read)
	if read.Diagnostics.HasError() {
		t.Fatalf("read returned diagnostics: %v", read.Diagnostics)
	}
	if !reflect.DeepEqual(receivedTokens, []string{"", "next-page"}) {
		t.Fatalf("expected both grant pages to be read, tokens=%v", receivedTokens)
	}
	model := readGrantTestModel(t, read.State)
	if model.AuthorizationCode == nil || model.RefreshToken == nil || !aws.ToBool(model.RefreshToken) {
		t.Fatalf("read did not preserve grants from both pages: %#v", model)
	}
	if len(client.putCalls) != 0 || len(client.deleteCalls) != 0 {
		t.Fatalf("import/read should not mutate remote grants: puts=%d deletes=%d", len(client.putCalls), len(client.deleteCalls))
	}
}

func TestApplicationGrantsRejectCreateWhenGrantsAlreadyExist(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	client.remote[sdktypes.GrantTypeRefreshToken] = &sdktypes.GrantMemberRefreshToken{}
	implementation := &applicationGrantsResource{client: client}
	schema := grantTestSchema(t, implementation)
	model := grantTestModel(grantTestCode("https://app.example/callback"), grantTestBool(true), grantTestBool(false))
	response := &resource.CreateResponse{State: grantTestState(t, schema, model)}

	implementation.Create(ctx, resource.CreateRequest{Plan: grantTestPlan(t, schema, model)}, response)

	if !response.Diagnostics.HasError() || len(client.listCalls) != 1 || len(client.putCalls) != 0 || len(client.deleteCalls) != 0 {
		t.Fatalf("existing grants should require import before create: diagnostics=%v list=%d put=%d delete=%d", response.Diagnostics, len(client.listCalls), len(client.putCalls), len(client.deleteCalls))
	}
	if _, ok := client.remote[sdktypes.GrantTypeRefreshToken]; !ok {
		t.Fatal("precheck changed the existing grant")
	}
}

func TestApplicationGrantsRejectsOutOfBandChangesBeforeWriting(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	client.remote[sdktypes.GrantTypeAuthorizationCode] = &sdktypes.GrantMemberAuthorizationCode{Value: sdktypes.AuthorizationCodeGrant{RedirectUris: []string{"https://external.example/callback"}}}
	implementation := &applicationGrantsResource{client: client}
	schema := grantTestSchema(t, implementation)
	prior := grantTestModel(grantTestCode("https://prior.example/callback"), grantTestBool(false), grantTestBool(false))
	planned := grantTestModel(grantTestCode("https://planned.example/callback"), grantTestBool(true), grantTestBool(false))
	state := grantTestState(t, schema, prior)
	response := &resource.UpdateResponse{State: state}

	implementation.Update(ctx, resource.UpdateRequest{State: state, Plan: grantTestPlan(t, schema, planned)}, response)

	if !response.Diagnostics.HasError() || len(client.putCalls) != 0 || len(client.deleteCalls) != 0 {
		t.Fatalf("out-of-band grant changes should stop reconciliation before writes: diagnostics=%v puts=%d deletes=%d", response.Diagnostics, len(client.putCalls), len(client.deleteCalls))
	}
	if !reflect.DeepEqual(response.State.Raw, state.Raw) {
		t.Fatal("rejected drift update changed Terraform state")
	}
}

func TestApplicationGrantsDuplicateRemoteTypeStopsRead(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	client.listFunc = func(input *ssoadmin.ListApplicationGrantsInput) (*ssoadmin.ListApplicationGrantsOutput, error) {
		if aws.ToString(input.NextToken) == "" {
			return grantTestListOutput([]sdktypes.GrantItem{
				grantTestItem(sdktypes.GrantTypeAuthorizationCode, &sdktypes.GrantMemberAuthorizationCode{Value: sdktypes.AuthorizationCodeGrant{RedirectUris: []string{"https://app.example/callback"}}}),
			}, "next-page"), nil
		}
		return grantTestListOutput([]sdktypes.GrantItem{
			grantTestItem(sdktypes.GrantTypeAuthorizationCode, &sdktypes.GrantMemberAuthorizationCode{Value: sdktypes.AuthorizationCodeGrant{RedirectUris: []string{"https://duplicate.example/callback"}}}),
		}, ""), nil
	}
	implementation := &applicationGrantsResource{client: client}
	schema := grantTestSchema(t, implementation)
	state := grantTestState(t, schema, grantTestModel(nil, grantTestBool(false), grantTestBool(false)))
	response := &resource.ReadResponse{State: state}

	implementation.Read(ctx, resource.ReadRequest{State: state}, response)

	if !response.Diagnostics.HasError() || len(client.listCalls) != 2 {
		t.Fatalf("expected duplicate grant types across pages to fail the read: diagnostics=%v list calls=%d", response.Diagnostics, len(client.listCalls))
	}
	if !reflect.DeepEqual(response.State.Raw, state.Raw) {
		t.Fatal("failed duplicate read changed Terraform state")
	}
}

func TestApplicationGrantsPartialFailureSavesProgressAndConverges(t *testing.T) {
	ctx := context.Background()
	client := newGrantTestClient()
	client.putErrorAt = 2
	client.putError = errors.New("refresh token write failed")
	implementation := &applicationGrantsResource{client: client}
	schema := grantTestSchema(t, implementation)
	priorModel := grantTestModel(nil, grantTestBool(false), grantTestBool(false))
	planned := grantTestModel(grantTestCode("https://app.example/callback"), grantTestBool(true), grantTestBool(false))
	prior := grantTestState(t, schema, priorModel)
	partial := &resource.UpdateResponse{State: prior}

	implementation.Update(ctx, resource.UpdateRequest{State: prior, Plan: grantTestPlan(t, schema, planned)}, partial)

	if !partial.Diagnostics.HasError() || len(client.putCalls) != 2 {
		t.Fatalf("expected the second write to fail after one acknowledged change: diagnostics=%v puts=%d", partial.Diagnostics, len(client.putCalls))
	}
	if _, ok := client.remote[sdktypes.GrantTypeAuthorizationCode]; !ok || len(client.remote) != 1 {
		t.Fatalf("expected the first grant write to remain applied, remote=%v", client.remote)
	}
	partialModel := readGrantTestModel(t, partial.State)
	if partialModel.AuthorizationCode == nil || aws.ToBool(partialModel.RefreshToken) {
		t.Fatalf("partial state should record the acknowledged grant only: %#v", partialModel)
	}

	retry := &resource.UpdateResponse{State: partial.State}
	implementation.Update(ctx, resource.UpdateRequest{State: partial.State, Plan: grantTestPlan(t, schema, planned)}, retry)
	if retry.Diagnostics.HasError() {
		t.Fatalf("retry did not converge after partial progress: %v", retry.Diagnostics)
	}
	if len(client.putCalls) != 3 || client.putCalls[2].GrantType != sdktypes.GrantTypeRefreshToken {
		t.Fatalf("retry should add only the missing refresh token grant, puts=%#v", client.putCalls)
	}
	if len(client.remote) != 2 {
		t.Fatalf("retry did not converge to both grants: remote=%v", client.remote)
	}
}
