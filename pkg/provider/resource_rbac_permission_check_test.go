package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

// An endpoint can only belong to one check, so no other test may bind events/notifications:list.
// The test token is a superuser, which skips permission checks, so this doesn't affect other tests.
func TestAccResourceRBACPermissionCheck(t *testing.T) {
	rName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceRBACPermissionCheck(rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_rbac_permission_check.name", "name", rName),
				),
			},
			{
				Config: testAccResourceRBACPermissionCheck(rName + "test"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_rbac_permission_check.name", "name", rName+"test"),
				),
			},
		},
	})
}

func testAccResourceRBACPermissionCheck(name string) string {
	return fmt.Sprintf(`
resource "authentik_rbac_permission_check" "name" {
  name       = "%[1]s"
  expression = <<-EOT
    def has_permission(request):
        return True
  EOT
  endpoints = ["events/notifications:list"]
}
`, name)
}
