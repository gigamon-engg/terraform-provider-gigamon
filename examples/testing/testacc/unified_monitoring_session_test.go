package testacc

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccUnifiedMonitoringSession_RequiredFields(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccUnifiedMonitoringSessionMissingRequired(),
				ExpectError: regexp.MustCompile("Missing required attribute"),
			},
		},
	})
}

func testAccUnifiedMonitoringSessionMissingRequired() string {
	return fmt.Sprintf(`
%s

resource "gigamon_unified_monitoring_session" "test" {
  alias = "ums-missing-refs"
}
`, testAccProviderConfig())
}
