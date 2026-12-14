package connect

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconnect "github.com/aws/aws-sdk-go-v2/service/connect"
	connecttypes "github.com/aws/aws-sdk-go-v2/service/connect/types"
	"github.com/hans-m-song/terraform-provider-awscontrib/internal/logging"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	maxQueuesPerListPage   = 1000
	maxQueuesPerSearchPage = 500
)

var _ datasource.DataSource = &queuesDataSource{}
var _ datasource.DataSourceWithConfigure = &queuesDataSource{}

type queuesClient interface {
	ListQueues(context.Context, *awsconnect.ListQueuesInput, ...func(*awsconnect.Options)) (*awsconnect.ListQueuesOutput, error)
	SearchQueues(context.Context, *awsconnect.SearchQueuesInput, ...func(*awsconnect.Options)) (*awsconnect.SearchQueuesOutput, error)
}

type queuesDataSource struct {
	client queuesClient
}

type queuesDataSourceModel struct {
	InstanceID   types.String                  `tfsdk:"instance_id"`
	NameContains types.String                  `tfsdk:"name_contains"`
	Tags         types.Map                     `tfsdk:"tags"`
	Queues       []queueSummaryDataSourceModel `tfsdk:"queues"`
}

type queueSummaryDataSourceModel struct {
	ID                 types.String `tfsdk:"id"`
	ARN                types.String `tfsdk:"arn"`
	Name               types.String `tfsdk:"name"`
	QueueType          types.String `tfsdk:"queue_type"`
	LastModifiedRegion types.String `tfsdk:"last_modified_region"`
	LastModifiedTime   types.String `tfsdk:"last_modified_time"`
}

func QueuesDataSourceFactory() func() datasource.DataSource {
	return func() datasource.DataSource {
		return &queuesDataSource{}
	}
}

func (d *queuesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_connect_queues"
}

func (d *queuesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = datasourceschema.Schema{
		MarkdownDescription: "Lists standard Amazon Connect queues in an instance. Agent queues are excluded. Requires `connect:ListQueues` for untagged queries or `connect:SearchQueues` when filtering by tags.",
		Attributes: map[string]datasourceschema.Attribute{
			"instance_id": datasourceschema.StringAttribute{
				MarkdownDescription: "Amazon Connect instance identifier.",
				Required:            true,
			},
			"name_contains": datasourceschema.StringAttribute{
				MarkdownDescription: "Optional case-sensitive literal substring that queue names must contain.",
				Optional:            true,
			},
			"tags": datasourceschema.MapAttribute{
				MarkdownDescription: "Optional exact tag key-value pairs. Results must match every pair.",
				ElementType:         types.StringType,
				Optional:            true,
			},
			"queues": datasourceschema.ListNestedAttribute{
				MarkdownDescription: "Queue summaries sorted by ID. Returns an empty list when no queues match.",
				Computed:            true,
				NestedObject: datasourceschema.NestedAttributeObject{
					Attributes: map[string]datasourceschema.Attribute{
						"id": datasourceschema.StringAttribute{
							MarkdownDescription: "Queue identifier.",
							Computed:            true,
						},
						"arn": datasourceschema.StringAttribute{
							MarkdownDescription: "Queue Amazon Resource Name, when returned.",
							Computed:            true,
						},
						"name": datasourceschema.StringAttribute{
							MarkdownDescription: "Queue name, when returned.",
							Computed:            true,
						},
						"queue_type": datasourceschema.StringAttribute{
							MarkdownDescription: "Queue type. Always `STANDARD`.",
							Computed:            true,
						},
						"last_modified_region": datasourceschema.StringAttribute{
							MarkdownDescription: "AWS Region where the queue was last modified, when returned.",
							Computed:            true,
						},
						"last_modified_time": datasourceschema.StringAttribute{
							MarkdownDescription: "Time the queue was last modified, formatted as RFC 3339, when returned.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *queuesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	_, finish := logging.Start(ctx, "queuesDataSource.Configure", &resp.Diagnostics)
	defer finish()

	if req.ProviderData == nil {
		return
	}

	factory, ok := req.ProviderData.(clientFactory)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected an Amazon Connect client factory, got %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	d.client = factory.Connect()
}

func (d *queuesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	ctx, finish := logging.Start(ctx, "queuesDataSource.Read", &resp.Diagnostics)
	defer finish()

	var data queuesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if d.client == nil {
		resp.Diagnostics.AddError("Amazon Connect Client Not Configured", "The provider did not configure an Amazon Connect client.")
		return
	}
	if data.InstanceID.IsNull() || data.InstanceID.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("instance_id"), "Queue Instance Not Known", "instance_id must be known before queues can be listed.")
		return
	}
	if data.NameContains.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("name_contains"), "Queue Name Filter Not Known", "name_contains must be known before queues can be listed.")
		return
	}
	tagFilter, tagDiags := discoveryTagFilter(ctx, data.Tags)
	resp.Diagnostics.Append(tagDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	operation := "ListQueues"
	if tagFilter != nil {
		operation = "SearchQueues"
	}

	data.Queues = make([]queueSummaryDataSourceModel, 0)
	var token *string
	seen := make(map[string]struct{})
	for {
		page, next, err := d.queuePage(ctx, data.InstanceID.ValueStringPointer(), tagFilter, token)
		if err != nil {
			resp.Diagnostics.AddError("Unable to List Queues", fmt.Sprintf("Could not list queues in instance %q: %s", data.InstanceID.ValueString(), err))
			return
		}
		hasNextPage := aws.ToString(next) != ""
		logging.Page(ctx, operation, len(seen)+1, len(page), hasNextPage)
		for _, summary := range page {
			// Both requests select STANDARD, but SearchQueues omits the type.
			if summary.QueueType != "" && summary.QueueType != connecttypes.QueueTypeStandard {
				continue
			}
			if !strings.Contains(aws.ToString(summary.Name), data.NameContains.ValueString()) {
				continue
			}
			if aws.ToString(summary.Id) == "" {
				resp.Diagnostics.AddError("Incomplete Queue Summary", "Amazon Connect returned a queue summary without an ID.")
				return
			}
			data.Queues = append(data.Queues, queueSummaryModel(summary))
		}
		if !hasNextPage {
			break
		}
		if _, repeated := seen[*next]; repeated {
			resp.Diagnostics.AddError("Unable to List Queues", "Amazon Connect returned a repeated pagination token.")
			return
		}
		seen[*next] = struct{}{}
		token = next
	}
	slices.SortFunc(data.Queues, func(a, b queueSummaryDataSourceModel) int {
		return strings.Compare(a.ID.ValueString(), b.ID.ValueString())
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if !resp.Diagnostics.HasError() {
		tflog.Debug(ctx, "Computed queue discovery results", map[string]any{
			"operation":           operation,
			"result_count":        len(data.Queues),
			"tag_filter_enabled":  tagFilter != nil,
			"name_filter_enabled": !data.NameContains.IsNull() && data.NameContains.ValueString() != "",
		})
	}
}

func (d *queuesDataSource) queuePage(ctx context.Context, instanceID *string, tags *connecttypes.ControlPlaneTagFilter, token *string) ([]connecttypes.QueueSummary, *string, error) {
	if tags == nil {
		output, err := d.client.ListQueues(ctx, &awsconnect.ListQueuesInput{
			InstanceId: instanceID,
			QueueTypes: []connecttypes.QueueType{connecttypes.QueueTypeStandard},
			MaxResults: aws.Int32(maxQueuesPerListPage),
			NextToken:  token,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("ListQueues failed: %w", err)
		}
		if output == nil {
			return nil, nil, fmt.Errorf("ListQueues returned a nil response")
		}
		return output.QueueSummaryList, output.NextToken, nil
	}
	output, err := d.client.SearchQueues(ctx, &awsconnect.SearchQueuesInput{
		InstanceId:     instanceID,
		MaxResults:     aws.Int32(maxQueuesPerSearchPage),
		NextToken:      token,
		SearchCriteria: &connecttypes.QueueSearchCriteria{QueueTypeCondition: connecttypes.SearchableQueueTypeStandard},
		SearchFilter:   &connecttypes.QueueSearchFilter{TagFilter: tags},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("SearchQueues failed: %w", err)
	}
	if output == nil {
		return nil, nil, fmt.Errorf("SearchQueues returned a nil response")
	}
	summaries := make([]connecttypes.QueueSummary, 0, len(output.Queues))
	for _, queue := range output.Queues {
		summaries = append(summaries, connecttypes.QueueSummary{
			Id:                 queue.QueueId,
			Arn:                queue.QueueArn,
			Name:               queue.Name,
			LastModifiedRegion: queue.LastModifiedRegion,
			LastModifiedTime:   queue.LastModifiedTime,
		})
	}
	return summaries, output.NextToken, nil
}

func queueSummaryModel(summary connecttypes.QueueSummary) queueSummaryDataSourceModel {
	return queueSummaryDataSourceModel{
		ID:                 types.StringPointerValue(summary.Id),
		ARN:                types.StringPointerValue(summary.Arn),
		Name:               types.StringPointerValue(summary.Name),
		QueueType:          types.StringValue(string(connecttypes.QueueTypeStandard)),
		LastModifiedRegion: types.StringPointerValue(summary.LastModifiedRegion),
		LastModifiedTime:   queueTimeValue(summary.LastModifiedTime),
	}
}

func queueTimeValue(value *time.Time) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(value.UTC().Format(time.RFC3339Nano))
}
