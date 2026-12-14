package connect

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconnect "github.com/aws/aws-sdk-go-v2/service/connect"
	connecttypes "github.com/aws/aws-sdk-go-v2/service/connect/types"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const queuesDataSourceTestInstanceID = "00000000-0000-0000-0000-000000000040"

type queuesTestClient struct {
	list   func(context.Context, *awsconnect.ListQueuesInput) (*awsconnect.ListQueuesOutput, error)
	search func(context.Context, *awsconnect.SearchQueuesInput) (*awsconnect.SearchQueuesOutput, error)
}

func (f *queuesTestClient) ListQueues(ctx context.Context, input *awsconnect.ListQueuesInput, _ ...func(*awsconnect.Options)) (*awsconnect.ListQueuesOutput, error) {
	if f.list == nil {
		return nil, errors.New("unexpected ListQueues call")
	}
	return f.list(ctx, input)
}

func (f *queuesTestClient) SearchQueues(ctx context.Context, input *awsconnect.SearchQueuesInput, _ ...func(*awsconnect.Options)) (*awsconnect.SearchQueuesOutput, error) {
	if f.search == nil {
		return nil, errors.New("unexpected SearchQueues call")
	}
	return f.search(ctx, input)
}

func TestQueuesDataSourceReadListsStandardQueuesPaginatesFiltersAndMapsResults(t *testing.T) {
	modified := time.Date(2026, time.December, 1, 9, 0, 0, 123_000_000, time.FixedZone("plus-ten", 10*60*60))
	var tokens []string
	client := &queuesTestClient{list: func(_ context.Context, input *awsconnect.ListQueuesInput) (*awsconnect.ListQueuesOutput, error) {
		if aws.ToString(input.InstanceId) != queuesDataSourceTestInstanceID {
			t.Fatalf("unexpected ListQueues instance ID %q", aws.ToString(input.InstanceId))
		}
		if !reflect.DeepEqual(input.QueueTypes, []connecttypes.QueueType{connecttypes.QueueTypeStandard}) {
			t.Fatalf("expected only standard queues, got %v", input.QueueTypes)
		}
		if aws.ToInt32(input.MaxResults) != maxQueuesPerListPage {
			t.Fatalf("expected ListQueues page size %d, got %d", maxQueuesPerListPage, aws.ToInt32(input.MaxResults))
		}
		tokens = append(tokens, aws.ToString(input.NextToken))
		if input.NextToken == nil {
			return &awsconnect.ListQueuesOutput{
				QueueSummaryList: []connecttypes.QueueSummary{
					{Id: aws.String("queue-z"), Arn: aws.String("arn:queue-z"), Name: aws.String("Tier A.B West"), QueueType: connecttypes.QueueTypeStandard, LastModifiedRegion: aws.String("ap-southeast-2"), LastModifiedTime: &modified},
					{Id: aws.String("queue-agent"), Name: aws.String("Tier A.B Agent"), QueueType: connecttypes.QueueTypeAgent},
					{Id: aws.String("queue-literal"), Name: aws.String("Tier AxxB"), QueueType: connecttypes.QueueTypeStandard},
					{Id: aws.String("queue-case"), Name: aws.String("tier A.B"), QueueType: connecttypes.QueueTypeStandard},
				},
				NextToken: aws.String("list-page-2"),
			}, nil
		}
		if aws.ToString(input.NextToken) != "list-page-2" {
			t.Fatalf("unexpected ListQueues continuation token %q", aws.ToString(input.NextToken))
		}
		return &awsconnect.ListQueuesOutput{QueueSummaryList: []connecttypes.QueueSummary{
			{Id: aws.String("queue-a"), Arn: aws.String("arn:queue-a"), Name: aws.String("Tier A.B East"), QueueType: connecttypes.QueueTypeStandard},
		}}, nil
	}}

	nameContains := "Tier A.B"
	request, response := queuesReadRequest(t, &nameContains, nil)
	(&queuesDataSource{client: client}).Read(context.Background(), request, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected queue read diagnostics: %v", response.Diagnostics)
	}
	if !reflect.DeepEqual(tokens, []string{"", "list-page-2"}) {
		t.Fatalf("expected all ListQueues pages, got tokens %v", tokens)
	}

	state := queuesReadState(t, response)
	if got, want := queueIDs(state.Queues), []string{"queue-a", "queue-z"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("expected literal, case-sensitive matches sorted by ID %v, got %v", want, got)
	}
	if queue := state.Queues[1]; queue.ARN.ValueString() != "arn:queue-z" || queue.Name.ValueString() != "Tier A.B West" || queue.QueueType.ValueString() != string(connecttypes.QueueTypeStandard) || queue.LastModifiedRegion.ValueString() != "ap-southeast-2" || queue.LastModifiedTime.ValueString() != "2026-11-30T23:00:00.123Z" {
		t.Fatalf("unexpected mapped queue summary: %#v", queue)
	}
	if queue := state.Queues[0]; !queue.LastModifiedRegion.IsNull() || !queue.LastModifiedTime.IsNull() {
		t.Fatalf("expected omitted last-modified values to remain null, got region=%#v time=%#v", queue.LastModifiedRegion, queue.LastModifiedTime)
	}
}

func TestQueuesDataSourceReadSearchesTaggedStandardQueuesAndPaginates(t *testing.T) {
	modified := time.Date(2026, time.December, 2, 10, 15, 0, 0, time.UTC)
	tags := map[string]string{"team": "support", "env": "prod"}
	var tokens []string
	client := &queuesTestClient{search: func(_ context.Context, input *awsconnect.SearchQueuesInput) (*awsconnect.SearchQueuesOutput, error) {
		if aws.ToString(input.InstanceId) != queuesDataSourceTestInstanceID {
			t.Fatalf("unexpected SearchQueues instance ID %q", aws.ToString(input.InstanceId))
		}
		if aws.ToInt32(input.MaxResults) != maxQueuesPerSearchPage {
			t.Fatalf("expected SearchQueues page size %d, got %d", maxQueuesPerSearchPage, aws.ToInt32(input.MaxResults))
		}
		if input.SearchCriteria == nil || input.SearchCriteria.QueueTypeCondition != connecttypes.SearchableQueueTypeStandard {
			t.Fatalf("expected SearchQueues to select standard queues, got %#v", input.SearchCriteria)
		}
		if input.SearchFilter == nil || input.SearchFilter.TagFilter == nil {
			t.Fatalf("expected tag filters, got %#v", input.SearchFilter)
		}
		conditions := input.SearchFilter.TagFilter.AndConditions
		if len(conditions) != 2 || aws.ToString(conditions[0].TagKey) != "env" || aws.ToString(conditions[0].TagValue) != "prod" || aws.ToString(conditions[1].TagKey) != "team" || aws.ToString(conditions[1].TagValue) != "support" {
			t.Fatalf("expected both sorted exact tag conditions, got %#v", conditions)
		}
		tokens = append(tokens, aws.ToString(input.NextToken))
		if input.NextToken == nil {
			return &awsconnect.SearchQueuesOutput{
				Queues: []connecttypes.Queue{
					{QueueId: aws.String("queue-z"), QueueArn: aws.String("arn:queue-z"), Name: aws.String("Sales A.B West"), LastModifiedRegion: aws.String("us-west-2"), LastModifiedTime: &modified},
					{QueueId: aws.String("queue-literal"), Name: aws.String("Sales AxxB")},
					{QueueId: aws.String("queue-case"), Name: aws.String("sales A.B")},
				},
				NextToken: aws.String("search-page-2"),
			}, nil
		}
		if aws.ToString(input.NextToken) != "search-page-2" {
			t.Fatalf("unexpected SearchQueues continuation token %q", aws.ToString(input.NextToken))
		}
		return &awsconnect.SearchQueuesOutput{Queues: []connecttypes.Queue{
			{QueueId: aws.String("queue-a"), QueueArn: aws.String("arn:queue-a"), Name: aws.String("Priority Sales A.B East")},
		}}, nil
	}}

	nameContains := "Sales A.B"
	request, response := queuesReadRequest(t, &nameContains, tags)
	(&queuesDataSource{client: client}).Read(context.Background(), request, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected tagged queue search diagnostics: %v", response.Diagnostics)
	}
	if !reflect.DeepEqual(tokens, []string{"", "search-page-2"}) {
		t.Fatalf("expected all SearchQueues pages, got tokens %v", tokens)
	}

	state := queuesReadState(t, response)
	if got, want := queueIDs(state.Queues), []string{"queue-a", "queue-z"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("expected literal, case-sensitive search matches sorted by ID %v, got %v", want, got)
	}
	if queue := state.Queues[1]; queue.ARN.ValueString() != "arn:queue-z" || queue.Name.ValueString() != "Sales A.B West" || queue.QueueType.ValueString() != string(connecttypes.QueueTypeStandard) || queue.LastModifiedRegion.ValueString() != "us-west-2" || queue.LastModifiedTime.ValueString() != "2026-12-02T10:15:00Z" {
		t.Fatalf("unexpected mapped SearchQueues summary: %#v", queue)
	}
}

func TestQueuesDataSourceReadReturnsKnownEmptyResultsForBothAPIs(t *testing.T) {
	for _, test := range []struct {
		name string
		tags map[string]string
	}{
		{name: "list"},
		{name: "search", tags: map[string]string{"team": "support"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &queuesTestClient{}
			if test.tags == nil {
				client.list = func(context.Context, *awsconnect.ListQueuesInput) (*awsconnect.ListQueuesOutput, error) {
					return &awsconnect.ListQueuesOutput{}, nil
				}
			} else {
				client.search = func(context.Context, *awsconnect.SearchQueuesInput) (*awsconnect.SearchQueuesOutput, error) {
					return &awsconnect.SearchQueuesOutput{}, nil
				}
			}

			request, response := queuesReadRequest(t, nil, test.tags)
			(&queuesDataSource{client: client}).Read(context.Background(), request, response)
			state := queuesReadState(t, response)
			if state.Queues == nil || len(state.Queues) != 0 {
				t.Fatalf("expected a known empty queue list, got %#v", state.Queues)
			}
		})
	}
}

func TestQueuesDataSourceReadReportsListAndSearchFailures(t *testing.T) {
	tests := []struct {
		name       string
		tags       map[string]string
		configure  func(*queuesTestClient, *int)
		wantCalls  int
		wantDetail string
	}{
		{
			name: "ListQueues API error",
			configure: func(client *queuesTestClient, calls *int) {
				client.list = func(context.Context, *awsconnect.ListQueuesInput) (*awsconnect.ListQueuesOutput, error) {
					*calls++
					return nil, errors.New("ListQueues unavailable")
				}
			},
			wantCalls:  1,
			wantDetail: "ListQueues failed: ListQueues unavailable",
		},
		{
			name: "ListQueues repeated token",
			configure: func(client *queuesTestClient, calls *int) {
				client.list = func(context.Context, *awsconnect.ListQueuesInput) (*awsconnect.ListQueuesOutput, error) {
					*calls++
					return &awsconnect.ListQueuesOutput{NextToken: aws.String("repeated")}, nil
				}
			},
			wantCalls:  2,
			wantDetail: "repeated pagination token",
		},
		{
			name: "SearchQueues API error",
			tags: map[string]string{"team": "support"},
			configure: func(client *queuesTestClient, calls *int) {
				client.search = func(context.Context, *awsconnect.SearchQueuesInput) (*awsconnect.SearchQueuesOutput, error) {
					*calls++
					return nil, errors.New("SearchQueues unavailable")
				}
			},
			wantCalls:  1,
			wantDetail: "SearchQueues failed: SearchQueues unavailable",
		},
		{
			name: "SearchQueues repeated token",
			tags: map[string]string{"team": "support"},
			configure: func(client *queuesTestClient, calls *int) {
				client.search = func(context.Context, *awsconnect.SearchQueuesInput) (*awsconnect.SearchQueuesOutput, error) {
					*calls++
					return &awsconnect.SearchQueuesOutput{NextToken: aws.String("repeated")}, nil
				}
			},
			wantCalls:  2,
			wantDetail: "repeated pagination token",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			client := &queuesTestClient{}
			test.configure(client, &calls)
			request, response := queuesReadRequest(t, nil, test.tags)
			(&queuesDataSource{client: client}).Read(context.Background(), request, response)
			if !response.Diagnostics.HasError() {
				t.Fatal("expected a queue read error diagnostic")
			}
			if !strings.Contains(response.Diagnostics[0].Detail(), test.wantDetail) {
				t.Fatalf("expected diagnostic detail to contain %q, got %q", test.wantDetail, response.Diagnostics[0].Detail())
			}
			if calls != test.wantCalls {
				t.Fatalf("expected %d API calls, got %d", test.wantCalls, calls)
			}
		})
	}
}

func queuesDataSourceSchema(t *testing.T) datasourceschema.Schema {
	t.Helper()
	response := &datasource.SchemaResponse{}
	(&queuesDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected queue schema diagnostics: %v", response.Diagnostics)
	}
	return response.Schema
}

func queuesReadRequest(t *testing.T, nameContains *string, tags map[string]string) (datasource.ReadRequest, *datasource.ReadResponse) {
	t.Helper()
	ctx := context.Background()
	schema := queuesDataSourceSchema(t)
	nameValue := types.StringNull()
	if nameContains != nil {
		nameValue = types.StringValue(*nameContains)
	}
	tagValue := types.MapNull(types.StringType)
	if tags != nil {
		values := make(map[string]attr.Value, len(tags))
		for key, value := range tags {
			values[key] = types.StringValue(value)
		}
		var diagnostics diag.Diagnostics
		tagValue, diagnostics = types.MapValue(types.StringType, values)
		if diagnostics.HasError() {
			t.Fatalf("unexpected tag value diagnostics: %v", diagnostics)
		}
	}
	model := queuesDataSourceModel{
		InstanceID:   types.StringValue(queuesDataSourceTestInstanceID),
		NameContains: nameValue,
		Tags:         tagValue,
		Queues:       []queueSummaryDataSourceModel{},
	}
	attributeTypes := make(map[string]attr.Type, len(schema.Attributes))
	for name, attribute := range schema.Attributes {
		attributeTypes[name] = attribute.GetType()
	}
	var value attr.Value
	diagnostics := tfsdk.ValueFrom(ctx, model, types.ObjectType{AttrTypes: attributeTypes}, &value)
	if diagnostics.HasError() {
		t.Fatalf("unexpected queue config conversion diagnostics: %v", diagnostics)
	}
	raw, err := value.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("unexpected Terraform value conversion error: %v", err)
	}
	return datasource.ReadRequest{Config: tfsdk.Config{Raw: raw, Schema: schema}}, &datasource.ReadResponse{
		State: tfsdk.State{Raw: raw, Schema: schema},
	}
}

func queuesReadState(t *testing.T, response *datasource.ReadResponse) queuesDataSourceModel {
	t.Helper()
	var state queuesDataSourceModel
	response.Diagnostics.Append(response.State.Get(context.Background(), &state)...)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected queue state diagnostics: %v", response.Diagnostics)
	}
	return state
}

func queueIDs(queues []queueSummaryDataSourceModel) []string {
	ids := make([]string, 0, len(queues))
	for _, queue := range queues {
		ids = append(ids, queue.ID.ValueString())
	}
	return ids
}
