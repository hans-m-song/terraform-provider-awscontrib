package ssoadmin

import (
	"context"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	sdk "github.com/aws/aws-sdk-go-v2/service/ssoadmin/types"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/conns"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type grantClient interface {
	GetApplicationGrant(context.Context, *ssoadmin.GetApplicationGrantInput, ...func(*ssoadmin.Options)) (*ssoadmin.GetApplicationGrantOutput, error)
	PutApplicationGrant(context.Context, *ssoadmin.PutApplicationGrantInput, ...func(*ssoadmin.Options)) (*ssoadmin.PutApplicationGrantOutput, error)
	DeleteApplicationGrant(context.Context, *ssoadmin.DeleteApplicationGrantInput, ...func(*ssoadmin.Options)) (*ssoadmin.DeleteApplicationGrantOutput, error)
}

type applicationGrantResource struct{ client grantClient }

var (
	_ resource.ResourceWithConfigure      = (*applicationGrantResource)(nil)
	_ resource.ResourceWithValidateConfig = (*applicationGrantResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*applicationGrantResource)(nil)
	_ resource.ResourceWithImportState    = (*applicationGrantResource)(nil)
)

func NewApplicationGrantResource() resource.Resource { return &applicationGrantResource{} }

func (*applicationGrantResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssoadmin_application_grant"
}

func (r *applicationGrantResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	_, finish := logging.Start(ctx, "applicationGrantResource.Configure", &resp.Diagnostics)
	defer finish()
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*conns.Client)
	if !ok || client == nil {
		resp.Diagnostics.AddError("Unexpected provider configuration", "Cannot obtain the SSO Admin client.")
		return
	}
	r.client = client.SSOAdmin()
}

func (*applicationGrantResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := grantAttributes()
	attrs["refresh_token"] = schema.BoolAttribute{Optional: true, MarkdownDescription: "Set to true to manage the refresh token grant. Otherwise omit."}
	attrs["token_exchange"] = schema.BoolAttribute{Optional: true, MarkdownDescription: "Set to true to manage the token exchange grant. Otherwise omit."}
	resp.Schema = schema.Schema{
		MarkdownDescription: grantOwnershipWarning + "Manages one OAuth grant on an IAM Identity Center application. Configure exactly one grant. Changing the grant type replaces the resource. Changes to redirect URIs, issuers and audiences update the grant in place. Other grants are preserved.\n\n" +
			"Import an existing grant before managing it. Destroy removes the selected grant, including after import. Use a single Terraform owner per application and grant type. A concurrent write between the existence check and creation can be overwritten.",
		Attributes: attrs,
	}
}

const grantOwnershipWarning = "> **Warning:** Never use `awscontrib_ssoadmin_application_grant` and `awscontrib_ssoadmin_application_grants` for the same application ARN, even across workspaces. The plural resource removes omitted grants and can delete grants managed by the singular resource.\n\n"

func grantAttributes() map[string]schema.Attribute {
	issuer := schema.NestedAttributeObject{
		Attributes: map[string]schema.Attribute{
			"trusted_token_issuer_arn": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ARN of the trusted token issuer.",
			},
			"authorized_audiences": schema.SetAttribute{
				Required: true, ElementType: types.StringType,
				MarkdownDescription: "One to ten allowed audience values for this issuer.",
			},
		},
	}
	return map[string]schema.Attribute{

		"application_arn": applicationARNAttribute(),
		"authorization_code": schema.SingleNestedAttribute{
			Optional: true, MarkdownDescription: "Authorization code grant.",
			Attributes: map[string]schema.Attribute{
				"redirect_uris": schema.SetAttribute{
					Required: true, ElementType: types.StringType,
					MarkdownDescription: "One to ten allowed redirect URIs.",
				},
			},
		},
		"jwt_bearer": schema.SingleNestedAttribute{
			Optional: true, MarkdownDescription: "JWT bearer grant.",
			Attributes: map[string]schema.Attribute{
				"authorized_token_issuers": schema.SetNestedAttribute{
					Required: true, NestedObject: issuer,
					MarkdownDescription: "One to ten trusted token issuers. Combine each issuer's allowed audiences in one entry.",
				},
			},
		},
	}
}

var grantNames = []string{"authorization_code", "jwt_bearer", "refresh_token", "token_exchange"}

func (*applicationGrantResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantResource.ValidateConfig", &resp.Diagnostics)
	defer finish()
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.IsUnknown() || config.IsNull() {
		return
	}
	attrs := config.Attributes()
	count := 0
	unknown := false
	payloadKnown := true
	for _, name := range grantNames {
		v := attrs[name]
		if v.IsUnknown() {
			unknown = true
			continue
		}
		if !v.IsNull() {
			count++
			raw, err := v.ToTerraformValue(ctx)
			if err != nil {
				resp.Diagnostics.AddAttributeError(path.Root(name), "Cannot decode grant", "Failed to inspect the configured grant settings.")
				return
			}
			payloadKnown = raw.IsFullyKnown()
		}
	}
	if count > 1 || (count == 0 && !unknown) {
		resp.Diagnostics.AddError("Invalid application grant", "Configure exactly one of authorization_code, jwt_bearer, refresh_token or token_exchange.")
		return
	}
	if resp.Diagnostics.HasError() || unknown || !payloadKnown {
		return
	}
	var m grantModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if !resp.Diagnostics.HasError() {
		m.validate(&resp.Diagnostics)
	}
}

func (*applicationGrantResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantResource.ModifyPlan", &resp.Diagnostics)
	defer finish()
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var before, after types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &before)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &after)...)
	if resp.Diagnostics.HasError() {
		return
	}
	old, newAttrs := before.Attributes(), after.Attributes()
	// Nested values may remain unknown. Only the selected top-level attribute
	// identifies the remote grant, so an update must resolve that choice.
	selected, candidate := "", ""
	candidates := 0
	for _, name := range grantNames {
		value := newAttrs[name]
		if value.IsUnknown() {
			candidate = name
			candidates++
		} else if !value.IsNull() {
			selected = name
		}
	}
	if selected == "" {
		if candidates != 1 {
			resp.Diagnostics.AddError("Unknown grant type", "Select one grant type at plan time. Its settings may refer to values known only after apply.")
			return
		}
		selected = candidate
	}
	if old[selected].IsNull() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root(selected))
	}
}

func (r *applicationGrantResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantResource.Create", &resp.Diagnostics)
	defer finish()
	r.put(ctx, req.Plan, nil, &resp.State, &resp.Diagnostics)
}

func (r *applicationGrantResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantResource.Update", &resp.Diagnostics)
	defer finish()
	r.put(ctx, req.Plan, &req.State, &resp.State, &resp.Diagnostics)
}

func (r *applicationGrantResource) put(ctx context.Context, plan tfsdk.Plan, prior *tfsdk.State, state *tfsdk.State, d *diag.Diagnostics) {
	var m grantModel
	d.Append(plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	m.validate(d)
	if d.HasError() {
		return
	}
	kind, grant := m.kind(), m.expand()
	if !applicationARNPattern.MatchString(m.ARN.ValueString()) {
		d.AddError("Invalid application ARN", "Provide an IAM Identity Center application ARN.")
		return
	}
	if prior != nil {
		var old grantModel
		d.Append(prior.Get(ctx, &old)...)
		if d.HasError() {
			return
		}
		if !old.ARN.Equal(m.ARN) || old.kind() != kind {
			d.AddError("Application grant identity changed", "Changing the application ARN or grant type requires replacement. Re-plan with known values.")
			return
		}
	} else {
		_, err := r.client.GetApplicationGrant(ctx, &ssoadmin.GetApplicationGrantInput{ApplicationArn: m.ARN.ValueStringPointer(), GrantType: kind})
		if err == nil {
			d.AddError("Application grant already exists", "Import the existing application ARN and grant type before managing this grant.")
			return
		}
		if !isNotFound(err) {
			addAPIError(d, "GetApplicationGrant", err)
			return
		}
	}
	_, err := r.client.PutApplicationGrant(ctx, &ssoadmin.PutApplicationGrantInput{ApplicationArn: m.ARN.ValueStringPointer(), GrantType: kind, Grant: grant})
	if err != nil {
		addAPIError(d, "PutApplicationGrant", err)
		return
	}
	state.Raw = plan.Raw
}

func (r *applicationGrantResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantResource.Read", &resp.Diagnostics)
	defer finish()
	var m grantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	kind := m.kind()
	if kind == "" {
		resp.Diagnostics.AddError("Invalid grant state", "Expected exactly one application grant in state.")
		return
	}
	r.read(ctx, m.ARN.ValueString(), kind, &resp.State, &resp.Diagnostics)
}

func (r *applicationGrantResource) read(ctx context.Context, arn string, kind sdk.GrantType, state *tfsdk.State, d *diag.Diagnostics) {
	out, err := r.client.GetApplicationGrant(ctx, &ssoadmin.GetApplicationGrantInput{ApplicationArn: &arn, GrantType: kind})
	if isNotFound(err) {
		state.RemoveResource(ctx)
		return
	}
	if err != nil {
		addAPIError(d, "GetApplicationGrant", err)
		return
	}
	if out == nil {
		d.AddError("Missing application grant", "SSO Admin returned an empty GetApplicationGrant response.")
		return
	}
	m := flattenGrant(kind, out.Grant, d)
	m.ARN = types.StringValue(arn)
	if !d.HasError() {
		d.Append(state.Set(ctx, &m)...)
	}
}

func (r *applicationGrantResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantResource.Delete", &resp.Diagnostics)
	defer finish()
	var m grantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	kind := m.kind()
	if kind == "" {
		resp.Diagnostics.AddError("Invalid grant state", "Expected exactly one application grant in state.")
		return
	}
	_, err := r.client.DeleteApplicationGrant(ctx, &ssoadmin.DeleteApplicationGrantInput{ApplicationArn: m.ARN.ValueStringPointer(), GrantType: kind})
	if err != nil && !isNotFound(err) {
		addAPIError(&resp.Diagnostics, "DeleteApplicationGrant", err)
	}
}

func (r *applicationGrantResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantResource.ImportState", &resp.Diagnostics)
	defer finish()
	arn, value, _ := strings.Cut(req.ID, ",")
	kind := sdk.GrantType(value)
	if !applicationARNPattern.MatchString(arn) || !supportedGrant(kind) {
		resp.Diagnostics.AddError("Invalid application grant import ID", "Use application_arn,grant_type with the full AWS grant type, including the urn: prefix for JWT bearer and token exchange.")
		return
	}
	r.read(ctx, arn, kind, &resp.State, &resp.Diagnostics)
	if !resp.Diagnostics.HasError() && resp.State.Raw.IsNull() {
		resp.Diagnostics.AddError("Application grant not found", "Check the application ARN and grant type before importing.")
	}
}
