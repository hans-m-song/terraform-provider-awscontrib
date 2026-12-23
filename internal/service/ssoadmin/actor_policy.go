package ssoadmin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"

	smithydocument "github.com/aws/smithy-go/document"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

func parseIAMPolicy(raw string) (map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, errors.New("actor policy must be a valid JSON object")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, errors.New("actor policy must contain exactly one JSON object")
	}
	policy, ok := value.(map[string]any)
	if !ok || policy == nil {
		return nil, errors.New("actor policy must be a JSON object")
	}
	return policy, nil
}

func equivalentIAMPolicies(left, right string) (bool, error) {
	leftPolicy, err := parseIAMPolicy(left)
	if err != nil {
		return false, err
	}
	rightPolicy, err := parseIAMPolicy(right)
	if err != nil {
		return false, err
	}
	return reflect.DeepEqual(leftPolicy, rightPolicy), nil
}

// Smithy treats json.Number as a string. Preserve numeric policy conditions.
func toSmithyPolicyValue(value any) any {
	switch value := value.(type) {
	case json.Number:
		return smithydocument.Number(value.String())
	case map[string]any:
		converted := make(map[string]any, len(value))
		for key, item := range value {
			converted[key] = toSmithyPolicyValue(item)
		}
		return converted
	case []any:
		converted := make([]any, len(value))
		for index, item := range value {
			converted[index] = toSmithyPolicyValue(item)
		}
		return converted
	default:
		return value
	}
}

type iamActorPolicyValidator struct{}

func (iamActorPolicyValidator) Description(context.Context) string {
	return "Must be a valid JSON object."
}

func (v iamActorPolicyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (iamActorPolicyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := parseIAMPolicy(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid IAM Actor Policy", "actor_policy must be a valid JSON object.")
	}
}

type iamActorPolicyPlanModifier struct{}

func (iamActorPolicyPlanModifier) Description(context.Context) string {
	return "Preserves the prior actor-policy JSON text when the planned JSON object is semantically unchanged."
}

func (m iamActorPolicyPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (iamActorPolicyPlanModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	_, finish := logging.Start(ctx, "iamActorPolicyPlanModifier.PlanModifyString", &resp.Diagnostics)
	defer finish()

	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	equivalent, err := equivalentIAMPolicies(req.StateValue.ValueString(), req.PlanValue.ValueString())
	if err == nil && equivalent {
		resp.PlanValue = req.StateValue
	}
}
