package logging

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflogtest"
)

func TestActionOutcome(t *testing.T) {
	for _, tc := range []struct{ caller, outcome, level string }{
		{"queuesDataSource.Read", "success", "debug"},
		{"groupMemberResource.ImportState", "success", "info"},
		{"userResource.Update", "warning", "warn"},
		{"groupMemberResource.Create", "failure", "error"},
	} {
		t.Run(tc.caller, func(t *testing.T) {
			var output bytes.Buffer
			var diagnostics diag.Diagnostics
			ctx, finish := Start(tflogtest.RootLogger(t.Context(), &output), tc.caller, &diagnostics)
			switch tc.outcome {
			case "failure":
				RecordAttempt(ctx, "AddGroupMember", "AccessDeniedException")
				diagnostics.AddError("private-summary", "private-detail")
			case "warning":
				diagnostics.AddWarning("private-summary", "private-detail")
			}
			finish()
			if strings.Contains(output.String(), "private-") {
				t.Fatal("diagnostic text leaked into logs")
			}
			entries, err := tflogtest.MultilineJSONDecode(&output)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) < 2 || entries[0]["@message"] != "Starting provider action" {
				t.Fatalf("missing start event: %v", entries)
			}
			found := false
			for _, entry := range entries {
				if entry["caller"] != tc.caller {
					t.Fatalf("wrong caller: %v", entry)
				}
				if entry["@level"] == tc.level {
					found = true
				}
			}
			last := entries[len(entries)-1]
			if !found || last["@level"] != "debug" || last["outcome"] != tc.outcome || last["duration_ms"] == nil || last["error_count"] != float64(diagnostics.ErrorsCount()) || last["warning_count"] != float64(diagnostics.WarningsCount()) {
				t.Fatalf("unexpected events: %v", entries)
			}
			if tc.outcome == "failure" && (last["last_aws_error_code"] != "AccessDeniedException" || last["last_aws_operation"] != "AddGroupMember") {
				t.Fatalf("missing failed attempt context: %v", last)
			}
		})
	}
}

func TestDiscoveryLogContext(t *testing.T) {
	var output bytes.Buffer
	var diagnostics diag.Diagnostics
	ctx, finish := Start(tflogtest.RootLogger(t.Context(), &output), "phoneNumberDataSource.Read", &diagnostics)
	RecordAttempt(ctx, "ListPhoneNumbersV2", "ThrottlingException")
	RecordAttempt(ctx, "ListPhoneNumbersV2", "")
	Page(ctx, "ListPhoneNumbersV2", 2, 3, false)
	ExactLookup(ctx, "ListPhoneNumbersV2", 2)
	diagnostics.AddError("ambiguous", "multiple results")
	finish()
	entries, err := tflogtest.MultilineJSONDecode(&output)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 {
		t.Fatalf("unexpected events: %v", entries)
	}
	page, lookup := entries[1], entries[2]
	if page["@level"] != "trace" || page["page"] != float64(2) || page["result_count"] != float64(3) || page["has_next_page"] != false || page["caller"] != "phoneNumberDataSource.Read" {
		t.Fatalf("wrong pagination context: %v", page)
	}
	if lookup["lookup_decision"] != "ambiguous" || lookup["result_count"] != float64(2) {
		t.Fatalf("wrong lookup summary: %v", lookup)
	}
	if entries[3]["last_aws_error_code"] != nil {
		t.Fatal("recovered retry attributed to unrelated action failure")
	}
}
