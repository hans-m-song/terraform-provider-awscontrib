package directoryservicedata

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	ds "github.com/aws/aws-sdk-go-v2/service/directoryservicedata"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type membershipClient interface {
	groupMemberAPI
	principalAPI
}

type groupMemberResource struct{ client membershipClient }

var (
	_ resource.ResourceWithConfigure   = (*groupMemberResource)(nil)
	_ resource.ResourceWithImportState = (*groupMemberResource)(nil)
)

type membership struct {
	DirectoryID types.String `tfsdk:"directory_id"`
	GroupName   types.String `tfsdk:"group_name"`
	MemberName  types.String `tfsdk:"member_name"`
	MemberRealm types.String `tfsdk:"member_realm"`
	GroupSID    types.String `tfsdk:"group_sid"`
	MemberSID   types.String `tfsdk:"member_sid"`
}

func NewGroupMemberResource() resource.Resource { return &groupMemberResource{} }

func (*groupMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_directoryservicedata_group_member"
}

func (*groupMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages one direct membership in an AWS Managed Microsoft AD group in its primary AWS Region. Import existing grants to adopt them. Each grant should have one Terraform owner.\n\n" +
			"Before adding a grant, the provider looks up the intended user or group. Once AWS acknowledges the grant, the provider records the known security identifiers (SIDs), then checks the direct membership against them. For a principal that cannot be described independently, such as a computer, the provider obtains the member SID from the membership list. If that confirmation fails, verify the direct grant in AD before removing its incomplete state entry and importing the grant.\n\n" +
			"Refresh checks the stored group and member security identifiers (SIDs). When a grant disappears, refresh verifies the principal before planning to restore access. If verification fails, inspect the principal before reconciling state. After refresh confirms removal and drops the grant from state, a later apply resolves the configured names again. A saved creation plan therefore grants the principals that own those names at apply time. AWS also addresses removal by name, so a replacement between the final SID check and the removal can affect the new object.\n\n" +
			"The resource uses `ds-data:DescribeGroup`, `ds-data:ListGroupMembers`, `ds-data:AddGroupMember`, and `ds-data:RemoveGroupMember`. Principal lookup during creation and after membership drift also uses `ds-data:DescribeUser`.",
		Attributes: map[string]schema.Attribute{
			"directory_id": schema.StringAttribute{Required: true, MarkdownDescription: "AWS Managed Microsoft AD directory ID.", PlanModifiers: replace},
			"group_name":   schema.StringAttribute{Required: true, MarkdownDescription: "SAM account name of the group in the managed directory.", PlanModifiers: replace},
			"member_name":  schema.StringAttribute{Required: true, MarkdownDescription: "SAM account name of the user, group, or computer.", PlanModifiers: replace},
			"member_realm": schema.StringAttribute{Optional: true, MarkdownDescription: "DNS domain of a trusted-domain member. Omit for a member in the managed directory.", PlanModifiers: replace},
			"group_sid":    schema.StringAttribute{Computed: true, MarkdownDescription: "Security identifier of the group at creation or import."},
			"member_sid":   schema.StringAttribute{Computed: true, MarkdownDescription: "Security identifier of the member at creation or import."},
		},
	}
}

func (r *groupMemberResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	_, finish := logging.Start(ctx, "groupMemberResource.Configure", &resp.Diagnostics)
	defer finish()

	if req.ProviderData == nil {
		return
	}
	factory, ok := req.ProviderData.(interface{ DirectoryServiceData() *ds.Client })
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider configuration", fmt.Sprintf("Cannot obtain Directory Service Data client from %T.", req.ProviderData))
		return
	}
	r.client = factory.DirectoryServiceData()
}

func (m membership) lookup(ctx context.Context, client groupMemberAPI) (string, string, error) {
	return lookupMembership(ctx, client, m.DirectoryID.ValueString(), m.GroupName.ValueString(), m.MemberName.ValueString(), m.MemberRealm.ValueStringPointer())
}

func (r *groupMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	ctx, finish := logging.Start(ctx, "groupMemberResource.Create", &resp.Diagnostics)
	defer finish()

	var m membership
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	group, member, err := m.lookup(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot inspect group membership", err.Error())
		return
	}
	if member != "" {
		resp.Diagnostics.AddError("Group membership already exists", "Import this direct membership to adopt it.")
		return
	}
	tflog.Debug(ctx, "Resolving principal before granting membership")
	memberSID, err := resolveMemberSID(ctx, r.client, m.DirectoryID.ValueString(), m.MemberName.ValueString(), m.MemberRealm.ValueStringPointer())
	if err != nil {
		resp.Diagnostics.AddError("Cannot resolve group member", fmt.Sprintf("Cannot resolve member %q: %s", m.MemberName.ValueString(), err))
		return
	}
	_, err = r.client.AddGroupMember(ctx, &ds.AddGroupMemberInput{
		DirectoryId: m.DirectoryID.ValueStringPointer(),
		GroupName:   m.GroupName.ValueStringPointer(),
		MemberName:  m.MemberName.ValueStringPointer(),
		MemberRealm: m.MemberRealm.ValueStringPointer(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Cannot add group member", err.Error())
		return
	}
	// Preserve the known identity if AWS accepted the write but confirmation fails.
	m.GroupSID = types.StringValue(group)
	if memberSID == "" {
		m.MemberSID = types.StringNull()
	} else {
		m.MemberSID = types.StringValue(memberSID)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	member, err = r.confirm(ctx, m, true)
	if err != nil {
		tflog.Debug(ctx, "Membership grant accepted but confirmation failed")
		resp.Diagnostics.AddError("Cannot confirm added group member", err.Error())
		return
	}
	m.MemberSID = types.StringValue(member)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (m membership) checkSIDs(group, member string) error {
	if m.GroupSID.ValueString() == "" || m.MemberSID.ValueString() == "" {
		return errors.New("stored identifiers are incomplete; verify the intended grant in AD before removing its Terraform state entry and importing the verified grant")
	}
	if group != m.GroupSID.ValueString() || (member != "" && member != m.MemberSID.ValueString()) {
		return errors.New("a stored security identifier no longer matches; verify the group and principal in AD before removing the old state entry or importing the replacement grant")
	}
	return nil
}

func (r *groupMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	ctx, finish := logging.Start(ctx, "groupMemberResource.Read", &resp.Diagnostics)
	defer finish()

	var m membership
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	group, member, err := m.lookup(ctx, r.client)
	if err == nil {
		err = m.checkSIDs(group, member)
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot verify group membership", err.Error())
		return
	}
	if member == "" {
		err = verifyAbsentMember(ctx, r.client, m.DirectoryID.ValueString(), m.MemberName.ValueString(), m.MemberRealm.ValueStringPointer(), m.MemberSID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Cannot verify identity of absent member", err.Error())
			return
		}
		tflog.Debug(ctx, "Removing absent membership from state")
		resp.State.RemoveResource(ctx)
	}
}

func (*groupMemberResource) Update(ctx context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	_, finish := logging.Start(ctx, "groupMemberResource.Update", &resp.Diagnostics)
	defer finish()

	resp.Diagnostics.AddError("Unexpected membership update", "Changing any membership argument requires replacement.")
}

func (r *groupMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	ctx, finish := logging.Start(ctx, "groupMemberResource.Delete", &resp.Diagnostics)
	defer finish()

	var m membership
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	group, member, err := m.lookup(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot inspect group membership", err.Error())
		return
	}
	if member == "" {
		return
	}
	if err := m.checkSIDs(group, member); err != nil {
		resp.Diagnostics.AddError("Cannot safely remove group member", err.Error())
		return
	}
	tflog.Debug(ctx, "Removing verified group membership")
	_, err = r.client.RemoveGroupMember(ctx, &ds.RemoveGroupMemberInput{
		DirectoryId: m.DirectoryID.ValueStringPointer(),
		GroupName:   m.GroupName.ValueStringPointer(),
		MemberName:  m.MemberName.ValueStringPointer(),
		MemberRealm: m.MemberRealm.ValueStringPointer(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Cannot remove group member", err.Error())
		return
	}
	if _, err := r.confirm(ctx, m, false); err != nil {
		tflog.Debug(ctx, "Membership removal accepted but confirmation failed")
		resp.Diagnostics.AddError("Cannot confirm removed group member", err.Error())
	}
}

// AD replication may lag behind a successful write. Poll reads only.
func (r *groupMemberResource) confirm(ctx context.Context, m membership, added bool) (string, error) {
	tflog.Debug(ctx, "Confirming membership change", map[string]any{"expected_present": added})
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		group, member, err := m.lookup(ctx, r.client)
		if err != nil {
			return "", err
		}
		if group != m.GroupSID.ValueString() {
			return "", errors.New("group identity changed during write confirmation")
		}
		if added && member != "" {
			if expectedSID := m.MemberSID.ValueString(); expectedSID != "" && member != expectedSID {
				return "", errors.New("member identity changed during write confirmation")
			}
			return member, nil
		}
		if !added && member != m.MemberSID.ValueString() {
			return "", nil
		}
		tflog.Trace(ctx, "Waiting for membership change to become visible")
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("waiting for the membership change to become visible: %w", ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}

func (r *groupMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ctx, finish := logging.Start(ctx, "groupMemberResource.ImportState", &resp.Diagnostics)
	defer finish()

	parts := strings.Split(req.ID, ",")
	if (len(parts) != 3 && len(parts) != 4) || slices.Contains(parts, "") {
		resp.Diagnostics.AddError("Invalid membership import ID", "Use directory_id,group_name,member_name[,member_realm] with a non-empty value for each supplied field.")
		return
	}
	m := membership{DirectoryID: types.StringValue(parts[0]), GroupName: types.StringValue(parts[1]), MemberName: types.StringValue(parts[2])}
	if len(parts) == 4 {
		m.MemberRealm = types.StringValue(parts[3])
	}
	group, member, err := m.lookup(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot import group membership", err.Error())
		return
	}
	if member == "" {
		resp.Diagnostics.AddError("Direct membership does not exist", "Verify the group name, member name and member realm before importing.")
		return
	}
	m.GroupSID, m.MemberSID = types.StringValue(group), types.StringValue(member)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
