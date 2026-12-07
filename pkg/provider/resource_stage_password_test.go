package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccResourceStagePassword(t *testing.T) {
	rName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceStagePassword(rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_stage_password.name", "name", rName),
				),
			},
			{
				Config: testAccResourceStagePassword(rName + "test"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_stage_password.name", "name", rName+"test"),
				),
			},
		},
	})
}

func testAccResourceStagePassword(name string) string {
	return fmt.Sprintf(`
resource "authentik_stage_password" "name" {
  name              = "%[1]s"
  backends = ["authentik.core.auth.InbuiltBackend"]
  failed_attempts_before_lockout = 3
  lockout_message = "locked"
}
`, name)
}
