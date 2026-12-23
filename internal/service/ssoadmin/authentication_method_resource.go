package ssoadmin

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsssoadmin "github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	awsdocument "github.com/aws/aws-sdk-go-v2/service/ssoadmin/document"
	awsssoadmintypes "github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/conns"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = (*applicationAuthenticationMethodResource)(nil)
	_ resource.ResourceWithConfigure   = (*applicationAuthenticationMethodResource)(nil)
	_ resource.ResourceWithImportState = (*applicationAuthenticationMethodResource)(nil)
)

type applicationAuthenticationMethodClient interface {
	GetApplicationAuthenticationMethod(context.Context, *awsssoadmin.GetApplicationAuthenticationMethodInput, ...func(*awsssoadmin.Options)) (*awsssoadmin.GetApplicationAuthenticationMethodOutput, error)
	PutApplicationAuthenticationMethod(context.Context, *awsssoadmin.PutApplicationAuthenticationMethodInput, ...func(*awsssoadmin.Options)) (*awsssoadmin.PutApplicationAuthenticationMethodOutput, error)
	DeleteApplicationAuthenticationMethod(context.Context, *awsssoadmin.DeleteApplicationAuthenticationMethodInput, ...func(*awsssoadmin.Options)) (*awsssoadmin.DeleteApplicationAuthenticationMethodOutput, error)
}

type applicationAuthenticationMethodResource struct {
	client applicationAuthenticationMethodClient
}

type applicationAuthenticationMethodModel struct {
	ApplicationARN types.String `tfsdk:"application_arn"`
	IAM            types.Object `tfsdk:"iam"`
}

type iamAuthenticationMethodModel struct {
	ActorPolicy types.String `tfsdk:"actor_policy"`
}

func NewApplicationAuthenticationMethodResource() resource.Resource {
	return &applicationAuthenticationMethodResource{}
}

func (*applicationAuthenticationMethodResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssoadmin_application_authentication_method"
}

func (*applicationAuthenticationMethodResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the IAM authentication method for one IAM Identity Center application. Policy changes update the method in place. Import an existing method by its application ARN. Destroy removes the method, including after import. Use a single owner for each application. A concurrent write between the existence check and creation can be overwritten.",
		Attributes: map[string]schema.Attribute{
			"application_arn": applicationARNAttribute(),
			"iam": schema.SingleNestedAttribute{
				MarkdownDescription: "IAM authentication settings for the application.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"actor_policy": schema.StringAttribute{
						MarkdownDescription: "Complete IAM actor policy as a JSON object. Terraform stores this policy in state. Whitespace and object-key ordering do not affect equality.",
						Required:            true,
						Validators:          []validator.String{iamActorPolicyValidator{}},
						PlanModifiers:       []planmodifier.String{iamActorPolicyPlanModifier{}},
					},
				},
			},
		},
	}
}

func (r *applicationAuthenticationMethodResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	_, finish := logging.Start(ctx, "applicationAuthenticationMethodResource.Configure", &resp.Diagnostics)
	defer finish()

	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*conns.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected an AWS client, got %T.", req.ProviderData))
		return
	}
	if client == nil {
		return
	}
	r.client = client.SSOAdmin()
}

func (r *applicationAuthenticationMethodResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ctx, finish := logging.Start(ctx, "applicationAuthenticationMethodResource.Create", &resp.Diagnostics)
	defer finish()

	var planned applicationAuthenticationMethodModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}
	applicationARN, policy, diagnostics := authenticationMethodPlan(ctx, planned)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}

	output, err := r.client.GetApplicationAuthenticationMethod(ctx, getApplicationAuthenticationMethodInput(applicationARN))
	if err == nil {
		if output == nil || output.AuthenticationMethod == nil {
			resp.Diagnostics.AddError("Invalid IAM Authentication Method Response", "IAM Identity Center returned no authentication method for a successful GetApplicationAuthenticationMethod request.")
			return
		}
		resp.Diagnostics.AddError("IAM Authentication Method Already Exists", "Import the existing IAM authentication method by application ARN before managing it.")
		return
	}
	if !isNotFound(err) {
		addAPIError(&resp.Diagnostics, "GetApplicationAuthenticationMethod", err)
		return
	}

	if err := r.putIAMAuthenticationMethod(ctx, applicationARN, policy); err != nil {
		addAPIError(&resp.Diagnostics, "PutApplicationAuthenticationMethod", err)
		return
	}
	tflog.Debug(ctx, "Created IAM application authentication method")
	resp.Diagnostics.Append(resp.State.Set(ctx, &planned)...)
}

func (r *applicationAuthenticationMethodResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ctx, finish := logging.Start(ctx, "applicationAuthenticationMethodResource.Read", &resp.Diagnostics)
	defer finish()

	var state applicationAuthenticationMethodModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}
	applicationARN, diagnostics := requiredApplicationARN(state.ApplicationARN)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}

	output, err := r.client.GetApplicationAuthenticationMethod(ctx, getApplicationAuthenticationMethodInput(applicationARN))
	if isNotFound(err) {
		tflog.Debug(ctx, "Removing absent IAM application authentication method from state")
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		addAPIError(&resp.Diagnostics, "GetApplicationAuthenticationMethod", err)
		return
	}
	if output == nil {
		resp.Diagnostics.AddError("Invalid IAM Authentication Method Response", "IAM Identity Center returned no authentication method after a successful GetApplicationAuthenticationMethod request.")
		return
	}

	policy, err := iamPolicyFromAuthenticationMethod(output.AuthenticationMethod)
	if err != nil {
		resp.Diagnostics.AddError("Invalid IAM Authentication Method Response", err.Error())
		return
	}
	if !state.IAM.IsNull() && !state.IAM.IsUnknown() {
		var prior iamAuthenticationMethodModel
		resp.Diagnostics.Append(state.IAM.As(ctx, &prior, basetypes.ObjectAsOptions{})...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !prior.ActorPolicy.IsNull() && !prior.ActorPolicy.IsUnknown() {
			equivalent, compareErr := equivalentIAMPolicies(prior.ActorPolicy.ValueString(), policy)
			if compareErr == nil && equivalent {
				policy = prior.ActorPolicy.ValueString()
			}
		}
	}

	state.IAM, diagnostics = iamObjectValue(policy)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *applicationAuthenticationMethodResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	ctx, finish := logging.Start(ctx, "applicationAuthenticationMethodResource.Update", &resp.Diagnostics)
	defer finish()

	var planned applicationAuthenticationMethodModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}
	applicationARN, policy, diagnostics := authenticationMethodPlan(ctx, planned)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	var previous types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("application_arn"), &previous)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !previous.Equal(planned.ApplicationARN) {
		resp.Diagnostics.AddError("Application ARN changed", "Changing the application ARN requires replacement. Re-plan with a known ARN.")
		return
	}
	if err := r.putIAMAuthenticationMethod(ctx, applicationARN, policy); err != nil {
		addAPIError(&resp.Diagnostics, "PutApplicationAuthenticationMethod", err)
		return
	}
	tflog.Debug(ctx, "Updated IAM application authentication method")
	resp.Diagnostics.Append(resp.State.Set(ctx, &planned)...)
}

func (r *applicationAuthenticationMethodResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ctx, finish := logging.Start(ctx, "applicationAuthenticationMethodResource.Delete", &resp.Diagnostics)
	defer finish()

	var state applicationAuthenticationMethodModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}
	applicationARN, diagnostics := requiredApplicationARN(state.ApplicationARN)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.DeleteApplicationAuthenticationMethod(ctx, &awsssoadmin.DeleteApplicationAuthenticationMethodInput{
		ApplicationArn:           aws.String(applicationARN),
		AuthenticationMethodType: awsssoadmintypes.AuthenticationMethodTypeIam,
	})
	if err != nil && !isNotFound(err) {
		addAPIError(&resp.Diagnostics, "DeleteApplicationAuthenticationMethod", err)
		return
	}
	tflog.Debug(ctx, "Deleted IAM application authentication method")
}

func (r *applicationAuthenticationMethodResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ctx, finish := logging.Start(ctx, "applicationAuthenticationMethodResource.ImportState", &resp.Diagnostics)
	defer finish()

	if !applicationARNPattern.MatchString(req.ID) {
		resp.Diagnostics.AddError("Unexpected Import Identifier", "Expected the IAM Identity Center application ARN as the import identifier.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_arn"), types.StringValue(req.ID))...)
}

func (r *applicationAuthenticationMethodResource) requireClient(diagnostics *diag.Diagnostics) bool {
	if r.client != nil {
		return true
	}
	diagnostics.AddError("SSO Admin Client Not Configured", "The provider did not configure an IAM Identity Center SSO Admin client.")
	return false
}

func (r *applicationAuthenticationMethodResource) putIAMAuthenticationMethod(ctx context.Context, applicationARN, policy string) error {
	actorPolicy, err := iamPolicyDocument(policy)
	if err != nil {
		return err
	}
	_, err = r.client.PutApplicationAuthenticationMethod(ctx, &awsssoadmin.PutApplicationAuthenticationMethodInput{
		ApplicationArn: aws.String(applicationARN),
		AuthenticationMethod: &awsssoadmintypes.AuthenticationMethodMemberIam{
			Value: awsssoadmintypes.IamAuthenticationMethod{ActorPolicy: actorPolicy},
		},
		AuthenticationMethodType: awsssoadmintypes.AuthenticationMethodTypeIam,
	})
	return err
}

func getApplicationAuthenticationMethodInput(applicationARN string) *awsssoadmin.GetApplicationAuthenticationMethodInput {
	return &awsssoadmin.GetApplicationAuthenticationMethodInput{
		ApplicationArn:           aws.String(applicationARN),
		AuthenticationMethodType: awsssoadmintypes.AuthenticationMethodTypeIam,
	}
}

func authenticationMethodPlan(ctx context.Context, planned applicationAuthenticationMethodModel) (string, string, diag.Diagnostics) {
	applicationARN, diagnostics := requiredApplicationARN(planned.ApplicationARN)
	if planned.IAM.IsNull() || planned.IAM.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("iam"), "Unknown IAM Authentication Settings", "iam must be known before an IAM authentication method can be written.")
		return "", "", diagnostics
	}
	var iam iamAuthenticationMethodModel
	diagnostics.Append(planned.IAM.As(ctx, &iam, basetypes.ObjectAsOptions{})...)
	if diagnostics.HasError() {
		return "", "", diagnostics
	}
	if iam.ActorPolicy.IsNull() || iam.ActorPolicy.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("iam").AtName("actor_policy"), "Unknown IAM Actor Policy", "actor_policy must be known before an IAM authentication method can be written.")
		return "", "", diagnostics
	}
	if _, err := parseIAMPolicy(iam.ActorPolicy.ValueString()); err != nil {
		diagnostics.AddAttributeError(path.Root("iam").AtName("actor_policy"), "Invalid IAM Actor Policy", "actor_policy must be a valid JSON object.")
		return "", "", diagnostics
	}
	return applicationARN, iam.ActorPolicy.ValueString(), diagnostics
}

func requiredApplicationARN(value types.String) (string, diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() || !applicationARNPattern.MatchString(value.ValueString()) {
		return "", diag.Diagnostics{diag.NewAttributeErrorDiagnostic(path.Root("application_arn"), "Unknown Application ARN", "application_arn must be a known IAM Identity Center application ARN before an API request can be sent.")}
	}
	return value.ValueString(), nil
}

func iamObjectValue(policy string) (types.Object, diag.Diagnostics) {
	return types.ObjectValue(
		map[string]attr.Type{"actor_policy": types.StringType},
		map[string]attr.Value{"actor_policy": types.StringValue(policy)},
	)
}

func iamPolicyDocument(raw string) (awsdocument.Interface, error) {
	policy, err := parseIAMPolicy(raw)
	if err != nil {
		return nil, err
	}
	return awsdocument.NewLazyDocument(toSmithyPolicyValue(policy)), nil
}

func iamPolicyFromAuthenticationMethod(method awsssoadmintypes.AuthenticationMethod) (string, error) {
	iam, ok := method.(*awsssoadmintypes.AuthenticationMethodMemberIam)
	if !ok || iam == nil {
		return "", errors.New("IAM Identity Center returned an unsupported authentication method for the IAM request")
	}
	if iam.Value.ActorPolicy == nil {
		return "", errors.New("IAM Identity Center returned no actor policy for the IAM authentication method")
	}

	encoded, err := iam.Value.ActorPolicy.MarshalSmithyDocument()
	if err != nil {
		return "", errors.New("cannot decode the returned IAM actor policy")
	}
	if _, err := parseIAMPolicy(string(encoded)); err != nil {
		return "", errors.New("IAM Identity Center returned an invalid actor policy")
	}
	return string(encoded), nil
}
