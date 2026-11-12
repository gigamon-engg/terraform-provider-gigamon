package testacc

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccInlineVSeriesDeployment_RequiredFields(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccInlineVSeriesDeploymentMissingRequired(),
				ExpectError: regexp.MustCompile("Missing required attribute"),
			},
		},
	})
}

func testAccInlineVSeriesDeploymentMissingRequired() string {
	return fmt.Sprintf(`
%s

resource "gigamon_inline_vseries_deployment" "test" {
}
`, testAccProviderConfig())
}
