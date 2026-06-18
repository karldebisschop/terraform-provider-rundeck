package rundeck

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// These are plain unit tests (no TF_ACC / live Rundeck required). They guard
// faithful round-trip of the non-LogFilter portion of sequence.pluginConfig
// (e.g. WorkflowStrategy) through the new workflow_strategy_plugin_config
// attribute, and ensure global_log_filter no longer clobbers it.

// testWorkflowStrategyCommandList builds a minimal one-command list so that
// planToJobJSON produces a non-nil Sequence.
func testWorkflowStrategyCommandList(t *testing.T) types.List {
	t.Helper()

	emptyObjList := types.ListNull(types.ObjectType{})
	cmd, diags := types.ObjectValue(commandObjectType.AttrTypes, map[string]attr.Value{
		"description":                 types.StringValue("echo"),
		"shell_command":               types.StringValue("echo hi"),
		"inline_script":               types.StringNull(),
		"script_url":                  types.StringNull(),
		"script_file":                 types.StringNull(),
		"script_file_args":            types.StringNull(),
		"expand_token_in_script_file": types.BoolNull(),
		"file_extension":              types.StringNull(),
		"keep_going_on_success":       types.BoolNull(),
		"plugins":                     emptyObjList,
		"script_interpreter":          emptyObjList,
		"job":                         emptyObjList,
		"step_plugin":                 emptyObjList,
		"node_step_plugin":            emptyObjList,
		"error_handler":               emptyObjList,
	})
	if diags.HasError() {
		t.Fatalf("building command object: %v", diags)
	}

	list, diags := types.ListValue(commandObjectType, []attr.Value{cmd})
	if diags.HasError() {
		t.Fatalf("building command list: %v", diags)
	}
	return list
}

// testGlobalLogFilterList builds a one-element global_log_filter list.
func testGlobalLogFilterList(t *testing.T) types.List {
	t.Helper()

	objType := types.ObjectType{AttrTypes: map[string]attr.Type{
		"type":   types.StringType,
		"config": types.MapType{ElemType: types.StringType},
	}}
	cfg, diags := types.MapValue(types.StringType, map[string]attr.Value{
		"key": types.StringValue("val"),
	})
	if diags.HasError() {
		t.Fatalf("building log filter config: %v", diags)
	}
	obj, diags := types.ObjectValue(objType.AttrTypes, map[string]attr.Value{
		"type":   types.StringValue("my-log-filter"),
		"config": cfg,
	})
	if diags.HasError() {
		t.Fatalf("building log filter object: %v", diags)
	}
	list, diags := types.ListValue(objType, []attr.Value{obj})
	if diags.HasError() {
		t.Fatalf("building log filter list: %v", diags)
	}
	return list
}

func TestPlanToJobJSON_PreservesWorkflowStrategy(t *testing.T) {
	r := &jobResource{}
	plan := &jobResourceModel{
		Name:                         types.StringValue("test-job"),
		ProjectName:                  types.StringValue("test-project"),
		Description:                  types.StringValue("desc"),
		Command:                      testWorkflowStrategyCommandList(t),
		WorkflowStrategyPluginConfig: types.StringValue(`{"WorkflowStrategy":{"node-first":{"key":"val"}}}`),
	}

	job, err := r.planToJobJSON(context.Background(), plan)
	if err != nil {
		t.Fatalf("planToJobJSON: %v", err)
	}
	if job.Sequence == nil || job.Sequence.PluginConfig == nil {
		t.Fatal("expected sequence pluginConfig to be set")
	}
	if _, ok := job.Sequence.PluginConfig["WorkflowStrategy"]; !ok {
		t.Errorf("expected WorkflowStrategy key in pluginConfig, got %v", job.Sequence.PluginConfig)
	}
	if _, ok := job.Sequence.PluginConfig["LogFilter"]; ok {
		t.Error("did not expect LogFilter key when no global_log_filter set")
	}
}

func TestPlanToJobJSON_LogFilterAndWorkflowStrategyCoexist(t *testing.T) {
	r := &jobResource{}
	plan := &jobResourceModel{
		Name:                         types.StringValue("test-job"),
		ProjectName:                  types.StringValue("test-project"),
		Description:                  types.StringValue("desc"),
		Command:                      testWorkflowStrategyCommandList(t),
		WorkflowStrategyPluginConfig: types.StringValue(`{"WorkflowStrategy":{"node-first":{"key":"val"}}}`),
		GlobalLogFilter:              testGlobalLogFilterList(t),
	}

	job, err := r.planToJobJSON(context.Background(), plan)
	if err != nil {
		t.Fatalf("planToJobJSON: %v", err)
	}
	if job.Sequence == nil || job.Sequence.PluginConfig == nil {
		t.Fatal("expected sequence pluginConfig to be set")
	}
	if _, ok := job.Sequence.PluginConfig["WorkflowStrategy"]; !ok {
		t.Error("expected WorkflowStrategy key to survive alongside LogFilter (clobber regression)")
	}
	if _, ok := job.Sequence.PluginConfig["LogFilter"]; !ok {
		t.Error("expected LogFilter key alongside WorkflowStrategy")
	}
}

func TestPlanToJobJSON_NoPluginConfigStaysNil(t *testing.T) {
	r := &jobResource{}
	plan := &jobResourceModel{
		Name:        types.StringValue("test-job"),
		ProjectName: types.StringValue("test-project"),
		Description: types.StringValue("desc"),
		Command:     testWorkflowStrategyCommandList(t),
	}

	job, err := r.planToJobJSON(context.Background(), plan)
	if err != nil {
		t.Fatalf("planToJobJSON: %v", err)
	}
	if job.Sequence == nil {
		t.Fatal("expected sequence to be set")
	}
	if job.Sequence.PluginConfig != nil {
		t.Errorf("expected nil pluginConfig when nothing set, got %v", job.Sequence.PluginConfig)
	}
}

func TestJobJSONToState_CapturesPluginConfigExcludingLogFilter(t *testing.T) {
	r := &jobResource{}
	job := &jobJSON{
		Sequence: &jobSequence{
			Commands: []interface{}{},
			PluginConfig: map[string]interface{}{
				"WorkflowStrategy": map[string]interface{}{"node-first": map[string]interface{}{"key": "val"}},
				"LogFilter":        []interface{}{map[string]interface{}{"type": "x"}},
			},
		},
	}

	state := &jobResourceModel{}
	if err := r.jobJSONToState(context.Background(), job, state); err != nil {
		t.Fatalf("jobJSONToState: %v", err)
	}

	want := `{"WorkflowStrategy":{"node-first":{"key":"val"}}}`
	if state.WorkflowStrategyPluginConfig.ValueString() != want {
		t.Errorf("workflow_strategy_plugin_config = %q, want %q",
			state.WorkflowStrategyPluginConfig.ValueString(), want)
	}
}

func TestJobJSONAPIToState_CapturesPluginConfig(t *testing.T) {
	r := &jobResource{}

	t.Run("captures non-LogFilter subset", func(t *testing.T) {
		job := &JobJSON{
			Sequence: map[string]interface{}{
				"pluginConfig": map[string]interface{}{
					"WorkflowStrategy": map[string]interface{}{"node-first": map[string]interface{}{"key": "val"}},
					"LogFilter":        []interface{}{map[string]interface{}{"type": "x"}},
				},
			},
		}
		state := &jobResourceModel{}
		if err := r.jobJSONAPIToState(context.Background(), job, state); err != nil {
			t.Fatalf("jobJSONAPIToState: %v", err)
		}
		want := `{"WorkflowStrategy":{"node-first":{"key":"val"}}}`
		if state.WorkflowStrategyPluginConfig.ValueString() != want {
			t.Errorf("workflow_strategy_plugin_config = %q, want %q",
				state.WorkflowStrategyPluginConfig.ValueString(), want)
		}
	})

	t.Run("null when no pluginConfig", func(t *testing.T) {
		job := &JobJSON{Sequence: map[string]interface{}{"strategy": "node-first"}}
		state := &jobResourceModel{}
		if err := r.jobJSONAPIToState(context.Background(), job, state); err != nil {
			t.Fatalf("jobJSONAPIToState: %v", err)
		}
		if !state.WorkflowStrategyPluginConfig.IsNull() {
			t.Errorf("expected null, got %q", state.WorkflowStrategyPluginConfig.ValueString())
		}
	})
}

func TestWorkflowStrategy_RoundTripByteStable(t *testing.T) {
	r := &jobResource{}
	canonical := `{"WorkflowStrategy":{"node-first":{"a":"1","b":"2"}}}`

	plan := &jobResourceModel{
		Name:                         types.StringValue("test-job"),
		ProjectName:                  types.StringValue("test-project"),
		Description:                  types.StringValue("desc"),
		Command:                      testWorkflowStrategyCommandList(t),
		WorkflowStrategyPluginConfig: types.StringValue(canonical),
	}

	job, err := r.planToJobJSON(context.Background(), plan)
	if err != nil {
		t.Fatalf("planToJobJSON: %v", err)
	}

	// Re-serialize the written pluginConfig (minus LogFilter) the same way the
	// read path does, and confirm it is byte-equal to the canonical input.
	got := serializePreservedPluginConfig(job.Sequence.PluginConfig)
	if got.ValueString() != canonical {
		t.Errorf("round-trip = %q, want %q", got.ValueString(), canonical)
	}

	// Sanity check the structure actually parses back to the same map.
	var in, out map[string]interface{}
	_ = json.Unmarshal([]byte(canonical), &in)
	_ = json.Unmarshal([]byte(got.ValueString()), &out)
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round-trip map mismatch: got %v, want %v", out, in)
	}
}
