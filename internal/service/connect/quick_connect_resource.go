package connect

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const quickConnectAdoptionLookupAttempts = 3

var _ resource.Resource = &quickConnectResource{}
var _ resource.ResourceWithConfigure = &quickConnectResource{}
var _ resource.ResourceWithImportState = &quickConnectResource{}
var _ resource.ResourceWithModifyPlan = &quickConnectResource{}
var _ resource.ResourceWithConfigValidators = &quickConnectResource{}

type quickConnectResourceClient interface {
	CreateQuickConnect(context.Context, *awsconnect.CreateQuickConnectInput, ...func(*awsconnect.Options)) (*awsconnect.CreateQuickConnectOutput, error)
	DeleteQuickConnect(context.Context, *awsconnect.DeleteQuickConnectInput, ...func(*awsconnect.Options)) (*awsconnect.DeleteQuickConnectOutput, error)
	DescribeQuickConnect(context.Context, *awsconnect.DescribeQuickConnectInput, ...func(*awsconnect.Options)) (*awsconnect.DescribeQuickConnectOutput, error)
	ListQuickConnects(context.Context, *awsconnect.ListQuickConnectsInput, ...func(*awsconnect.Options)) (*awsconnect.ListQuickConnectsOutput, error)
	UpdateQuickConnectConfig(context.Context, *awsconnect.UpdateQuickConnectConfigInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateQuickConnectConfigOutput, error)
	UpdateQuickConnectName(context.Context, *awsconnect.UpdateQuickConnectNameInput, ...func(*awsconnect.Options)) (*awsconnect.UpdateQuickConnectNameOutput, error)
	connectTagClient
}

type quickConnectResource struct {
	client    quickConnectResourceClient
	tagConfig conns.TagConfig
}

type quickConnectResourceModel struct {
	InstanceID     types.String `tfsdk:"instance_id"`
	QuickConnectID types.String `tfsdk:"quick_connect_id"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	Type           types.String `tfsdk:"type"`
	Config         types.Object `tfsdk:"config"`
	Tags           types.Map    `tfsdk:"tags"`
	TagsAll        types.Map    `tfsdk:"tags_all"`
	AdoptExisting  types.Bool   `tfsdk:"adopt_existing"`
	Adopted        types.Bool   `tfsdk:"adopted"`
	DestroyAdopted types.Bool   `tfsdk:"destroy_adopted"`
}

type quickConnectConfigModel struct {
	UserID        types.String `tfsdk:"user_id"`
	QueueID       types.String `tfsdk:"queue_id"`
	PhoneNumber   types.String `tfsdk:"phone_number"`
	ContactFlowID types.String `tfsdk:"contact_flow_id"`
}

type quickConnectTarget struct {
	quickConnectType string
	userID           string
	queueID          string
	phoneNumber      string
	contactFlowID    string
}

type quickConnectConfiguration struct {
	instanceID          string
	name                string
	description         *string
	preserveDescription bool
	target              quickConnectTarget
}

var quickConnectConfigAttributeTypes = map[string]attr.Type{
	"user_id":         types.StringType,
	"queue_id":        types.StringType,
	"phone_number":    types.StringType,
	"contact_flow_id": types.StringType,
}

func QuickConnectResourceFactory() func() resource.Resource {
	return func() resource.Resource {
		return &quickConnectResource{}
	}
}

func (r *quickConnectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_connect_quick_connect"
}

func (r *quickConnectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an Amazon Connect quick connect. Set `adopt_existing = true` to adopt a unique same-name quick connect on first apply. Adoption and same-name replacement with `create_before_destroy` are unsupported together: Terraform may adopt the old ID during creation, then delete that same object while destroying the prior instance.",
		Attributes: map[string]schema.Attribute{
			"instance_id": schema.StringAttribute{
				MarkdownDescription: "Amazon Connect instance identifier.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringConstraintValidator{attributeName: "instance_id", minLength: 1, maxLength: 100}},
			},
			"quick_connect_id": schema.StringAttribute{
				MarkdownDescription: "Quick-connect identifier used by queue association resources and import.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Unique quick-connect name within the instance. Name changes are applied in place.",
				Required:            true,
				Validators:          []validator.String{stringConstraintValidator{attributeName: "name", minLength: 1, maxLength: 127}},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Optional quick-connect description. Omitting it preserves the current value during adoption and updates. Set it to an empty string to clear it.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:          []validator.String{stringConstraintValidator{attributeName: "description", minLength: 0, maxLength: 250, allowLineBreaks: true}},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Quick-connect target type: USER, QUEUE, PHONE_NUMBER, or FLOW. Updates use UpdateQuickConnectConfig; native AWS behavior for every type transition has not been verified.",
				Required:            true,
				Validators:          []validator.String{stringEnumValidator{attributeName: "type", allowed: []string{"USER", "QUEUE", "PHONE_NUMBER", "FLOW"}}},
			},
			"config": schema.SingleNestedAttribute{
				MarkdownDescription: "Target fields for the selected type. USER requires user_id and contact_flow_id; QUEUE requires queue_id and contact_flow_id; PHONE_NUMBER requires phone_number; FLOW requires contact_flow_id. Other fields must be omitted.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"user_id": schema.StringAttribute{
						MarkdownDescription: "Amazon Connect user identifier for USER quick connects.",
						Optional:            true,
					},
					"queue_id": schema.StringAttribute{
						MarkdownDescription: "Amazon Connect queue identifier for QUEUE quick connects.",
						Optional:            true,
					},
					"phone_number": schema.StringAttribute{
						MarkdownDescription: "Phone number in E.164 format for PHONE_NUMBER quick connects.",
						Optional:            true,
						Validators:          []validator.String{quickConnectPhoneNumberValidator{}},
					},
					"contact_flow_id": schema.StringAttribute{
						MarkdownDescription: "Amazon Connect contact-flow identifier for USER, QUEUE, and FLOW quick connects.",
						Optional:            true,
						Validators:          []validator.String{stringConstraintValidator{attributeName: "contact_flow_id", minLength: 1, maxLength: 500}},
					},
				},
			},
			"tags": schema.MapAttribute{
				MarkdownDescription: "Resource-specific tags. Resource tags override provider default tags. Keys ignored by provider `ignore_tags` and AWS system tags are not managed.",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"tags_all": schema.MapAttribute{
				MarkdownDescription: "All non-system, non-ignored tags applied to the quick connect, including provider default tags.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"adopt_existing": schema.BoolAttribute{
				MarkdownDescription: "Opt in to adopting one exact-name quick connect on the first apply. Defaults to false. Adoption requires exactly one same-name object of the configured type.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"adopted": schema.BoolAttribute{
				MarkdownDescription: "Whether this resource adopted or imported the remote quick connect.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"destroy_adopted": schema.BoolAttribute{
				MarkdownDescription: "Allow Terraform to delete an adopted or imported quick connect during destroy or replacement. Defaults to false. Apply this setting before removing or replacing the resource so the provider can read it from state.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
		},
	}
}

func (r *quickConnectResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	_, finish := logging.Start(ctx, "quickConnectResource.Configure", &resp.Diagnostics)
	defer finish()

	if req.ProviderData == nil {
		return
	}

	factory, ok := req.ProviderData.(clientFactory)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected an Amazon Connect client factory, got %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = factory.Connect()
	if configured, ok := req.ProviderData.(*conns.Client); ok {
		r.tagConfig = cloneDataTableTagConfig(configured.TagConfig)
	}
}

func (r *quickConnectResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{quickConnectConfigValidator{}}
}

func (r *quickConnectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	ctx, finish := logging.Start(ctx, "quickConnectResource.ModifyPlan", &resp.Diagnostics)
	defer finish()

	if req.Plan.Raw.IsNull() {
		return
	}

	var planned quickConnectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tags, known, diagnostics := dataTableEffectiveTagsFromTerraform(planned.Tags, r.tagConfig)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	if known {
		planned.TagsAll = dataTableStringMapValue(tags)
	} else {
		planned.TagsAll = types.MapUnknown(types.StringType)
	}

	resp.Plan = req.Plan
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &planned)...)
}

func (r *quickConnectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ctx, finish := logging.Start(ctx, "quickConnectResource.Create", &resp.Diagnostics)
	defer finish()

	var planned quickConnectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}

	configuration, diagnostics := quickConnectConfigurationFromModel(ctx, planned)
	resp.Diagnostics.Append(diagnostics...)
	tags, tagsKnown, tagDiagnostics := dataTableEffectiveTagsFromTerraform(planned.Tags, r.tagConfig)
	resp.Diagnostics.Append(tagDiagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !tagsKnown {
		resp.Diagnostics.AddAttributeError(path.Root("tags"), "Unknown Quick Connect Tags", "tags must be known before an Amazon Connect request can be sent")
		return
	}
	if planned.AdoptExisting.IsNull() || planned.AdoptExisting.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("adopt_existing"), "Unknown Quick Connect Adoption Setting", "adopt_existing must be known before an Amazon Connect request can be sent")
		return
	}
	createDescription := configuration.description
	if createDescription != nil && *createDescription == "" {
		createDescription = nil
	}

	if planned.AdoptExisting.ValueBool() {
		matches, err := r.findQuickConnectsByName(ctx, configuration.instanceID, configuration.name)
		if err != nil {
			resp.Diagnostics.AddError("Unable to Find Quick Connect For Adoption", fmt.Sprintf("Could not list quick connects named %q: %s", configuration.name, err))
			return
		}
		if len(matches) > 1 {
			resp.Diagnostics.AddError("Ambiguous Quick Connect Adoption", fmt.Sprintf("Found %d quick connects named %q in instance %q; import one by instance_id:quick_connect_id instead of adopting by name.", len(matches), configuration.name, configuration.instanceID))
			return
		}
		if len(matches) == 1 {
			if r.rejectAdoptionTypeMismatch(resp, configuration, matches[0]) {
				return
			}
			r.adoptQuickConnect(ctx, resp, planned, configuration, tags, matches[0])
			return
		}
	}

	output, err := r.client.CreateQuickConnect(ctx, &awsconnect.CreateQuickConnectInput{
		InstanceId:         aws.String(configuration.instanceID),
		Name:               aws.String(configuration.name),
		Description:        createDescription,
		QuickConnectConfig: quickConnectAWSConfig(configuration.target),
		Tags:               tags,
	})
	if err != nil {
		if isQuickConnectDuplicate(err) {
			if planned.AdoptExisting.ValueBool() {
				tflog.Warn(ctx, "Quick-connect create conflicted with an existing object, checking for adoption", map[string]any{
					"operation": "CreateQuickConnect",
				})
				candidate, lookupErr := r.findQuickConnectAfterDuplicate(ctx, configuration.instanceID, configuration.name)
				if lookupErr != nil {
					resp.Diagnostics.AddError("Unable To Confirm Quick Connect Adoption", fmt.Sprintf("Amazon Connect reported that quick connect %q already exists, but the follow-up lookup failed: %s", configuration.name, lookupErr))
					return
				}
				if candidate != nil {
					if r.rejectAdoptionTypeMismatch(resp, configuration, *candidate) {
						return
					}
					r.adoptQuickConnect(ctx, resp, planned, configuration, tags, *candidate)
					return
				}
				resp.Diagnostics.AddError("Quick Connect Adoption Not Confirmed", fmt.Sprintf("Amazon Connect reported that quick connect %q already exists, but no exact-name match appeared after %d bounded lookups. Import the object with instance_id:quick_connect_id after identifying its ID.", configuration.name, quickConnectAdoptionLookupAttempts))
				return
			}
			resp.Diagnostics.AddError("Quick Connect Already Exists", fmt.Sprintf("A quick connect named %q already exists in instance %q. Set adopt_existing = true to opt in to unique exact-name adoption, or import it with instance_id:quick_connect_id.", configuration.name, configuration.instanceID))
			return
		}
		resp.Diagnostics.AddError("Unable to Create Quick Connect", fmt.Sprintf("Could not create quick connect %q: %s", configuration.name, err))
		return
	}

	if output == nil || aws.ToString(output.QuickConnectId) == "" {
		resp.Diagnostics.AddError("Invalid Create Quick Connect Response", "Amazon Connect returned no quick-connect identifier after creation.")
		return
	}

	state := quickConnectPlannedState(planned, aws.ToString(output.QuickConnectId), false, tags, types.StringNull())
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *quickConnectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ctx, finish := logging.Start(ctx, "quickConnectResource.Read", &resp.Diagnostics)
	defer finish()

	var state quickConnectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}

	instanceID, quickConnectID, diagnostics := quickConnectIdentity(state)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}

	remote, err := r.describeQuickConnect(ctx, instanceID, quickConnectID)
	if isQuickConnectNotFound(err) {
		tflog.Debug(ctx, "Quick connect is absent and will be removed from state", map[string]any{
			"operation":    "DescribeQuickConnect",
			"result_count": 0,
		})
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Quick Connect", fmt.Sprintf("Could not describe quick connect %q: %s", quickConnectID, err))
		return
	}

	refreshed, mappingDiagnostics := quickConnectModelFromRemote(instanceID, remote, state.Description)
	resp.Diagnostics.Append(mappingDiagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	refreshed.AdoptExisting = quickConnectAdoptExistingState(state.AdoptExisting)
	refreshed.Adopted = state.Adopted
	refreshed.DestroyAdopted = types.BoolValue(state.DestroyAdopted.ValueBool())
	refreshed.Tags = dataTableTagsForRead(state.Tags, mapStringValues(refreshed.TagsAll), r.tagConfig)
	refreshed.TagsAll = dataTableStringMapValue(filterDataTableTags(mapStringValues(refreshed.TagsAll), r.tagConfig))
	resp.Diagnostics.Append(resp.State.Set(ctx, &refreshed)...)
}

func (r *quickConnectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	ctx, finish := logging.Start(ctx, "quickConnectResource.Update", &resp.Diagnostics)
	defer finish()

	var prior quickConnectResourceModel
	var planned quickConnectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}
	if prior.Adopted.IsNull() || prior.Adopted.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("adopted"), "Unknown Quick Connect Ownership", "The provider cannot determine whether this quick connect is adopted; refusing to update it.")
		return
	}

	configuration, diagnostics := quickConnectConfigurationFromModel(ctx, planned)
	resp.Diagnostics.Append(diagnostics...)
	var configuredDescription types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("description"), &configuredDescription)...)
	if configuredDescription.IsNull() || planned.Description.IsNull() {
		configuration.description = nil
		configuration.preserveDescription = true
		if configuredDescription.IsNull() {
			tflog.Debug(ctx, "Retaining omitted quick-connect description", map[string]any{
				"operation": "UpdateQuickConnectName",
				"retained":  true,
			})
		}
	} else {
		if configuredDescription.IsUnknown() || planned.Description.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root("description"), "Unknown Quick Connect Description", "description must be known before an Amazon Connect request can be sent")
			return
		}
		configuration.description = aws.String(planned.Description.ValueString())
		configuration.preserveDescription = false
	}
	tags, tagsKnown, tagDiagnostics := dataTableEffectiveTagsFromTerraform(planned.Tags, r.tagConfig)
	resp.Diagnostics.Append(tagDiagnostics...)
	instanceID, quickConnectID, identityDiagnostics := quickConnectIdentity(prior)
	resp.Diagnostics.Append(identityDiagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !tagsKnown {
		resp.Diagnostics.AddAttributeError(path.Root("tags"), "Unknown Quick Connect Tags", "tags must be known before an Amazon Connect request can be sent")
		return
	}

	remote, err := r.describeQuickConnect(ctx, instanceID, quickConnectID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Quick Connect", fmt.Sprintf("Could not read quick connect %q before reconciliation: %s", quickConnectID, err))
		return
	}
	if err := r.reconcileQuickConnect(ctx, instanceID, quickConnectID, remote, configuration, tags); err != nil {
		resp.Diagnostics.AddError("Unable to Update Quick Connect", fmt.Sprintf("Could not reconcile quick connect %q: %s", quickConnectID, err))
		return
	}

	existingDescription := quickConnectDescriptionFromRemote(remote.Description, prior.Description)
	state := quickConnectPlannedState(planned, quickConnectID, prior.Adopted.ValueBool(), tags, existingDescription)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *quickConnectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ctx, finish := logging.Start(ctx, "quickConnectResource.Delete", &resp.Diagnostics)
	defer finish()

	var state quickConnectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}

	if state.Adopted.IsUnknown() || state.Adopted.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("adopted"), "Unknown Quick Connect Ownership", "The provider cannot determine whether this quick connect is adopted; refusing to delete it.")
		return
	}
	if state.Adopted.ValueBool() && !state.DestroyAdopted.ValueBool() {
		tflog.Debug(ctx, "Retaining adopted quick connect during delete", map[string]any{
			"operation": "DeleteQuickConnect",
			"retained":  true,
		})
		return
	}

	instanceID, quickConnectID, diagnostics := quickConnectIdentity(state)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.DeleteQuickConnect(ctx, &awsconnect.DeleteQuickConnectInput{
		InstanceId:     aws.String(instanceID),
		QuickConnectId: aws.String(quickConnectID),
	})
	if err != nil && !isQuickConnectNotFound(err) {
		resp.Diagnostics.AddError("Unable to Delete Quick Connect", fmt.Sprintf("Could not delete quick connect %q: %s", quickConnectID, err))
	}
}

func (r *quickConnectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ctx, finish := logging.Start(ctx, "quickConnectResource.ImportState", &resp.Diagnostics)
	defer finish()

	instanceID, quickConnectID, found := strings.Cut(req.ID, ":")
	if !found || instanceID == "" || quickConnectID == "" || strings.Contains(quickConnectID, ":") || strings.TrimSpace(instanceID) != instanceID || strings.TrimSpace(quickConnectID) != quickConnectID {
		resp.Diagnostics.AddError("Unexpected Import Identifier", fmt.Sprintf("expected import identifier with format instance_id:quick_connect_id; got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("instance_id"), instanceID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("quick_connect_id"), quickConnectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("adopted"), types.BoolValue(true))...)
}

func (r *quickConnectResource) requireClient(diagnostics *diag.Diagnostics) bool {
	if r.client != nil {
		return true
	}
	diagnostics.AddError("Amazon Connect Client Not Configured", "The provider did not configure an Amazon Connect client.")
	return false
}

func (r *quickConnectResource) findQuickConnectsByName(ctx context.Context, instanceID, name string) ([]connecttypes.QuickConnectSummary, error) {
	input := &awsconnect.ListQuickConnectsInput{
		InstanceId: aws.String(instanceID),
		MaxResults: aws.Int32(maxQuickConnectsPerListPage),
	}
	var matches []connecttypes.QuickConnectSummary
	seenTokens := make(map[string]struct{})
	for {
		output, err := r.client.ListQuickConnects(ctx, input)
		if err != nil {
			return nil, err
		}
		if output == nil {
			return nil, fmt.Errorf("list response was empty")
		}
		for _, summary := range output.QuickConnectSummaryList {
			if aws.ToString(summary.Name) == "" {
				return nil, fmt.Errorf("list response contains a summary without a name; refusing to treat the lookup as a miss")
			}
			if aws.ToString(summary.Name) == name {
				if aws.ToString(summary.Id) == "" {
					return nil, fmt.Errorf("list response contains a same-name summary without an ID")
				}
				matches = append(matches, summary)
			}
		}
		hasNextPage := aws.ToString(output.NextToken) != ""
		logging.Page(ctx, "ListQuickConnects", len(seenTokens)+1, len(output.QuickConnectSummaryList), hasNextPage)
		if !hasNextPage {
			return matches, nil
		}
		token := aws.ToString(output.NextToken)
		if _, exists := seenTokens[token]; exists {
			return nil, fmt.Errorf("repeated pagination token from ListQuickConnects")
		}
		seenTokens[token] = struct{}{}
		input.NextToken = output.NextToken
	}
}

func (r *quickConnectResource) findQuickConnectAfterDuplicate(ctx context.Context, instanceID, name string) (*connecttypes.QuickConnectSummary, error) {
	for attempt := 0; attempt < quickConnectAdoptionLookupAttempts; attempt++ {
		matches, err := r.findQuickConnectsByName(ctx, instanceID, name)
		if err != nil {
			return nil, err
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf("found %d exact-name quick connects", len(matches))
		}
		if len(matches) == 1 {
			return &matches[0], nil
		}
		if attempt < quickConnectAdoptionLookupAttempts-1 {
			if err := waitForQuickConnectAdoption(ctx); err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

func waitForQuickConnectAdoption(ctx context.Context) error {
	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (r *quickConnectResource) rejectAdoptionTypeMismatch(resp *resource.CreateResponse, configuration quickConnectConfiguration, summary connecttypes.QuickConnectSummary) bool {
	summaryType := string(summary.QuickConnectType)
	if summaryType != "" && summaryType != configuration.target.quickConnectType {
		resp.Diagnostics.AddError("Quick Connect Type Mismatch", fmt.Sprintf("Quick connect %q has type %q, but the configuration requests %q; adoption requires the existing object to have the configured type. Import by instance_id:quick_connect_id to manage a different object explicitly.", configuration.name, summaryType, configuration.target.quickConnectType))
		return true
	}
	return false
}

func (r *quickConnectResource) adoptQuickConnect(ctx context.Context, resp *resource.CreateResponse, planned quickConnectResourceModel, configuration quickConnectConfiguration, tags map[string]string, summary connecttypes.QuickConnectSummary) {
	quickConnectID := aws.ToString(summary.Id)
	if quickConnectID == "" {
		resp.Diagnostics.AddError("Incomplete Quick Connect Summary", fmt.Sprintf("Amazon Connect returned a same-name summary for %q without an ID.", configuration.name))
		return
	}

	remote, err := r.describeQuickConnect(ctx, configuration.instanceID, quickConnectID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Confirm Quick Connect Adoption", fmt.Sprintf("Could not describe same-name quick connect %q with ID %q: %s", configuration.name, quickConnectID, err))
		return
	}
	if aws.ToString(remote.Name) != configuration.name {
		resp.Diagnostics.AddError("Quick Connect Changed During Adoption", fmt.Sprintf("Quick connect %q changed its name during adoption lookup; retry after reviewing the remote object.", quickConnectID))
		return
	}
	if remote.QuickConnectConfig == nil || string(remote.QuickConnectConfig.QuickConnectType) != configuration.target.quickConnectType {
		remoteType := ""
		if remote.QuickConnectConfig != nil {
			remoteType = string(remote.QuickConnectConfig.QuickConnectType)
		}
		resp.Diagnostics.AddError("Quick Connect Type Mismatch", fmt.Sprintf("Quick connect %q has type %q, but the configuration requests %q; adoption requires the existing object to have the configured type.", configuration.name, remoteType, configuration.target.quickConnectType))
		return
	}

	state, diagnostics := quickConnectModelFromRemote(configuration.instanceID, remote, planned.Description)
	resp.Diagnostics.Append(diagnostics...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.AdoptExisting = quickConnectAdoptExistingState(planned.AdoptExisting)
	state.Adopted = types.BoolValue(true)
	state.Tags = dataTableTagsForRead(planned.Tags, mapStringValues(state.TagsAll), r.tagConfig)
	state.TagsAll = dataTableStringMapValue(filterDataTableTags(mapStringValues(state.TagsAll), r.tagConfig))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.reconcileQuickConnect(ctx, configuration.instanceID, quickConnectID, remote, configuration, tags); err != nil {
		resp.Diagnostics.AddError("Unable to Reconcile Adopted Quick Connect", fmt.Sprintf("Quick connect %q was adopted, but reconciliation failed: %s", quickConnectID, err))
		return
	}
	state = quickConnectPlannedState(planned, quickConnectID, true, tags, state.Description)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if !resp.Diagnostics.HasError() {
		tflog.Info(ctx, "Adopted existing quick connect", map[string]any{
			"decision":     "quick_connect_adopted",
			"adopted":      true,
			"result_count": 1,
		})
	}
}

func (r *quickConnectResource) describeQuickConnect(ctx context.Context, instanceID, quickConnectID string) (*connecttypes.QuickConnect, error) {
	output, err := r.client.DescribeQuickConnect(ctx, &awsconnect.DescribeQuickConnectInput{
		InstanceId:     aws.String(instanceID),
		QuickConnectId: aws.String(quickConnectID),
	})
	if err != nil {
		return nil, err
	}
	if output == nil || output.QuickConnect == nil {
		return nil, fmt.Errorf("describe response contains no quick-connect details")
	}
	if aws.ToString(output.QuickConnect.QuickConnectId) != quickConnectID {
		return nil, fmt.Errorf("describe response returned ID %q for requested ID %q", aws.ToString(output.QuickConnect.QuickConnectId), quickConnectID)
	}
	return output.QuickConnect, nil
}

func (r *quickConnectResource) reconcileQuickConnect(ctx context.Context, instanceID, quickConnectID string, remote *connecttypes.QuickConnect, configuration quickConnectConfiguration, tags map[string]string) error {
	remoteTarget, err := quickConnectTargetFromAWS(remote.QuickConnectConfig)
	if err != nil {
		return fmt.Errorf("could not read existing quick-connect target: %w", err)
	}
	if !quickConnectNameAndDescriptionMatch(remote, configuration) {
		tflog.Debug(ctx, "Reconciling quick connect", map[string]any{"operation": "UpdateQuickConnectName"})
		if _, err := r.client.UpdateQuickConnectName(ctx, &awsconnect.UpdateQuickConnectNameInput{
			Description:    configuration.description,
			InstanceId:     aws.String(instanceID),
			Name:           aws.String(configuration.name),
			QuickConnectId: aws.String(quickConnectID),
		}); err != nil {
			return fmt.Errorf("could not update quick-connect name or description: %w", err)
		}
	}

	if remoteTarget != configuration.target {
		tflog.Debug(ctx, "Reconciling quick connect", map[string]any{"operation": "UpdateQuickConnectConfig"})
		if _, err := r.client.UpdateQuickConnectConfig(ctx, &awsconnect.UpdateQuickConnectConfigInput{
			InstanceId:         aws.String(instanceID),
			QuickConnectConfig: quickConnectAWSConfig(configuration.target),
			QuickConnectId:     aws.String(quickConnectID),
		}); err != nil {
			return fmt.Errorf("could not update quick-connect type or target: %w", err)
		}
	}

	if err := reconcileDataTableTags(ctx, r.client, aws.ToString(remote.QuickConnectARN), remote.Tags, tags, r.tagConfig); err != nil {
		return fmt.Errorf("could not reconcile quick-connect tags: %w", err)
	}
	return nil
}

func quickConnectConfigurationFromModel(ctx context.Context, model quickConnectResourceModel) (quickConnectConfiguration, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	instanceID, current := quickConnectRequiredString(model.InstanceID, path.Root("instance_id"))
	diagnostics.Append(current...)
	name, current := quickConnectRequiredString(model.Name, path.Root("name"))
	diagnostics.Append(current...)
	quickConnectType, current := quickConnectRequiredString(model.Type, path.Root("type"))
	diagnostics.Append(current...)
	var description *string
	preserveDescription := model.Description.IsNull() || model.Description.IsUnknown()
	if !preserveDescription {
		description = aws.String(model.Description.ValueString())
	}
	if diagnostics.HasError() {
		return quickConnectConfiguration{}, diagnostics
	}

	target, targetDiagnostics := quickConnectTargetFromModel(ctx, quickConnectType, model.Config)
	diagnostics.Append(targetDiagnostics...)
	if diagnostics.HasError() {
		return quickConnectConfiguration{}, diagnostics
	}
	return quickConnectConfiguration{instanceID: instanceID, name: name, description: description, preserveDescription: preserveDescription, target: target}, diagnostics
}

func quickConnectRequiredString(value types.String, attributePath path.Path) (string, diag.Diagnostics) {
	if value.IsNull() {
		return "", diag.Diagnostics{diag.NewAttributeErrorDiagnostic(attributePath, "Missing Quick Connect Value", fmt.Sprintf("%s must be configured before an Amazon Connect request can be sent", attributePath))}
	}
	if value.IsUnknown() {
		return "", diag.Diagnostics{diag.NewAttributeErrorDiagnostic(attributePath, "Unknown Quick Connect Value", fmt.Sprintf("%s must be known before an Amazon Connect request can be sent", attributePath))}
	}
	if value.ValueString() == "" {
		return "", diag.Diagnostics{diag.NewAttributeErrorDiagnostic(attributePath, "Empty Quick Connect Value", fmt.Sprintf("%s must not be empty", attributePath))}
	}
	return value.ValueString(), nil
}

func quickConnectTargetFromModel(ctx context.Context, quickConnectType string, config types.Object) (quickConnectTarget, diag.Diagnostics) {
	if config.IsNull() || config.IsUnknown() {
		return quickConnectTarget{}, diag.Diagnostics{diag.NewAttributeErrorDiagnostic(path.Root("config"), "Unknown Quick Connect Config", "config must be known before an Amazon Connect request can be sent")}
	}
	var model quickConnectConfigModel
	diagnostics := config.As(ctx, &model, basetypes.ObjectAsOptions{})
	if diagnostics.HasError() {
		return quickConnectTarget{}, diagnostics
	}
	values := map[string]types.String{
		"user_id":         model.UserID,
		"queue_id":        model.QueueID,
		"phone_number":    model.PhoneNumber,
		"contact_flow_id": model.ContactFlowID,
	}
	diagnostics.Append(validateQuickConnectTargetFields(quickConnectType, values, false)...)
	if diagnostics.HasError() {
		return quickConnectTarget{}, diagnostics
	}
	target := quickConnectTarget{
		quickConnectType: quickConnectType,
		userID:           quickConnectString(values["user_id"]),
		queueID:          quickConnectString(values["queue_id"]),
		phoneNumber:      quickConnectString(values["phone_number"]),
		contactFlowID:    quickConnectString(values["contact_flow_id"]),
	}
	return target, diagnostics
}

func quickConnectString(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

func quickConnectAWSConfig(target quickConnectTarget) *connecttypes.QuickConnectConfig {
	config := &connecttypes.QuickConnectConfig{QuickConnectType: connecttypes.QuickConnectType(target.quickConnectType)}
	switch target.quickConnectType {
	case string(connecttypes.QuickConnectTypeUser):
		config.UserConfig = &connecttypes.UserQuickConnectConfig{UserId: aws.String(target.userID), ContactFlowId: aws.String(target.contactFlowID)}
	case string(connecttypes.QuickConnectTypeQueue):
		config.QueueConfig = &connecttypes.QueueQuickConnectConfig{QueueId: aws.String(target.queueID), ContactFlowId: aws.String(target.contactFlowID)}
	case string(connecttypes.QuickConnectTypePhoneNumber):
		config.PhoneConfig = &connecttypes.PhoneNumberQuickConnectConfig{PhoneNumber: aws.String(target.phoneNumber)}
	case string(connecttypes.QuickConnectTypeFlow):
		config.FlowConfig = &connecttypes.FlowQuickConnectConfig{ContactFlowId: aws.String(target.contactFlowID)}
	}
	return config
}

func quickConnectTargetFromAWS(config *connecttypes.QuickConnectConfig) (quickConnectTarget, error) {
	if config == nil {
		return quickConnectTarget{}, fmt.Errorf("describe response contains no quick-connect configuration")
	}
	target := quickConnectTarget{quickConnectType: string(config.QuickConnectType)}
	switch config.QuickConnectType {
	case connecttypes.QuickConnectTypeUser:
		if config.UserConfig == nil || aws.ToString(config.UserConfig.UserId) == "" || aws.ToString(config.UserConfig.ContactFlowId) == "" {
			return quickConnectTarget{}, fmt.Errorf("describe response contains an incomplete USER configuration")
		}
		target.userID = aws.ToString(config.UserConfig.UserId)
		target.contactFlowID = aws.ToString(config.UserConfig.ContactFlowId)
	case connecttypes.QuickConnectTypeQueue:
		if config.QueueConfig == nil || aws.ToString(config.QueueConfig.QueueId) == "" || aws.ToString(config.QueueConfig.ContactFlowId) == "" {
			return quickConnectTarget{}, fmt.Errorf("describe response contains an incomplete QUEUE configuration")
		}
		target.queueID = aws.ToString(config.QueueConfig.QueueId)
		target.contactFlowID = aws.ToString(config.QueueConfig.ContactFlowId)
	case connecttypes.QuickConnectTypePhoneNumber:
		if config.PhoneConfig == nil || aws.ToString(config.PhoneConfig.PhoneNumber) == "" {
			return quickConnectTarget{}, fmt.Errorf("describe response contains an incomplete PHONE_NUMBER configuration")
		}
		target.phoneNumber = aws.ToString(config.PhoneConfig.PhoneNumber)
	case connecttypes.QuickConnectTypeFlow:
		if config.FlowConfig == nil || aws.ToString(config.FlowConfig.ContactFlowId) == "" {
			return quickConnectTarget{}, fmt.Errorf("describe response contains an incomplete FLOW configuration")
		}
		target.contactFlowID = aws.ToString(config.FlowConfig.ContactFlowId)
	default:
		return quickConnectTarget{}, fmt.Errorf("describe response contains unsupported quick-connect type %q", config.QuickConnectType)
	}
	return target, nil
}

func quickConnectModelFromRemote(instanceID string, remote *connecttypes.QuickConnect, priorDescription types.String) (quickConnectResourceModel, diag.Diagnostics) {
	if remote == nil || aws.ToString(remote.QuickConnectId) == "" {
		return quickConnectResourceModel{}, diag.Diagnostics{diag.NewErrorDiagnostic("Incomplete Quick Connect Response", "Amazon Connect returned quick-connect details without an ID.")}
	}
	if aws.ToString(remote.Name) == "" {
		return quickConnectResourceModel{}, diag.Diagnostics{diag.NewErrorDiagnostic("Incomplete Quick Connect Response", fmt.Sprintf("Amazon Connect returned quick connect %q without a name.", aws.ToString(remote.QuickConnectId)))}
	}
	target, err := quickConnectTargetFromAWS(remote.QuickConnectConfig)
	if err != nil {
		return quickConnectResourceModel{}, diag.Diagnostics{diag.NewErrorDiagnostic("Incomplete Quick Connect Response", err.Error())}
	}

	config := types.ObjectValueMust(quickConnectConfigAttributeTypes, map[string]attr.Value{
		"user_id":         quickConnectOptionalString(target.userID),
		"queue_id":        quickConnectOptionalString(target.queueID),
		"phone_number":    quickConnectOptionalString(target.phoneNumber),
		"contact_flow_id": quickConnectOptionalString(target.contactFlowID),
	})
	description := quickConnectDescriptionFromRemote(remote.Description, priorDescription)
	return quickConnectResourceModel{
		InstanceID:     types.StringValue(instanceID),
		QuickConnectID: types.StringValue(aws.ToString(remote.QuickConnectId)),
		Name:           types.StringValue(aws.ToString(remote.Name)),
		Description:    description,
		Type:           types.StringValue(target.quickConnectType),
		Config:         config,
		Tags:           types.MapNull(types.StringType),
		TagsAll:        dataTableStringMapValue(filterDataTableTags(remote.Tags, conns.TagConfig{})),
	}, nil
}

func quickConnectDescriptionFromRemote(remoteDescription *string, priorDescription types.String) types.String {
	if remoteDescription != nil && aws.ToString(remoteDescription) != "" {
		return types.StringValue(aws.ToString(remoteDescription))
	}
	if !priorDescription.IsNull() && !priorDescription.IsUnknown() && priorDescription.ValueString() == "" {
		return types.StringValue("")
	}
	return types.StringNull()
}

func quickConnectOptionalString(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

func quickConnectNameAndDescriptionMatch(remote *connecttypes.QuickConnect, configuration quickConnectConfiguration) bool {
	if aws.ToString(remote.Name) != configuration.name {
		return false
	}
	if configuration.preserveDescription {
		return true
	}
	description := aws.ToString(configuration.description)
	return aws.ToString(remote.Description) == description
}

func quickConnectPlannedState(planned quickConnectResourceModel, quickConnectID string, adopted bool, tags map[string]string, existingDescription types.String) quickConnectResourceModel {
	state := planned
	state.QuickConnectID = types.StringValue(quickConnectID)
	state.AdoptExisting = quickConnectAdoptExistingState(planned.AdoptExisting)
	state.Adopted = types.BoolValue(adopted)
	state.TagsAll = dataTableStringMapValue(tags)
	if planned.Description.IsUnknown() {
		state.Description = existingDescription
	}
	return state
}

func quickConnectIdentity(model quickConnectResourceModel) (string, string, diag.Diagnostics) {
	instanceID, diagnostics := quickConnectRequiredString(model.InstanceID, path.Root("instance_id"))
	quickConnectID, current := quickConnectRequiredString(model.QuickConnectID, path.Root("quick_connect_id"))
	diagnostics.Append(current...)
	return instanceID, quickConnectID, diagnostics
}

func quickConnectAdoptExistingState(value types.Bool) types.Bool {
	if value.IsNull() || value.IsUnknown() {
		return types.BoolValue(false)
	}
	return value
}

func isQuickConnectNotFound(err error) bool {
	var notFound *connecttypes.ResourceNotFoundException
	return errors.As(err, &notFound)
}

func isQuickConnectDuplicate(err error) bool {
	var duplicate *connecttypes.DuplicateResourceException
	return errors.As(err, &duplicate)
}

type quickConnectConfigValidator struct{}

func (quickConnectConfigValidator) Description(context.Context) string {
	return "config must contain only the target fields required for the selected quick-connect type"
}

func (v quickConnectConfigValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (quickConnectConfigValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	ctx, finish := logging.Start(ctx, "quickConnectConfigValidator.ValidateResource", &resp.Diagnostics)
	defer finish()

	var model quickConnectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() || model.Type.IsNull() || model.Type.IsUnknown() || model.Config.IsNull() || model.Config.IsUnknown() {
		return
	}
	if !validQuickConnectType(model.Type.ValueString()) {
		return
	}
	resp.Diagnostics.Append(validateQuickConnectConfigFields(ctx, model.Type.ValueString(), model.Config, true)...)
}

func validateQuickConnectConfigFields(ctx context.Context, quickConnectType string, config types.Object, allowUnknown bool) diag.Diagnostics {
	if config.IsNull() || config.IsUnknown() {
		return nil
	}
	var model quickConnectConfigModel
	diagnostics := config.As(ctx, &model, basetypes.ObjectAsOptions{})
	if diagnostics.HasError() {
		return diagnostics
	}
	values := map[string]types.String{
		"user_id":         model.UserID,
		"queue_id":        model.QueueID,
		"phone_number":    model.PhoneNumber,
		"contact_flow_id": model.ContactFlowID,
	}
	return validateQuickConnectTargetFields(quickConnectType, values, allowUnknown)
}

func validateQuickConnectTargetFields(quickConnectType string, values map[string]types.String, allowUnknown bool) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	required := map[string]bool{}
	switch quickConnectType {
	case string(connecttypes.QuickConnectTypeUser):
		required["user_id"], required["contact_flow_id"] = true, true
	case string(connecttypes.QuickConnectTypeQueue):
		required["queue_id"], required["contact_flow_id"] = true, true
	case string(connecttypes.QuickConnectTypePhoneNumber):
		required["phone_number"] = true
	case string(connecttypes.QuickConnectTypeFlow):
		required["contact_flow_id"] = true
	default:
		return diag.Diagnostics{diag.NewAttributeErrorDiagnostic(path.Root("type"), "Invalid Quick Connect Type", fmt.Sprintf("type must be USER, QUEUE, PHONE_NUMBER, or FLOW; got %q", quickConnectType))}
	}
	for name, value := range values {
		if value.IsUnknown() {
			if !allowUnknown {
				diagnostics.AddAttributeError(path.Root("config").AtName(name), "Unknown Quick Connect Target", fmt.Sprintf("config.%s must be known before an Amazon Connect request can be sent", name))
			}
			continue
		}
		if required[name] {
			if value.IsNull() || value.ValueString() == "" {
				diagnostics.AddAttributeError(path.Root("config").AtName(name), "Missing Quick Connect Target", fmt.Sprintf("config.%s is required when type is %s", name, quickConnectType))
			}
			continue
		}
		if !value.IsNull() {
			diagnostics.AddAttributeError(path.Root("config").AtName(name), "Unexpected Quick Connect Target", fmt.Sprintf("config.%s must be omitted when type is %s", name, quickConnectType))
		}
	}
	return diagnostics
}

type quickConnectPhoneNumberValidator struct{}

func (quickConnectPhoneNumberValidator) Description(context.Context) string {
	return "must be in E.164 format, such as +14155550123"
}

func (v quickConnectPhoneNumberValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (quickConnectPhoneNumberValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if !validE164PhoneNumber(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Quick Connect Phone Number", fmt.Sprintf("phone_number must use E.164 format, such as +14155550123; got %q", value))
	}
}

func validE164PhoneNumber(value string) bool {
	if len(value) < 3 || len(value) > 16 || value[0] != '+' || value[1] < '1' || value[1] > '9' {
		return false
	}
	for _, digit := range value[2:] {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}
