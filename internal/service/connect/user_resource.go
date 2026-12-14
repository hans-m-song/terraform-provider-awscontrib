package connect

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconnect "github.com/aws/aws-sdk-go-v2/service/connect"
	connecttypes "github.com/aws/aws-sdk-go-v2/service/connect/types"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/conns"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	userMaxUsersPerPage            = 1000
	maxUserAdoptionLookupsAfter409 = 3
	userAdoptionLookupBackoff      = 500 * time.Millisecond
)

var (
	userIdentityInfoAttributeTypes = map[string]attr.Type{
		"first_name":      types.StringType,
		"last_name":       types.StringType,
		"email":           types.StringType,
		"secondary_email": types.StringType,
		"mobile":          types.StringType,
	}
	userPhoneConfigAttributeTypes = map[string]attr.Type{
		"phone_type":                    types.StringType,
		"auto_accept":                   types.BoolType,
		"after_contact_work_time_limit": types.Int64Type,
		"desk_phone_number":             types.StringType,
		"persistent_connection":         types.BoolType,
	}
)

var _ resource.Resource = &userResource{}
var _ resource.ResourceWithConfigure = &userResource{}
var _ resource.ResourceWithImportState = &userResource{}
var _ resource.ResourceWithModifyPlan = &userResource{}

type userResourceClient interface {
	CreateUser(context.Context, *awsconnect.CreateUserInput, ...func(*awsconnect.Options)) (*awsconnect.CreateUserOutput, error)
	DescribeUser(context.Context, *awsconnect.DescribeUserInput, ...func(*awsconnect.Options)) (*awsconnect.DescribeUserOutput, error)
	ListUsers(context.Context, *awsconnect.ListUsersInput, ...func(*awsconnect.Options)) (*awsconnect.ListUsersOutput, error)
	UpdateUserIdentityInfo(context.Context, *awsconnect.UpdateUserIdentityInfoInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserIdentityInfoOutput, error)
	UpdateUserPhoneConfig(context.Context, *awsconnect.UpdateUserPhoneConfigInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserPhoneConfigOutput, error)
	UpdateUserRoutingProfile(context.Context, *awsconnect.UpdateUserRoutingProfileInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserRoutingProfileOutput, error)
	UpdateUserSecurityProfiles(context.Context, *awsconnect.UpdateUserSecurityProfilesInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserSecurityProfilesOutput, error)
	UpdateUserHierarchy(context.Context, *awsconnect.UpdateUserHierarchyInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateUserHierarchyOutput, error)
	DeleteUser(context.Context, *awsconnect.DeleteUserInput, ...func(*awsconnect.Options)) (*awsconnect.DeleteUserOutput, error)
	connectTagClient
}

type userResource struct {
	client    userResourceClient
	tagConfig conns.TagConfig
}

type userResourceModel struct {
	InstanceID         types.String `tfsdk:"instance_id"`
	UserID             types.String `tfsdk:"user_id"`
	ARN                types.String `tfsdk:"arn"`
	Username           types.String `tfsdk:"username"`
	IdentityInfo       types.Object `tfsdk:"identity_info"`
	RoutingProfileID   types.String `tfsdk:"routing_profile_id"`
	SecurityProfileIDs types.Set    `tfsdk:"security_profile_ids"`
	PhoneConfig        types.Object `tfsdk:"phone_config"`
	HierarchyGroupID   types.String `tfsdk:"hierarchy_group_id"`
	DirectoryUserID    types.String `tfsdk:"directory_user_id"`
	AdoptExisting      types.Bool   `tfsdk:"adopt_existing"`
	Adopted            types.Bool   `tfsdk:"adopted"`
	DestroyAdopted     types.Bool   `tfsdk:"destroy_adopted"`
	PasswordWO         types.String `tfsdk:"password_wo"`
	Tags               types.Map    `tfsdk:"tags"`
	TagsAll            types.Map    `tfsdk:"tags_all"`
}

type userIdentityInfoModel struct {
	FirstName      types.String `tfsdk:"first_name"`
	LastName       types.String `tfsdk:"last_name"`
	Email          types.String `tfsdk:"email"`
	SecondaryEmail types.String `tfsdk:"secondary_email"`
	Mobile         types.String `tfsdk:"mobile"`
}

type userPhoneConfigModel struct {
	PhoneType                 types.String `tfsdk:"phone_type"`
	AutoAccept                types.Bool   `tfsdk:"auto_accept"`
	AfterContactWorkTimeLimit types.Int64  `tfsdk:"after_contact_work_time_limit"`
	DeskPhoneNumber           types.String `tfsdk:"desk_phone_number"`
	PersistentConnection      types.Bool   `tfsdk:"persistent_connection"`
}

type userRemote struct {
	user *connecttypes.User
}

func UserResourceFactory() func() resource.Resource {
	return func() resource.Resource { return &userResource{} }
}

func (r *userResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_connect_user"
}

func (r *userResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = resourceschema.Schema{
		MarkdownDescription: "Manages an Amazon Connect user by immutable user ID. `adopt_existing` is checked during apply; a plan cannot show whether the first apply will create or adopt. Adopted and imported users are retained on destroy by default. Username replacement with `create_before_destroy` is unsupported when adoption is enabled because the replacement can adopt the old user and then the old address can delete that same user. The legacy `phone_config` update API applies one after-contact-work timeout to all channels. Reconciliation fails before that mutation when remote channel-specific ACW or callback settings would be changed. This resource does not manage channel-specific user configuration.",
		Attributes: map[string]resourceschema.Attribute{
			"instance_id": resourceschema.StringAttribute{
				MarkdownDescription: "Amazon Connect instance identifier.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"user_id": resourceschema.StringAttribute{
				MarkdownDescription: "Amazon Connect user identifier. Read, update, import, and delete operations use this identifier and never fall back to username.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"arn": resourceschema.StringAttribute{
				MarkdownDescription: "Amazon Connect user ARN.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"username": resourceschema.StringAttribute{
				MarkdownDescription: "Exact Amazon Connect username. Usernames cannot be updated in place and therefore require replacement.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"identity_info": resourceschema.SingleNestedAttribute{
				MarkdownDescription: "Identity information to reconcile. Omitted fields preserve the remote values. Amazon Connect validates identity-mode-specific requirements; see [CreateUser](https://docs.aws.amazon.com/connect/latest/APIReference/API_CreateUser.html).",
				Optional:            true,
				Computed:            true,
				Attributes: map[string]resourceschema.Attribute{
					"first_name":      resourceschema.StringAttribute{Optional: true, Computed: true},
					"last_name":       resourceschema.StringAttribute{Optional: true, Computed: true},
					"email":           resourceschema.StringAttribute{Optional: true, Computed: true},
					"secondary_email": resourceschema.StringAttribute{Optional: true, Computed: true},
					"mobile":          resourceschema.StringAttribute{Optional: true, Computed: true},
				},
			},
			"routing_profile_id": resourceschema.StringAttribute{
				MarkdownDescription: "Amazon Connect routing-profile identifier. Required when creating a user. Omit it to read the current assignment without managing it.",
				Optional:            true,
				Computed:            true,
			},
			"security_profile_ids": resourceschema.SetAttribute{
				MarkdownDescription: "Unique Amazon Connect security-profile identifiers. Required when creating a user. Omit it to read the current assignments without managing them. Amazon Connect permits between 1 and 10 profiles.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				Validators:          []validator.Set{userSecurityProfileIDsValidator{}},
			},
			"phone_config": resourceschema.SingleNestedAttribute{
				MarkdownDescription: "Legacy phone configuration. Omitted values preserve remote values during adoption and updates. A newly created user requires `phone_type`. `UpdateUserPhoneConfig` applies one after-contact-work timeout to every channel; channel-specific mismatches and conflicting callback settings are rejected. See [UpdateUserPhoneConfig](https://docs.aws.amazon.com/connect/latest/APIReference/API_UpdateUserPhoneConfig.html).",
				Optional:            true,
				Computed:            true,
				Attributes: map[string]resourceschema.Attribute{
					"phone_type": resourceschema.StringAttribute{
						Optional:   true,
						Computed:   true,
						Validators: []validator.String{stringEnumValidator{attributeName: "phone_type", allowed: []string{"SOFT_PHONE", "DESK_PHONE"}}},
					},
					"auto_accept":                   resourceschema.BoolAttribute{Optional: true, Computed: true},
					"after_contact_work_time_limit": resourceschema.Int64Attribute{Optional: true, Computed: true},
					"desk_phone_number":             resourceschema.StringAttribute{Optional: true, Computed: true},
					"persistent_connection":         resourceschema.BoolAttribute{Optional: true, Computed: true},
				},
			},
			"hierarchy_group_id": resourceschema.StringAttribute{
				MarkdownDescription: "Optional hierarchy-group identifier. Omission preserves the existing assignment. Set an empty string to clear the assignment.",
				Optional:            true,
				Computed:            true,
			},
			"directory_user_id": resourceschema.StringAttribute{
				MarkdownDescription: "Optional directory user identifier, set only during creation. Omission preserves the remote value during adoption; a configured mismatch fails before mutations because Amazon Connect has no update API for this field.",
				Optional:            true,
				Computed:            true,
			},
			"adopt_existing": resourceschema.BoolAttribute{
				MarkdownDescription: "When true, apply searches every ListUsers page for an exact username before creation. If exactly one user is found, it is described and reconciled. Otherwise the resource creates a new user. This first-apply decision is not visible in the plan.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"adopted": resourceschema.BoolAttribute{
				MarkdownDescription: "Whether this resource adopted or imported an existing user.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"destroy_adopted": resourceschema.BoolAttribute{
				MarkdownDescription: "Allow Terraform to delete an adopted or imported user during destroy or replacement. Defaults to false. Apply this setting before removing or replacing the resource so the provider can read it from state.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"password_wo": resourceschema.StringAttribute{
				MarkdownDescription: "Optional write-only password sent only in CreateUser requests. It is not stored in Terraform plan or state. Amazon Connect validates whether a password is allowed or required for the instance identity mode.",
				Optional:            true,
				WriteOnly:           true,
			},
			"tags": resourceschema.MapAttribute{
				MarkdownDescription: "Resource-specific tags override provider default tags. For adopted or imported users, omission preserves existing tags and skips provider defaults. Set an explicit map to manage tags, including provider defaults. Ignored and AWS system tags are preserved.",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"tags_all": resourceschema.MapAttribute{
				MarkdownDescription: "All non-system, non-ignored tags applied to the user, including provider default tags.",
				Computed:            true,
				ElementType:         types.StringType,
			},
		},
	}
}

func (r *userResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	_, finish := logging.Start(ctx, "userResource.Configure", &resp.Diagnostics)
	defer finish()

	if req.ProviderData == nil {
		return
	}
	factory, ok := req.ProviderData.(clientFactory)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected an Amazon Connect client factory, got %T. Please report this issue to the provider developers.", req.ProviderData))
		return
	}
	r.client = factory.Connect()
	if configured, ok := req.ProviderData.(*conns.Client); ok {
		r.tagConfig = cloneDataTableTagConfig(configured.TagConfig)
	}
}

func (r *userResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	ctx, finish := logging.Start(ctx, "userResource.ModifyPlan", &resp.Diagnostics)
	defer finish()

	if req.Plan.Raw.IsNull() {
		return
	}
	var planned userResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if req.State.Raw.IsNull() && !planned.AdoptExisting.IsUnknown() && !planned.AdoptExisting.ValueBool() {
		var routing types.String
		var security types.Set
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("routing_profile_id"), &routing)...)
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("security_profile_ids"), &security)...)
		resp.Diagnostics.Append(missingUserCreationProfiles(routing, security)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if !preserveUserTags(planned.Tags, planned.AdoptExisting, planned.Adopted) {
		tags, tagsKnown, diagnostics := dataTableEffectiveTagsFromTerraform(planned.Tags, r.tagConfig)
		resp.Diagnostics.Append(diagnostics...)
		if resp.Diagnostics.HasError() {
			return
		}
		if tagsKnown {
			planned.TagsAll = dataTableStringMapValue(tags)
		} else {
			planned.TagsAll = types.MapUnknown(types.StringType)
		}
	}
	planned.PasswordWO = types.StringNull()
	resp.Plan = req.Plan
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &planned)...)
}

func (r *userResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ctx, finish := logging.Start(ctx, "userResource.Create", &resp.Diagnostics)
	defer finish()

	var plan userResourceModel
	var configured userResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &configured)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}
	instanceID, instanceDiagnostics := requiredStringValue(configured.InstanceID, path.Root("instance_id"))
	username, usernameDiagnostics := requiredStringValue(configured.Username, path.Root("username"))
	resp.Diagnostics.Append(instanceDiagnostics...)
	resp.Diagnostics.Append(usernameDiagnostics...)
	resp.Diagnostics.Append(validateUserOptionalConfig(configured.IdentityInfo, configured.PhoneConfig, configured.HierarchyGroupID, configured.DirectoryUserID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.AdoptExisting.IsNull() || plan.AdoptExisting.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("adopt_existing"), "Unknown Adoption Setting", "adopt_existing must be known before creating or adopting an Amazon Connect user")
		return
	}
	if plan.AdoptExisting.ValueBool() {
		remote, err := r.findUserByUsername(ctx, instanceID, username)
		if err != nil {
			resp.Diagnostics.AddError("Unable to Find Connect User For Adoption", err.Error())
			return
		}
		if remote != nil {
			var tags map[string]string
			if !configured.Tags.IsNull() {
				tags = userEffectiveTags(configured.Tags, r.tagConfig, &resp.Diagnostics)
				if resp.Diagnostics.HasError() {
					return
				}
			}
			r.finishCreate(ctx, resp, configured, plan, remote, true, tags, username)
			return
		}
	}

	resp.Diagnostics.Append(missingUserCreationProfiles(configured.RoutingProfileID, configured.SecurityProfileIDs)...)
	if resp.Diagnostics.HasError() {
		return
	}
	routingProfileID, routingDiagnostics := requiredStringValue(configured.RoutingProfileID, path.Root("routing_profile_id"))
	securityProfileIDs, securityDiagnostics := userSecurityProfileIDsFromTerraform(ctx, configured.SecurityProfileIDs)
	resp.Diagnostics.Append(routingDiagnostics...)
	resp.Diagnostics.Append(securityDiagnostics...)
	tags := userEffectiveTags(configured.Tags, r.tagConfig, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	input, diagnostics := createConnectUserInput(configured, instanceID, username, routingProfileID, securityProfileIDs, tags)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !configured.PasswordWO.IsNull() && configured.PasswordWO.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("password_wo"), "Unknown Write-Only Password", "password_wo must be known when creating an Amazon Connect user")
		return
	}
	if !configured.PasswordWO.IsNull() {
		input.Password = aws.String(configured.PasswordWO.ValueString())
	}

	output, err := r.client.CreateUser(ctx, input)
	if err != nil {
		if isConnectDuplicateUser(err) {
			if plan.AdoptExisting.IsNull() || plan.AdoptExisting.IsUnknown() || !plan.AdoptExisting.ValueBool() {
				resp.Diagnostics.AddError("Connect User Already Exists", fmt.Sprintf("Amazon Connect already has a user with username %q. Import it with instance_id:user_id or set adopt_existing = true to opt in to exact-username adoption.", username))
				return
			}
			tflog.Warn(ctx, "Connect user create conflicted with an existing object, checking for adoption", map[string]any{
				"operation": "CreateUser",
			})
			remote, lookupErr := r.findUserAfterCreateConflict(ctx, instanceID, username)
			if lookupErr != nil {
				resp.Diagnostics.AddError("Unable to Adopt Connect User After Create Conflict", lookupErr.Error())
				return
			}
			if remote != nil {
				if configured.Tags.IsNull() {
					tags = nil
				}
				r.finishCreate(ctx, resp, configured, plan, remote, true, tags, username)
				return
			}
			resp.Diagnostics.AddError("Connect User Already Exists", fmt.Sprintf("Amazon Connect rejected user creation because username %q already exists, but no exact matching user could be confirmed after %d bounded lookups. Import the intended user or inspect the instance before retrying.", username, maxUserAdoptionLookupsAfter409))
			return
		}
		resp.Diagnostics.AddError("Unable to Create Connect User", fmt.Sprintf("Could not create Connect user %q: %s", username, userCreateErrorDetail(err, configured.PasswordWO)))
		return
	}
	if output == nil || aws.ToString(output.UserId) == "" {
		resp.Diagnostics.AddError("Invalid Create Connect User Response", "Amazon Connect returned no user identifier after creation. The provider cannot safely recover ownership by username.")
		return
	}
	remote := &userRemote{user: &connecttypes.User{Id: output.UserId, Arn: output.UserArn, Username: aws.String(username)}}
	r.finishCreate(ctx, resp, configured, plan, remote, false, tags, username)
}

func (r *userResource) finishCreate(ctx context.Context, resp *resource.CreateResponse, configured, plan userResourceModel, selected *userRemote, adopted bool, tags map[string]string, username string) {
	if selected == nil || selected.user == nil || aws.ToString(selected.user.Id) == "" {
		resp.Diagnostics.AddError("Invalid Connect User Adoption Response", "Amazon Connect did not return a stable user identifier; the resource cannot adopt by username alone.")
		return
	}
	instanceID := configured.InstanceID.ValueString()
	userID := aws.ToString(selected.user.Id)
	if adopted && configured.DirectoryUserID.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("directory_user_id"), "Unknown Directory User ID", "directory_user_id must be known to confirm adoption; no remote mutations were sent")
		return
	}
	if adopted && !configured.DirectoryUserID.IsNull() && configured.DirectoryUserID.ValueString() != aws.ToString(selected.user.DirectoryUserId) {
		resp.Diagnostics.AddAttributeError(path.Root("directory_user_id"), "Directory User ID Cannot Be Reconciled", "the configured directory_user_id differs from the adopted user's value, and Amazon Connect provides no update operation for this field; no remote mutations were sent")
		return
	}
	if aws.ToString(selected.user.Username) != username {
		resp.Diagnostics.AddError("Connect User Adoption Confirmation Failed", "the described user identifier did not have the requested exact username; no remote mutations were sent")
		return
	}
	if !r.storeCreateIdentity(ctx, resp, instanceID, userID, aws.ToString(selected.user.Arn), adopted) {
		return
	}
	if adopted {
		if err := r.reconcileUser(ctx, instanceID, userID, selected.user, configured, tags); err != nil {
			resp.Diagnostics.AddError("Unable to Reconcile Connect User", err.Error())
			return
		}
	}
	refreshed, err := r.describeUser(ctx, instanceID, userID)
	// Connect can briefly return NotFound for an ID it just created. The client paces retries.
	for attempt := 1; !adopted && attempt < 3 && isConnectUserNotFound(err) && ctx.Err() == nil; attempt++ {
		refreshed, err = r.describeUser(ctx, instanceID, userID)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Refresh Connect User After Reconciliation", err.Error())
		return
	}
	state, diagnostics := userResourceModelFromRemote(refreshed, configured, r.tagConfig)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.InstanceID = types.StringValue(instanceID)
	if state.ARN.IsNull() && selected.user.Arn != nil {
		state.ARN = types.StringPointerValue(selected.user.Arn)
	}
	state.AdoptExisting = plan.AdoptExisting
	state.Adopted = types.BoolValue(adopted)
	state.DestroyAdopted = plan.DestroyAdopted
	state = overlayUserResourceModel(state, plan, tags)
	state.PasswordWO = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if adopted && !resp.Diagnostics.HasError() {
		tflog.Info(ctx, "Adopted existing Connect user", map[string]any{
			"decision":     "connect_user_adopted",
			"adopted":      true,
			"result_count": 1,
		})
	}
}

func (r *userResource) storeCreateIdentity(ctx context.Context, resp *resource.CreateResponse, instanceID, userID, arn string, adopted bool) bool {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("password_wo"), types.StringNull())...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("instance_id"), types.StringValue(instanceID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), types.StringValue(userID))...)
	if arn != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("arn"), types.StringValue(arn))...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("adopted"), types.BoolValue(adopted))...)
	return !resp.Diagnostics.HasError()
}

func (r *userResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ctx, finish := logging.Start(ctx, "userResource.Read", &resp.Diagnostics)
	defer finish()

	var state userResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.UserID.IsNull() || state.UserID.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("user_id"), "Missing Connect User ID", "Read requires the imported or previously created user_id; the provider will not fall back to username")
		return
	}
	if !r.requireClient(&resp.Diagnostics) {
		return
	}
	instanceID, userID, diagnostics := userResourceIdentity(state)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote, err := r.describeUser(ctx, instanceID, userID)
	if isConnectUserNotFound(err) {
		tflog.Debug(ctx, "Connect user is absent and will be removed from state", map[string]any{
			"operation":    "DescribeUser",
			"result_count": 0,
		})
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Connect User", fmt.Sprintf("Could not describe Connect user %q: %s", userID, err))
		return
	}
	refreshed, diagnostics := userResourceModelFromRemote(remote, state, r.tagConfig)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	refreshed.AdoptExisting = state.AdoptExisting
	refreshed.Adopted = state.Adopted
	refreshed.DestroyAdopted = types.BoolValue(state.DestroyAdopted.ValueBool())
	if preserveUserTags(state.Tags, state.AdoptExisting, state.Adopted) {
		refreshed.Tags = state.Tags
	}
	refreshed.PasswordWO = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *userResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	ctx, finish := logging.Start(ctx, "userResource.Update", &resp.Diagnostics)
	defer finish()

	var prior userResourceModel
	var planned userResourceModel
	var configuredIdentityInfo types.Object
	var configuredPhoneConfig types.Object
	var configuredHierarchyGroupID types.String
	var configuredDirectoryUserID types.String
	var configuredRoutingProfileID types.String
	var configuredSecurityProfileIDs types.Set
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("identity_info"), &configuredIdentityInfo)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("phone_config"), &configuredPhoneConfig)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("hierarchy_group_id"), &configuredHierarchyGroupID)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("directory_user_id"), &configuredDirectoryUserID)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("routing_profile_id"), &configuredRoutingProfileID)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("security_profile_ids"), &configuredSecurityProfileIDs)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}
	resp.Diagnostics.Append(validateUserOptionalConfig(configuredIdentityInfo, configuredPhoneConfig, configuredHierarchyGroupID, configuredDirectoryUserID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	instanceID, userID, diagnostics := userResourceIdentity(prior)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !configuredDirectoryUserID.IsNull() && configuredDirectoryUserID.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("directory_user_id"), "Unknown Directory User ID", "directory_user_id must be known before an Amazon Connect user can be updated")
		return
	}
	if !configuredDirectoryUserID.IsNull() && !configuredDirectoryUserID.IsUnknown() && !planned.DirectoryUserID.IsNull() && !planned.DirectoryUserID.IsUnknown() && !prior.DirectoryUserID.IsNull() && !prior.DirectoryUserID.IsUnknown() && planned.DirectoryUserID.ValueString() != prior.DirectoryUserID.ValueString() {
		resp.Diagnostics.AddAttributeError(path.Root("directory_user_id"), "Directory User ID Cannot Be Updated", "Amazon Connect has no update operation for directory_user_id; the configured value must match the existing user")
		return
	}
	remote, err := r.describeUser(ctx, instanceID, userID)
	if isConnectUserNotFound(err) {
		tflog.Debug(ctx, "Retaining state for missing user during update", map[string]any{
			"operation": "DescribeUser",
			"decision":  "retain_state_for_recovery",
		})
		resp.Diagnostics.AddError("Connect User Missing During Update", fmt.Sprintf("Connect user %q disappeared before the planned update completed; state was retained for recovery", userID))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Connect User Before Update", fmt.Sprintf("Could not describe Connect user %q: %s", userID, err))
		return
	}
	if !configuredDirectoryUserID.IsNull() && !configuredDirectoryUserID.IsUnknown() && !planned.DirectoryUserID.IsNull() && !planned.DirectoryUserID.IsUnknown() && planned.DirectoryUserID.ValueString() != aws.ToString(remote.user.DirectoryUserId) {
		resp.Diagnostics.AddAttributeError(path.Root("directory_user_id"), "Directory User ID Cannot Be Updated", "the planned directory_user_id differs from the remote user, and Amazon Connect has no update operation for this field; no remote mutations were sent")
		return
	}
	var tags map[string]string
	if !preserveUserTags(planned.Tags, planned.AdoptExisting, prior.Adopted) {
		tags = userEffectiveTags(planned.Tags, r.tagConfig, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	reconcilePlan := planned
	if configuredRoutingProfileID.IsNull() {
		reconcilePlan.RoutingProfileID = types.StringNull()
	}
	if configuredSecurityProfileIDs.IsNull() {
		reconcilePlan.SecurityProfileIDs = types.SetNull(types.StringType)
	}
	if configuredIdentityInfo.IsNull() {
		reconcilePlan.IdentityInfo = types.ObjectNull(userIdentityInfoAttributeTypes)
	} else {
		reconcilePlan.IdentityInfo = userApplyNestedConfigMask(planned.IdentityInfo, configuredIdentityInfo, userIdentityInfoAttributeTypes)
	}
	if configuredPhoneConfig.IsNull() {
		reconcilePlan.PhoneConfig = types.ObjectNull(userPhoneConfigAttributeTypes)
	} else {
		reconcilePlan.PhoneConfig = userApplyNestedConfigMask(planned.PhoneConfig, configuredPhoneConfig, userPhoneConfigAttributeTypes)
	}
	if configuredHierarchyGroupID.IsNull() {
		reconcilePlan.HierarchyGroupID = types.StringNull()
	}
	if err := r.reconcileUser(ctx, instanceID, userID, remote.user, reconcilePlan, tags); err != nil {
		resp.Diagnostics.AddError("Unable to Reconcile Connect User", fmt.Sprintf("Could not reconcile Connect user %q: %s", userID, err))
		return
	}
	refreshed, err := r.describeUser(ctx, instanceID, userID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Refresh Connect User After Update", fmt.Sprintf("Could not describe Connect user %q: %s", userID, err))
		return
	}
	state, diagnostics := userResourceModelFromRemote(refreshed, planned, r.tagConfig)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.AdoptExisting = planned.AdoptExisting
	state.Adopted = prior.Adopted
	state.DestroyAdopted = planned.DestroyAdopted
	state = overlayUserResourceModel(state, planned, tags)
	state.PasswordWO = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func validateUserOptionalConfig(identityInfo, phoneConfig types.Object, hierarchyGroupID, directoryUserID types.String) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if identityInfo.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("identity_info"), "Unknown Identity Information", "identity_info must be known before an Amazon Connect request can be sent")
	} else if !identityInfo.IsNull() {
		for name, value := range identityInfo.Attributes() {
			if userAttributeIsUnknown(value) {
				diagnostics.AddAttributeError(path.Root("identity_info").AtName(name), "Unknown Identity Information", "identity fields must be known before an Amazon Connect request can be sent")
			}
		}
	}
	if phoneConfig.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("phone_config"), "Unknown Phone Configuration", "phone_config must be known before an Amazon Connect request can be sent")
	} else if !phoneConfig.IsNull() {
		for name, value := range phoneConfig.Attributes() {
			if userAttributeIsUnknown(value) {
				diagnostics.AddAttributeError(path.Root("phone_config").AtName(name), "Unknown Phone Configuration", "phone configuration fields must be known before an Amazon Connect request can be sent")
			}
		}
	}
	if hierarchyGroupID.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("hierarchy_group_id"), "Unknown Hierarchy Group ID", "hierarchy_group_id must be known before an Amazon Connect request can be sent")
	}
	if directoryUserID.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("directory_user_id"), "Unknown Directory User ID", "directory_user_id must be known before an Amazon Connect request can be sent")
	}
	return diagnostics
}

func userAttributeIsUnknown(value attr.Value) bool {
	return value != nil && value.IsUnknown()
}

func userApplyNestedConfigMask(planned, configured types.Object, attributeTypes map[string]attr.Type) types.Object {
	if configured.IsNull() || configured.IsUnknown() {
		return types.ObjectNull(attributeTypes)
	}
	values := make(map[string]attr.Value, len(attributeTypes))
	for name, attributeType := range attributeTypes {
		values[name] = userNullAttributeValue(attributeType)
	}
	if !planned.IsNull() && !planned.IsUnknown() {
		for name, value := range planned.Attributes() {
			values[name] = value
		}
	}
	for name, value := range configured.Attributes() {
		if value.IsNull() {
			values[name] = userNullAttributeValue(attributeTypes[name])
		}
	}
	return types.ObjectValueMust(attributeTypes, values)
}

func userNullAttributeValue(attributeType attr.Type) attr.Value {
	switch attributeType {
	case types.StringType:
		return types.StringNull()
	case types.BoolType:
		return types.BoolNull()
	case types.Int64Type:
		return types.Int64Null()
	default:
		panic(fmt.Sprintf("unsupported Connect user nested attribute type %T", attributeType))
	}
}

func overlayUserResourceModel(state, desired userResourceModel, tags map[string]string) userResourceModel {
	if !desired.ARN.IsUnknown() {
		state.ARN = desired.ARN
	}
	if !desired.Username.IsUnknown() {
		state.Username = desired.Username
	}
	if !desired.RoutingProfileID.IsUnknown() {
		state.RoutingProfileID = desired.RoutingProfileID
	}
	if !desired.SecurityProfileIDs.IsUnknown() {
		state.SecurityProfileIDs = desired.SecurityProfileIDs
	}
	state.IdentityInfo = overlayUserObject(state.IdentityInfo, desired.IdentityInfo, userIdentityInfoAttributeTypes)
	state.PhoneConfig = overlayUserObject(state.PhoneConfig, desired.PhoneConfig, userPhoneConfigAttributeTypes)
	if !desired.HierarchyGroupID.IsUnknown() {
		state.HierarchyGroupID = desired.HierarchyGroupID
	}
	if !desired.DirectoryUserID.IsUnknown() {
		state.DirectoryUserID = desired.DirectoryUserID
	}
	if !desired.Tags.IsUnknown() {
		state.Tags = desired.Tags
	}
	if !desired.TagsAll.IsUnknown() {
		state.TagsAll = desired.TagsAll
	} else if tags != nil {
		state.TagsAll = dataTableStringMapValue(tags)
	}
	return state
}

func overlayUserObject(state, desired types.Object, attributeTypes map[string]attr.Type) types.Object {
	if desired.IsUnknown() {
		return state
	}
	if desired.IsNull() {
		return types.ObjectNull(attributeTypes)
	}
	values := make(map[string]attr.Value, len(attributeTypes))
	for name, attributeType := range attributeTypes {
		values[name] = userNullAttributeValue(attributeType)
	}
	if !state.IsNull() && !state.IsUnknown() {
		for name, value := range state.Attributes() {
			values[name] = value
		}
	}
	for name, value := range desired.Attributes() {
		if value != nil && !value.IsUnknown() {
			values[name] = value
		}
	}
	return types.ObjectValueMust(attributeTypes, values)
}

func (r *userResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ctx, finish := logging.Start(ctx, "userResource.Delete", &resp.Diagnostics)
	defer finish()

	var state userResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.Adopted.IsNull() || state.Adopted.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("adopted"), "Unknown Connect User Ownership", "Delete requires a known adopted value; no AWS delete request was sent and Terraform state was retained")
		return
	}
	if state.Adopted.ValueBool() && !state.DestroyAdopted.ValueBool() {
		tflog.Debug(ctx, "Retaining adopted Connect user during delete", map[string]any{
			"decision": "retain_adopted_connect_user",
		})
		return
	}
	if !r.requireClient(&resp.Diagnostics) {
		return
	}
	instanceID, userID, diagnostics := userResourceIdentity(state)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.DeleteUser(ctx, &awsconnect.DeleteUserInput{InstanceId: aws.String(instanceID), UserId: aws.String(userID)})
	if err != nil && !isConnectUserNotFound(err) {
		resp.Diagnostics.AddError("Unable to Delete Connect User", fmt.Sprintf("Could not delete Connect user %q: %s", userID, err))
	}
}

func (r *userResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ctx, finish := logging.Start(ctx, "userResource.ImportState", &resp.Diagnostics)
	defer finish()

	instanceID, userID, found := strings.Cut(req.ID, ":")
	if !found || instanceID == "" || userID == "" || strings.Contains(userID, ":") || strings.TrimSpace(instanceID) != instanceID || strings.TrimSpace(userID) != userID {
		resp.Diagnostics.AddError("Unexpected Import Identifier", fmt.Sprintf("expected import identifier with format instance_id:user_id; got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("instance_id"), instanceID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), userID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("adopt_existing"), false)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("adopted"), true)...)
}

func (r *userResource) requireClient(diagnostics *diag.Diagnostics) bool {
	if r.client != nil {
		return true
	}
	diagnostics.AddError("Amazon Connect Client Not Configured", "The provider did not configure an Amazon Connect client.")
	return false
}

func (r *userResource) findUserByUsername(ctx context.Context, instanceID, username string) (*userRemote, error) {
	matches, err := r.listUsersByUsername(ctx, instanceID, username)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, nil
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("found %d users with the exact username %q; adoption is ambiguous", len(matches), username)
	}
	userID := aws.ToString(matches[0].Id)
	if userID == "" {
		return nil, fmt.Errorf("ListUsers returned an exact username match without a user identifier")
	}
	remote, err := r.describeUser(ctx, instanceID, userID)
	if err != nil {
		return nil, err
	}
	if aws.ToString(remote.user.Username) != username {
		return nil, fmt.Errorf("described user %q did not confirm exact username %q", userID, username)
	}
	return remote, nil
}

func (r *userResource) listUsersByUsername(ctx context.Context, instanceID, username string) ([]connecttypes.UserSummary, error) {
	var matches []connecttypes.UserSummary
	seenTokens := make(map[string]struct{})
	var nextToken *string
	for {
		output, err := r.client.ListUsers(ctx, &awsconnect.ListUsersInput{InstanceId: aws.String(instanceID), MaxResults: aws.Int32(userMaxUsersPerPage), NextToken: nextToken})
		if err != nil {
			return nil, fmt.Errorf("could not list Connect users: %w", err)
		}
		if output == nil {
			return nil, fmt.Errorf("ListUsers returned an empty response")
		}
		for _, user := range output.UserSummaryList {
			if aws.ToString(user.Username) == "" {
				return nil, fmt.Errorf("ListUsers returned a user summary without a username; exact adoption cannot be confirmed")
			}
			if aws.ToString(user.Username) == username {
				matches = append(matches, user)
			}
		}
		hasNextPage := output.NextToken != nil && aws.ToString(output.NextToken) != ""
		logging.Page(ctx, "ListUsers", len(seenTokens)+1, len(output.UserSummaryList), hasNextPage)
		if !hasNextPage {
			break
		}
		token := aws.ToString(output.NextToken)
		if _, seen := seenTokens[token]; seen {
			return nil, fmt.Errorf("ListUsers returned a repeated continuation token")
		}
		seenTokens[token] = struct{}{}
		nextToken = output.NextToken
	}
	return matches, nil
}

func (r *userResource) findUserAfterCreateConflict(ctx context.Context, instanceID, username string) (*userRemote, error) {
	for attempt := 0; attempt < maxUserAdoptionLookupsAfter409; attempt++ {
		remote, err := r.findUserByUsername(ctx, instanceID, username)
		if err == nil && remote != nil {
			return remote, nil
		}
		if err != nil && !isConnectUserNotFound(err) {
			return nil, err
		}
		if attempt+1 == maxUserAdoptionLookupsAfter409 {
			return nil, nil
		}
		timer := time.NewTimer(userAdoptionLookupBackoff * time.Duration(attempt+1))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, nil
}

func (r *userResource) describeUser(ctx context.Context, instanceID, userID string) (*userRemote, error) {
	output, err := r.client.DescribeUser(ctx, &awsconnect.DescribeUserInput{InstanceId: aws.String(instanceID), UserId: aws.String(userID)})
	if err != nil {
		return nil, err
	}
	if output == nil || output.User == nil || aws.ToString(output.User.Id) == "" {
		return nil, fmt.Errorf("DescribeUser returned no user details or stable user identifier")
	}
	if aws.ToString(output.User.Id) != userID {
		return nil, fmt.Errorf("DescribeUser returned user identifier %q for requested user %q", aws.ToString(output.User.Id), userID)
	}
	if aws.ToString(output.User.Username) == "" || aws.ToString(output.User.RoutingProfileId) == "" || len(output.User.SecurityProfileIds) == 0 {
		return nil, fmt.Errorf("DescribeUser returned incomplete username, routing profile, or security profile data")
	}
	return &userRemote{user: output.User}, nil
}

func (r *userResource) reconcileUser(ctx context.Context, instanceID, userID string, remote *connecttypes.User, desired userResourceModel, tags map[string]string) error {
	if remote == nil || aws.ToString(remote.Id) != userID {
		return fmt.Errorf("the remote user identity does not match the configured user_id")
	}
	if desired.Username.IsNull() || desired.Username.IsUnknown() || desired.Username.ValueString() == "" || aws.ToString(remote.Username) != desired.Username.ValueString() {
		return fmt.Errorf("the remote username differs from the configured immutable username")
	}
	var routingProfileID string
	if !desired.RoutingProfileID.IsNull() {
		value, diagnostics := requiredStringValue(desired.RoutingProfileID, path.Root("routing_profile_id"))
		if diagnostics.HasError() {
			return fmt.Errorf("routing_profile_id is invalid: %s", diagnostics[0].Detail())
		}
		routingProfileID = value
	}
	var securityProfileIDs []string
	if !desired.SecurityProfileIDs.IsNull() {
		values, diagnostics := userSecurityProfileIDsFromTerraform(ctx, desired.SecurityProfileIDs)
		if diagnostics.HasError() {
			return fmt.Errorf("security_profile_ids are invalid: %s", diagnostics[0].Detail())
		}
		securityProfileIDs = values
	}
	identity, manageIdentity := desiredUserIdentity(desired.IdentityInfo, remote.IdentityInfo)
	phone, managePhone, err := desiredUserPhoneConfig(desired.PhoneConfig, remote.PhoneConfig)
	if err != nil {
		return err
	}
	phoneChanged := managePhone && !equalUserPhoneConfig(remote.PhoneConfig, phone)
	if phoneChanged {
		if err := validateLegacyUserPhoneConfigMutation(remote, phone); err != nil {
			return err
		}
	}
	var desiredHierarchy *string
	manageHierarchy := !desired.HierarchyGroupID.IsNull() && !desired.HierarchyGroupID.IsUnknown()
	if manageHierarchy && desired.HierarchyGroupID.ValueString() != "" {
		desiredHierarchy = aws.String(desired.HierarchyGroupID.ValueString())
	}
	if tags != nil && tagChangesNeeded(remote.Tags, tags, r.tagConfig) && aws.ToString(remote.Arn) == "" {
		return fmt.Errorf("cannot reconcile tags because Amazon Connect returned no user ARN")
	}
	if routingProfileID != "" && aws.ToString(remote.RoutingProfileId) != routingProfileID {
		tflog.Debug(ctx, "Reconciling Connect user", map[string]any{"operation": "UpdateUserRoutingProfile"})
		if _, err := r.client.UpdateUserRoutingProfile(ctx, &awsconnect.UpdateUserRoutingProfileInput{InstanceId: aws.String(instanceID), UserId: aws.String(userID), RoutingProfileId: aws.String(routingProfileID)}); err != nil {
			return fmt.Errorf("could not update routing profile: %w", err)
		}
	}
	if securityProfileIDs != nil && !equalUserStrings(remote.SecurityProfileIds, securityProfileIDs) {
		tflog.Debug(ctx, "Reconciling Connect user", map[string]any{"operation": "UpdateUserSecurityProfiles"})
		if _, err := r.client.UpdateUserSecurityProfiles(ctx, &awsconnect.UpdateUserSecurityProfilesInput{InstanceId: aws.String(instanceID), UserId: aws.String(userID), SecurityProfileIds: securityProfileIDs}); err != nil {
			return fmt.Errorf("could not update security profiles: %w", err)
		}
	}
	if manageIdentity && !equalUserIdentity(remote.IdentityInfo, identity) {
		tflog.Debug(ctx, "Reconciling Connect user", map[string]any{"operation": "UpdateUserIdentityInfo"})
		if _, err := r.client.UpdateUserIdentityInfo(ctx, &awsconnect.UpdateUserIdentityInfoInput{InstanceId: aws.String(instanceID), UserId: aws.String(userID), IdentityInfo: identity}); err != nil {
			return fmt.Errorf("could not update identity information: %w", err)
		}
	}
	if phoneChanged {
		tflog.Debug(ctx, "Reconciling Connect user", map[string]any{"operation": "UpdateUserPhoneConfig"})
		if _, err := r.client.UpdateUserPhoneConfig(ctx, &awsconnect.UpdateUserPhoneConfigInput{InstanceId: aws.String(instanceID), UserId: aws.String(userID), PhoneConfig: phone}); err != nil {
			return fmt.Errorf("could not update phone configuration: %w", err)
		}
	}
	if manageHierarchy {
		if !equalUserOptionalString(remote.HierarchyGroupId, desiredHierarchy) {
			tflog.Debug(ctx, "Reconciling Connect user", map[string]any{"operation": "UpdateUserHierarchy"})
			if _, err := r.client.UpdateUserHierarchy(ctx, &awsconnect.UpdateUserHierarchyInput{InstanceId: aws.String(instanceID), UserId: aws.String(userID), HierarchyGroupId: desiredHierarchy}); err != nil {
				return fmt.Errorf("could not update hierarchy group: %w", err)
			}
		}
	}
	if tags != nil {
		if err := reconcileDataTableTags(ctx, r.client, aws.ToString(remote.Arn), remote.Tags, tags, r.tagConfig); err != nil {
			return fmt.Errorf("could not reconcile tags: %w", err)
		}
	}
	return nil
}

func tagChangesNeeded(remote, desired map[string]string, config conns.TagConfig) bool {
	return !maps.Equal(filterDataTableTags(remote, config), desired)
}

func userResourceIdentity(model userResourceModel) (string, string, diag.Diagnostics) {
	instanceID, instanceDiagnostics := requiredStringValue(model.InstanceID, path.Root("instance_id"))
	userID, userDiagnostics := requiredStringValue(model.UserID, path.Root("user_id"))
	var diagnostics diag.Diagnostics
	diagnostics.Append(instanceDiagnostics...)
	diagnostics.Append(userDiagnostics...)
	return instanceID, userID, diagnostics
}

func missingUserCreationProfiles(routing types.String, security types.Set) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	if routing.IsNull() {
		diagnostics.AddAttributeError(path.Root("routing_profile_id"), "Missing Connect User Routing Profile", "Set routing_profile_id to create an Amazon Connect user. It can be omitted when adopting an existing user.")
	}
	if security.IsNull() {
		diagnostics.AddAttributeError(path.Root("security_profile_ids"), "Missing Connect User Security Profiles", "Set security_profile_ids to create an Amazon Connect user. It can be omitted when adopting an existing user.")
	}
	return diagnostics
}

func preserveUserTags(configured types.Map, adoptExisting, adopted types.Bool) bool {
	return configured.IsNull() && (adopted.ValueBool() || adopted.IsUnknown() && (adoptExisting.IsUnknown() || adoptExisting.ValueBool()))
}

func userEffectiveTags(value types.Map, config conns.TagConfig, diagnostics *diag.Diagnostics) map[string]string {
	tags, known, tagDiagnostics := dataTableEffectiveTagsFromTerraform(value, config)
	diagnostics.Append(tagDiagnostics...)
	if !known {
		diagnostics.AddAttributeError(path.Root("tags"), "Unknown Connect User Tags", "tags must be known before an Amazon Connect request can be sent")
	}
	return tags
}

func userSecurityProfileIDsFromTerraform(ctx context.Context, value types.Set) ([]string, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if value.IsNull() || value.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("security_profile_ids"), "Unknown Security Profiles", "security_profile_ids must be known before sending an Amazon Connect request")
		return nil, diagnostics
	}
	var values []types.String
	diagnostics.Append(value.ElementsAs(ctx, &values, false)...)
	if diagnostics.HasError() {
		return nil, diagnostics
	}
	if len(values) < 1 || len(values) > 10 {
		diagnostics.AddAttributeError(path.Root("security_profile_ids"), "Invalid Security Profile Count", "security_profile_ids must contain between 1 and 10 unique identifiers")
		return nil, diagnostics
	}
	result := make([]string, 0, len(values))
	for _, item := range values {
		if item.IsNull() || item.IsUnknown() || item.ValueString() == "" {
			diagnostics.AddAttributeError(path.Root("security_profile_ids"), "Invalid Security Profile ID", "security_profile_ids elements must be known, non-empty strings")
			return nil, diagnostics
		}
		result = append(result, item.ValueString())
	}
	sort.Strings(result)
	return result, diagnostics
}

func createConnectUserInput(model userResourceModel, instanceID, username, routingProfileID string, securityProfileIDs []string, tags map[string]string) (*awsconnect.CreateUserInput, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	identity, identityDiagnostics := createUserIdentity(model.IdentityInfo)
	diagnostics.Append(identityDiagnostics...)
	phone, phoneDiagnostics := createUserPhoneConfig(model.PhoneConfig)
	diagnostics.Append(phoneDiagnostics...)
	if diagnostics.HasError() {
		return nil, diagnostics
	}
	if model.DirectoryUserID.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("directory_user_id"), "Unknown Directory User ID", "directory_user_id must be known when creating an Amazon Connect user")
		return nil, diagnostics
	}
	if model.HierarchyGroupID.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("hierarchy_group_id"), "Unknown Hierarchy Group ID", "hierarchy_group_id must be known when creating an Amazon Connect user")
		return nil, diagnostics
	}
	var hierarchyID *string
	if !model.HierarchyGroupID.IsNull() && model.HierarchyGroupID.ValueString() != "" {
		hierarchyID = aws.String(model.HierarchyGroupID.ValueString())
	}
	return &awsconnect.CreateUserInput{
		InstanceId:         aws.String(instanceID),
		Username:           aws.String(username),
		IdentityInfo:       identity,
		RoutingProfileId:   aws.String(routingProfileID),
		SecurityProfileIds: securityProfileIDs,
		PhoneConfig:        phone,
		HierarchyGroupId:   hierarchyID,
		DirectoryUserId:    userOptionalString(model.DirectoryUserID),
		Tags:               tags,
	}, diagnostics
}

func createUserIdentity(value types.Object) (*connecttypes.UserIdentityInfo, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if value.IsNull() {
		return nil, nil
	}
	if value.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("identity_info"), "Unknown Identity Information", "identity_info must be known when creating a user")
		return nil, diagnostics
	}
	model := userIdentityInfoFromObject(value)
	for name, field := range map[string]types.String{
		"first_name":      model.FirstName,
		"last_name":       model.LastName,
		"email":           model.Email,
		"secondary_email": model.SecondaryEmail,
		"mobile":          model.Mobile,
	} {
		if field.IsUnknown() {
			diagnostics.AddAttributeError(path.Root("identity_info").AtName(name), "Unknown Identity Information", "identity fields must be known when creating a user")
		}
	}
	if diagnostics.HasError() {
		return nil, diagnostics
	}
	return &connecttypes.UserIdentityInfo{
		FirstName:      userOptionalString(model.FirstName),
		LastName:       userOptionalString(model.LastName),
		Email:          userOptionalString(model.Email),
		SecondaryEmail: userOptionalString(model.SecondaryEmail),
		Mobile:         userOptionalString(model.Mobile),
	}, diagnostics
}

func createUserPhoneConfig(value types.Object) (*connecttypes.UserPhoneConfig, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if value.IsNull() || value.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("phone_config"), "Missing Phone Configuration", "phone_config with phone_type is required when creating a new user")
		return nil, diagnostics
	}
	model := userPhoneConfigFromObject(value)
	phoneType, phoneTypeDiagnostics := requiredStringValue(model.PhoneType, path.Root("phone_config").AtName("phone_type"))
	diagnostics.Append(phoneTypeDiagnostics...)
	if diagnostics.HasError() {
		return nil, diagnostics
	}
	if model.AfterContactWorkTimeLimit.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("phone_config").AtName("after_contact_work_time_limit"), "Unknown Phone Configuration", "after_contact_work_time_limit must be known when creating a user")
		return nil, diagnostics
	}
	var afterContactWorkLimit int64
	if !model.AfterContactWorkTimeLimit.IsNull() {
		afterContactWorkLimit = model.AfterContactWorkTimeLimit.ValueInt64()
	}
	if afterContactWorkLimit < 0 || afterContactWorkLimit > 2_000_000 {
		diagnostics.AddAttributeError(path.Root("phone_config").AtName("after_contact_work_time_limit"), "Invalid ACW Timeout", "after_contact_work_time_limit must be between 0 and 2000000 seconds")
		return nil, diagnostics
	}
	if model.AutoAccept.IsUnknown() || model.PersistentConnection.IsUnknown() || model.DeskPhoneNumber.IsUnknown() {
		diagnostics.AddAttributeError(path.Root("phone_config"), "Unknown Phone Configuration", "phone_config values must be known when creating a user")
		return nil, diagnostics
	}
	autoAccept := !model.AutoAccept.IsNull() && model.AutoAccept.ValueBool()
	return &connecttypes.UserPhoneConfig{
		PhoneType:                 connecttypes.PhoneType(phoneType),
		AutoAccept:                autoAccept,
		AfterContactWorkTimeLimit: int32(afterContactWorkLimit),
		DeskPhoneNumber:           userOptionalString(model.DeskPhoneNumber),
		PersistentConnection:      userOptionalBool(model.PersistentConnection),
	}, diagnostics
}

func desiredUserIdentity(model types.Object, remote *connecttypes.UserIdentityInfo) (*connecttypes.UserIdentityInfo, bool) {
	if model.IsNull() || model.IsUnknown() {
		return nil, false
	}
	configured := userIdentityInfoFromObject(model)
	return &connecttypes.UserIdentityInfo{
		FirstName:      userPreserveString(configured.FirstName, userRemoteIdentityField(remote, "first_name")),
		LastName:       userPreserveString(configured.LastName, userRemoteIdentityField(remote, "last_name")),
		Email:          userPreserveString(configured.Email, userRemoteIdentityField(remote, "email")),
		SecondaryEmail: userPreserveString(configured.SecondaryEmail, userRemoteIdentityField(remote, "secondary_email")),
		Mobile:         userPreserveString(configured.Mobile, userRemoteIdentityField(remote, "mobile")),
	}, true
}

func desiredUserPhoneConfig(model types.Object, remote *connecttypes.UserPhoneConfig) (*connecttypes.UserPhoneConfig, bool, error) {
	if model.IsNull() || model.IsUnknown() {
		return nil, false, nil
	}
	configured := userPhoneConfigFromObject(model)
	phoneType := configured.PhoneType
	if phoneType.IsNull() || phoneType.IsUnknown() {
		if remote == nil || remote.PhoneType == "" {
			return nil, false, fmt.Errorf("phone_config.phone_type must be provided when the remote user has no legacy phone configuration")
		}
		phoneType = types.StringValue(string(remote.PhoneType))
	}
	afterContactWorkLimit := int64(0)
	if remote != nil {
		afterContactWorkLimit = int64(remote.AfterContactWorkTimeLimit)
	}
	if !configured.AfterContactWorkTimeLimit.IsNull() && !configured.AfterContactWorkTimeLimit.IsUnknown() {
		afterContactWorkLimit = configured.AfterContactWorkTimeLimit.ValueInt64()
	}
	autoAccept := false
	if remote != nil {
		autoAccept = remote.AutoAccept
	}
	if !configured.AutoAccept.IsNull() && !configured.AutoAccept.IsUnknown() {
		autoAccept = configured.AutoAccept.ValueBool()
	}
	deskPhoneNumber := userRemoteDeskPhoneNumber(remote)
	if !configured.DeskPhoneNumber.IsNull() && !configured.DeskPhoneNumber.IsUnknown() {
		deskPhoneNumber = aws.String(configured.DeskPhoneNumber.ValueString())
	}
	persistentConnection := userRemotePersistentConnection(remote)
	if !configured.PersistentConnection.IsNull() && !configured.PersistentConnection.IsUnknown() {
		persistentConnection = aws.Bool(configured.PersistentConnection.ValueBool())
	}
	if afterContactWorkLimit < 0 || afterContactWorkLimit > 2_000_000 {
		return nil, false, fmt.Errorf("phone_config.after_contact_work_time_limit must be between 0 and 2000000 seconds")
	}
	return &connecttypes.UserPhoneConfig{
		PhoneType:                 connecttypes.PhoneType(phoneType.ValueString()),
		AfterContactWorkTimeLimit: int32(afterContactWorkLimit),
		AutoAccept:                autoAccept,
		DeskPhoneNumber:           deskPhoneNumber,
		PersistentConnection:      persistentConnection,
	}, true, nil
}

func validateLegacyUserPhoneConfigMutation(remote *connecttypes.User, desired *connecttypes.UserPhoneConfig) error {
	for _, config := range remote.AfterContactWorkConfigs {
		if config.AfterContactWorkConfig != nil && config.AfterContactWorkConfig.AfterContactWorkTimeLimit != desired.AfterContactWorkTimeLimit {
			return fmt.Errorf("cannot update legacy phone_config: channel %q has a different channel-specific ACW timeout, and UpdateUserPhoneConfig applies one timeout to all channels", config.Channel)
		}
		if config.AgentFirstCallbackAfterContactWorkConfig != nil && config.AgentFirstCallbackAfterContactWorkConfig.AfterContactWorkTimeLimit != desired.AfterContactWorkTimeLimit {
			return fmt.Errorf("cannot update legacy phone_config: agent-first callback ACW settings would be changed by the global timeout")
		}
	}
	for _, config := range remote.AutoAcceptConfigs {
		if config.AgentFirstCallbackAutoAccept != nil && *config.AgentFirstCallbackAutoAccept != desired.AutoAccept {
			return fmt.Errorf("cannot update legacy phone_config: agent-first callback auto-accept settings would be changed by the global setting")
		}
	}
	return nil
}

func userResourceModelFromRemote(remote *userRemote, prior userResourceModel, config conns.TagConfig) (userResourceModel, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if remote == nil || remote.user == nil {
		diagnostics.AddError("Invalid Connect User Response", "Amazon Connect returned no user details")
		return userResourceModel{}, diagnostics
	}
	user := remote.user
	identity := userIdentityInfoObject(user.IdentityInfo)
	phone := userPhoneConfigObject(user.PhoneConfig)
	securityIDs := userStringSet(user.SecurityProfileIds)
	state := userResourceModel{
		InstanceID:         prior.InstanceID,
		UserID:             types.StringValue(aws.ToString(user.Id)),
		ARN:                userOptionalStringValue(user.Arn),
		Username:           userOptionalStringValue(user.Username),
		IdentityInfo:       identity,
		RoutingProfileID:   userOptionalStringValue(user.RoutingProfileId),
		SecurityProfileIDs: securityIDs,
		PhoneConfig:        phone,
		HierarchyGroupID:   types.StringValue(aws.ToString(user.HierarchyGroupId)),
		DirectoryUserID:    userOptionalStringValue(user.DirectoryUserId),
		AdoptExisting:      prior.AdoptExisting,
		Adopted:            prior.Adopted,
		PasswordWO:         types.StringNull(),
		Tags:               dataTableTagsForRead(prior.Tags, user.Tags, config),
		TagsAll:            dataTableStringMapValue(filterDataTableTags(user.Tags, config)),
	}
	return state, diagnostics
}

func userIdentityInfoObject(value *connecttypes.UserIdentityInfo) types.Object {
	if value == nil {
		return types.ObjectNull(userIdentityInfoAttributeTypes)
	}
	return types.ObjectValueMust(userIdentityInfoAttributeTypes, map[string]attr.Value{
		"first_name":      userOptionalStringValue(value.FirstName),
		"last_name":       userOptionalStringValue(value.LastName),
		"email":           userOptionalStringValue(value.Email),
		"secondary_email": userOptionalStringValue(value.SecondaryEmail),
		"mobile":          userOptionalStringValue(value.Mobile),
	})
}

func userPhoneConfigObject(value *connecttypes.UserPhoneConfig) types.Object {
	if value == nil {
		return types.ObjectNull(userPhoneConfigAttributeTypes)
	}
	return types.ObjectValueMust(userPhoneConfigAttributeTypes, map[string]attr.Value{
		"phone_type":                    userStringValueOrNull(string(value.PhoneType)),
		"auto_accept":                   types.BoolValue(value.AutoAccept),
		"after_contact_work_time_limit": types.Int64Value(int64(value.AfterContactWorkTimeLimit)),
		"desk_phone_number":             userOptionalStringValue(value.DeskPhoneNumber),
		"persistent_connection":         userOptionalBoolValue(value.PersistentConnection),
	})
}

func userIdentityInfoFromObject(value types.Object) userIdentityInfoModel {
	if value.IsNull() || value.IsUnknown() {
		return userIdentityInfoModel{}
	}
	attributes := value.Attributes()
	return userIdentityInfoModel{
		FirstName:      userObjectString(attributes, "first_name"),
		LastName:       userObjectString(attributes, "last_name"),
		Email:          userObjectString(attributes, "email"),
		SecondaryEmail: userObjectString(attributes, "secondary_email"),
		Mobile:         userObjectString(attributes, "mobile"),
	}
}

func userPhoneConfigFromObject(value types.Object) userPhoneConfigModel {
	if value.IsNull() || value.IsUnknown() {
		return userPhoneConfigModel{}
	}
	attributes := value.Attributes()
	return userPhoneConfigModel{
		PhoneType:                 userObjectString(attributes, "phone_type"),
		AutoAccept:                userObjectBool(attributes, "auto_accept"),
		AfterContactWorkTimeLimit: userObjectInt64(attributes, "after_contact_work_time_limit"),
		DeskPhoneNumber:           userObjectString(attributes, "desk_phone_number"),
		PersistentConnection:      userObjectBool(attributes, "persistent_connection"),
	}
}

func userObjectString(attributes map[string]attr.Value, key string) types.String {
	if value, ok := attributes[key].(types.String); ok {
		return value
	}
	return types.StringNull()
}

func userObjectBool(attributes map[string]attr.Value, key string) types.Bool {
	if value, ok := attributes[key].(types.Bool); ok {
		return value
	}
	return types.BoolNull()
}

func userObjectInt64(attributes map[string]attr.Value, key string) types.Int64 {
	if value, ok := attributes[key].(types.Int64); ok {
		return value
	}
	return types.Int64Null()
}

func userPreserveString(configured types.String, remote *string) *string {
	if configured.IsNull() || configured.IsUnknown() {
		return remote
	}
	return aws.String(configured.ValueString())
}

func userRemoteIdentityField(value *connecttypes.UserIdentityInfo, name string) *string {
	if value == nil {
		return nil
	}
	switch name {
	case "first_name":
		return value.FirstName
	case "last_name":
		return value.LastName
	case "email":
		return value.Email
	case "secondary_email":
		return value.SecondaryEmail
	case "mobile":
		return value.Mobile
	default:
		return nil
	}
}

func userRemoteDeskPhoneNumber(value *connecttypes.UserPhoneConfig) *string {
	if value == nil {
		return nil
	}
	return value.DeskPhoneNumber
}

func userRemotePersistentConnection(value *connecttypes.UserPhoneConfig) *bool {
	if value == nil {
		return nil
	}
	return value.PersistentConnection
}

type userSecurityProfileIDsValidator struct{}

func (userSecurityProfileIDsValidator) Description(context.Context) string {
	return "must contain between 1 and 10 non-empty security profile identifiers"
}

func (v userSecurityProfileIDsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (userSecurityProfileIDsValidator) ValidateSet(ctx context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	var values []types.String
	resp.Diagnostics.Append(req.ConfigValue.ElementsAs(ctx, &values, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	known := 0
	for _, value := range values {
		if value.IsUnknown() {
			continue
		}
		known++
		if value.IsNull() || value.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Security Profile ID", "security_profile_ids elements must be non-empty strings")
		}
	}
	if len(values) == 0 || known > 10 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Security Profile Count", "security_profile_ids must contain between 1 and 10 unique identifiers")
	}
}

func userOptionalString(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	return aws.String(value.ValueString())
}

func userOptionalBool(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	return aws.Bool(value.ValueBool())
}

func userOptionalStringValue(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

func userOptionalBoolValue(value *bool) types.Bool {
	if value == nil {
		return types.BoolNull()
	}
	return types.BoolValue(*value)
}

func userStringValueOrNull(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

func userStringSet(values []string) types.Set {
	attributes := make([]attr.Value, 0, len(values))
	for _, value := range values {
		attributes = append(attributes, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, attributes)
}

func equalUserStrings(left, right []string) bool {
	leftCopy := append([]string(nil), left...)
	rightCopy := append([]string(nil), right...)
	sort.Strings(leftCopy)
	sort.Strings(rightCopy)
	if len(leftCopy) != len(rightCopy) {
		return false
	}
	for index := range leftCopy {
		if leftCopy[index] != rightCopy[index] {
			return false
		}
	}
	return true
}

func equalUserIdentity(left, right *connecttypes.UserIdentityInfo) bool {
	if left == nil || right == nil {
		return left == right
	}
	return equalUserOptionalString(left.FirstName, right.FirstName) &&
		equalUserOptionalString(left.LastName, right.LastName) &&
		equalUserOptionalString(left.Email, right.Email) &&
		equalUserOptionalString(left.SecondaryEmail, right.SecondaryEmail) &&
		equalUserOptionalString(left.Mobile, right.Mobile)
}

func equalUserPhoneConfig(left, right *connecttypes.UserPhoneConfig) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.PhoneType == right.PhoneType &&
		left.AutoAccept == right.AutoAccept &&
		left.AfterContactWorkTimeLimit == right.AfterContactWorkTimeLimit &&
		equalUserOptionalString(left.DeskPhoneNumber, right.DeskPhoneNumber) &&
		equalUserOptionalBool(left.PersistentConnection, right.PersistentConnection)
}

func equalUserOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func equalUserOptionalBool(left, right *bool) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func isConnectDuplicateUser(err error) bool {
	var duplicate *connecttypes.DuplicateResourceException
	return errors.As(err, &duplicate)
}

func isConnectUserNotFound(err error) bool {
	var notFound *connecttypes.ResourceNotFoundException
	return errors.As(err, &notFound)
}

func userCreateErrorDetail(err error, password types.String) string {
	if err == nil {
		return "Amazon Connect returned an empty error response"
	}
	if !password.IsNull() && !password.IsUnknown() {
		return "Amazon Connect returned an error; response details are omitted because password_wo was supplied"
	}
	return err.Error()
}
