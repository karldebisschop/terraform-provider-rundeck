package rundeck

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccRundeckJob_Import(t *testing.T) {
	name := "rundeck_job.test"
	project_name := "terraform-acc-test-job"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: testAccProtoV5ProviderFactories(),
		CheckDestroy:             testAccJobCheckDestroy(),
		Steps: []resource.TestStep{
			{
				Config: testAccJobConfig_basic,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "name", "basic-job"),
					resource.TestCheckResourceAttrSet(name, "id"),
				),
			},
			{
				ResourceName:        name,
				ImportStateIdPrefix: fmt.Sprintf("%s/", project_name),
				ImportState:         true,
				ImportStateVerify:   true,
				// Read now hydrates every Computed scalar with a schema default
				// (gap #4), so the previously-ignored scalar attributes
				// (continue_on_error, max_thread_count, rank_order,
				// node_filter_exclude_precedence, success_on_empty_node_filter,
				// nodes_selected_by_default, preserve_options_order, and the
				// runner_selector_filter_mode/type) now verify cleanly on import.
				//
				// What remains ignored are complex nested blocks that need full
				// JSON-to-state converters (gap #6) and fields with minor
				// formatting differences.
				ImportStateVerifyIgnore: []string{
					"command",
					"option",
					"notification",
					"schedule",
					"node_filter_query",
				},
			},
		},
	})
}
