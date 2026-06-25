package rundeck

import (
	"context"
	"testing"
)

// schemaDefaults lists every Computed attribute that carries a schema default.
// After Read, a freshly imported job whose API response omits these fields
// (Rundeck omits false/empty/default-valued fields) must still surface the
// schema default so the first plan after import is empty (gap #4).
//
// minimalJob mimics the API response for such a job: only the always-present
// fields are set, everything optional/default is absent.
func minimalJob() *JobJSON {
	return &JobJSON{
		ID:   "11111111-2222-3333-4444-555555555555",
		Name: "minimal",
	}
}

func TestJobJSONAPIToState_importHydratesComputedDefaults(t *testing.T) {
	r := &jobResource{}
	state := &jobResourceModel{}

	if err := r.jobJSONAPIToState(context.Background(), minimalJob(), state); err != nil {
		t.Fatalf("jobJSONAPIToState: %v", err)
	}

	if got := state.DefaultTab.ValueString(); got != "nodes" {
		t.Errorf("default_tab = %q, want %q", got, "nodes")
	}
	if got := state.LogLevel.ValueString(); got != "INFO" {
		t.Errorf("log_level = %q, want %q", got, "INFO")
	}
	if got := state.MaxThreadCount.ValueInt64(); got != 1 {
		t.Errorf("max_thread_count = %d, want 1", got)
	}
	if got := state.RankOrder.ValueString(); got != "ascending" {
		t.Errorf("rank_order = %q, want %q", got, "ascending")
	}
	if got := state.CommandOrderingStrategy.ValueString(); got != "node-first" {
		t.Errorf("command_ordering_strategy = %q, want %q", got, "node-first")
	}
	if !state.NodeFilterExcludePrecedence.ValueBool() {
		t.Error("node_filter_exclude_precedence should default to true")
	}
	if state.ContinueOnError.ValueBool() {
		t.Error("continue_on_error should default to false")
	}
	if state.ContinueNextNodeOnError.ValueBool() {
		t.Error("continue_next_node_on_error should default to false")
	}
	if state.SuccessOnEmptyNodeFilter.ValueBool() {
		t.Error("success_on_empty_node_filter should default to false")
	}
	if state.PreserveOptionsOrder.ValueBool() {
		t.Error("preserve_options_order should default to false")
	}
	if got := state.RunnerSelectorFilterMode.ValueString(); got != "" {
		t.Errorf("runner_selector_filter_mode = %q, want empty", got)
	}
	if got := state.RunnerSelectorFilterType.ValueString(); got != "" {
		t.Errorf("runner_selector_filter_type = %q, want empty", got)
	}

	// None of the defaulted attributes may be left null, or the first plan
	// after import would show them as additions.
	switch {
	case state.DefaultTab.IsNull(),
		state.LogLevel.IsNull(),
		state.MaxThreadCount.IsNull(),
		state.RankOrder.IsNull(),
		state.CommandOrderingStrategy.IsNull(),
		state.NodeFilterExcludePrecedence.IsNull(),
		state.ContinueOnError.IsNull(),
		state.ContinueNextNodeOnError.IsNull(),
		state.SuccessOnEmptyNodeFilter.IsNull(),
		state.PreserveOptionsOrder.IsNull(),
		state.NodesSelectedByDefault.IsNull(),
		state.RunnerSelectorFilterMode.IsNull(),
		state.RunnerSelectorFilterType.IsNull():
		t.Error("a Computed-default attribute was left null after import")
	}
}

func TestJobJSONAPIToState_explicitValuesOverrideDefaults(t *testing.T) {
	r := &jobResource{}
	job := &JobJSON{
		ID:                   "11111111-2222-3333-4444-555555555555",
		Name:                 "explicit",
		DefaultTab:           "summary",
		LogLevel:             "DEBUG",
		PreserveOptionsOrder: true,
		NodeFilters: map[string]interface{}{
			"dispatch": map[string]interface{}{
				"threadcount":              "5",
				"keepgoing":                true,
				"rankOrder":                "descending",
				"excludePrecedence":        false,
				"successOnEmptyNodeFilter": true,
			},
		},
		Sequence: map[string]interface{}{
			"keepgoing": true,
			"strategy":  "step-first",
		},
		RunnerSelector: map[string]interface{}{
			"filter":           "tags: runner",
			"runnerFilterMode": "TAGS",
			"runnerFilterType": "local",
		},
	}

	state := &jobResourceModel{}
	if err := r.jobJSONAPIToState(context.Background(), job, state); err != nil {
		t.Fatalf("jobJSONAPIToState: %v", err)
	}

	if got := state.DefaultTab.ValueString(); got != "summary" {
		t.Errorf("default_tab = %q, want %q", got, "summary")
	}
	if got := state.LogLevel.ValueString(); got != "DEBUG" {
		t.Errorf("log_level = %q, want %q", got, "DEBUG")
	}
	if !state.PreserveOptionsOrder.ValueBool() {
		t.Error("preserve_options_order should be true")
	}
	if got := state.MaxThreadCount.ValueInt64(); got != 5 {
		t.Errorf("max_thread_count = %d, want 5", got)
	}
	if got := state.RankOrder.ValueString(); got != "descending" {
		t.Errorf("rank_order = %q, want %q", got, "descending")
	}
	if state.NodeFilterExcludePrecedence.ValueBool() {
		t.Error("node_filter_exclude_precedence should be false")
	}
	if !state.SuccessOnEmptyNodeFilter.ValueBool() {
		t.Error("success_on_empty_node_filter should be true")
	}
	if !state.ContinueNextNodeOnError.ValueBool() {
		t.Error("continue_next_node_on_error should be true (dispatch keepgoing)")
	}
	if !state.ContinueOnError.ValueBool() {
		t.Error("continue_on_error should be true (sequence keepgoing)")
	}
	if got := state.CommandOrderingStrategy.ValueString(); got != "step-first" {
		t.Errorf("command_ordering_strategy = %q, want %q", got, "step-first")
	}
	if got := state.RunnerSelectorFilter.ValueString(); got != "tags: runner" {
		t.Errorf("runner_selector_filter = %q, want %q", got, "tags: runner")
	}
	if got := state.RunnerSelectorFilterMode.ValueString(); got != "TAGS" {
		t.Errorf("runner_selector_filter_mode = %q, want %q", got, "TAGS")
	}
	if got := state.RunnerSelectorFilterType.ValueString(); got != "local" {
		t.Errorf("runner_selector_filter_type = %q, want %q", got, "local")
	}
}
