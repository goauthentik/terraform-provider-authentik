package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccResourceRBACCustomPermission(t *testing.T) {
	rName := strings.ToLower(acctest.RandStringFromCharSet(10, acctest.CharSetAlpha))
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceRBACCustomPermission(rName, rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_rbac_custom_permission.name", "name", rName),
					resource.TestCheckResourceAttr("authentik_rbac_custom_permission.name", "permission", "authentik_core.custom_"+rName),
				),
			},
			{
				Config: testAccResourceRBACCustomPermission(rName, rName+"test"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_rbac_custom_permission.name", "name", rName+"test"),
				),
			},
		},
	})
}

func testAccResourceRBACCustomPermission(codename, name string) string {
	return fmt.Sprintf(`
resource "authentik_rbac_custom_permission" "name" {
  codename = "custom_%[1]s"
  name     = "%[2]s"
  model    = "authentik_core.user"
}
`, codename, name)
}
