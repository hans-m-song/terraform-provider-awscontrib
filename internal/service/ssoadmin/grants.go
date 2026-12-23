package ssoadmin

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/service/ssoadmin"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/conns"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type grantsClient interface {
	ListApplicationGrants(context.Context, *ssoadmin.ListApplicationGrantsInput, ...func(*ssoadmin.Options)) (*ssoadmin.ListApplicationGrantsOutput, error)
	PutApplicationGrant(context.Context, *ssoadmin.PutApplicationGrantInput, ...func(*ssoadmin.Options)) (*ssoadmin.PutApplicationGrantOutput, error)
	DeleteApplicationGrant(context.Context, *ssoadmin.DeleteApplicationGrantInput, ...func(*ssoadmin.Options)) (*ssoadmin.DeleteApplicationGrantOutput, error)
}

type applicationGrantsResource struct{ client grantsClient }

var (
	_ resource.ResourceWithConfigure      = (*applicationGrantsResource)(nil)
	_ resource.ResourceWithValidateConfig = (*applicationGrantsResource)(nil)
	_ resource.ResourceWithImportState    = (*applicationGrantsResource)(nil)
)

func NewApplicationGrantsResource() resource.Resource { return &applicationGrantsResource{} }

func (*applicationGrantsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssoadmin_application_grants"
}

func (r *applicationGrantsResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	_, finish := logging.Start(ctx, "applicationGrantsResource.Configure", &resp.Diagnostics)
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

func (*applicationGrantsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := grantAttributes()
	attrs["refresh_token"] = schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), MarkdownDescription: "Enable the refresh token grant. Defaults to false."}
	attrs["token_exchange"] = schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), MarkdownDescription: "Enable the token exchange grant. Defaults to false."}
	resp.Schema = schema.Schema{
		MarkdownDescription: grantOwnershipWarning + "Manages all OAuth grants on one IAM Identity Center application. Import by application ARN if any grants already exist. Review the plan after import. Omitting a grant or setting its switch to false removes it. An ARN alone enforces an empty grant set. Changes to grants update in place. Destroy removes all grants, including imported grants, and leaves the application and authentication method intact.\n\n" +
			"Use a single owner for this application’s grants. AWS writes each grant separately. After a failure, refresh and review the next plan. If creation failed without recording state, check AWS for grants first and import the ARN if any exist.",
		Attributes: attrs,
	}
}

func (*applicationGrantsResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantsResource.ValidateConfig", &resp.Diagnostics)
	defer finish()
	var m grantModel
	for _, name := range []string{"authorization_code", "jwt_bearer"} {
		var obj types.Object
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), &obj)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if obj.IsNull() || obj.IsUnknown() {
			continue
		}
		raw, err := obj.ToTerraformValue(ctx)
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Cannot decode grant", "Failed to inspect the configured grant settings.")
			return
		}
		if !raw.IsFullyKnown() {
			continue
		}
		if name == "authorization_code" {
			resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), &m.AuthorizationCode)...)
		} else {
			resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), &m.JWTBearer)...)
		}
	}
	if !resp.Diagnostics.HasError() {
		m.validateSettings(&resp.Diagnostics)
	}
}

func (r *applicationGrantsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantsResource.Read", &resp.Diagnostics)
	defer finish()
	var arn types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("application_arn"), &arn)...)
	if resp.Diagnostics.HasError() {
		return
	}
	current, found := r.list(ctx, arn, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, current.model(arn))...)
}

func (*applicationGrantsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantsResource.ImportState", &resp.Diagnostics)
	defer finish()
	if !applicationARNPattern.MatchString(req.ID) {
		resp.Diagnostics.AddError("Invalid application grants import ID", "Use the IAM Identity Center application ARN alone.")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("application_arn"), req, resp)
}

func (r *applicationGrantsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantsResource.Create", &resp.Diagnostics)
	defer finish()
	r.apply(ctx, req.Plan, nil, &resp.State, &resp.Diagnostics)
}

func (r *applicationGrantsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantsResource.Update", &resp.Diagnostics)
	defer finish()
	r.apply(ctx, req.Plan, &req.State, &resp.State, &resp.Diagnostics)
}

func (r *applicationGrantsResource) apply(ctx context.Context, plan tfsdk.Plan, prior *tfsdk.State, state *tfsdk.State, d *diag.Diagnostics) {
	var desired, old grantModel
	d.Append(plan.Get(ctx, &desired)...)
	if prior != nil {
		d.Append(prior.Get(ctx, &old)...)
	}
	if d.HasError() {
		return
	}
	desired.validateSettings(d)
	if !applicationARNPattern.MatchString(desired.ARN.ValueString()) || (prior != nil && !old.ARN.Equal(desired.ARN)) {
		d.AddError("Invalid application ARN", "Provide a valid application ARN. Changing the ARN requires replacement.")
	}
	if d.HasError() {
		return
	}
	current, found := r.list(ctx, desired.ARN, d)
	if d.HasError() {
		return
	}
	if !found {
		d.AddError("Application not found", "Check that the IAM Identity Center application exists in the configured region.")
		return
	}
	if prior == nil && len(current) > 0 {
		d.AddError("Application grants already exist", "Import the application ARN before managing its complete grant set.")
		return
	}
	r.reconcile(ctx, desired.ARN, old.grants(), current, desired.grants(), state, d)
	if !d.HasError() {
		state.Raw = plan.Raw
	}
}

func (r *applicationGrantsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ctx, finish := logging.Start(ctx, "applicationGrantsResource.Delete", &resp.Diagnostics)
	defer finish()
	var old grantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	current, found := r.list(ctx, old.ARN, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || !found {
		return
	}
	r.reconcile(ctx, old.ARN, old.grants(), current, nil, &resp.State, &resp.Diagnostics)
}
