package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccResourceSourceKerberos(t *testing.T) {
	rName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceSourceKerberos(rName, "username_link", "name_link"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_source_kerberos.name", "name", rName),
					resource.TestCheckResourceAttr("authentik_source_kerberos.name", "user_matching_mode", "username_link"),
					resource.TestCheckResourceAttr("authentik_source_kerberos.name", "group_matching_mode", "name_link"),
				),
			},
			{
				Config: testAccResourceSourceKerberos(rName+"test", "email_link", "name_deny"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_source_kerberos.name", "name", rName+"test"),
					resource.TestCheckResourceAttr("authentik_source_kerberos.name", "user_matching_mode", "email_link"),
					resource.TestCheckResourceAttr("authentik_source_kerberos.name", "group_matching_mode", "name_deny"),
				),
			},
		},
	})
}

func testAccResourceSourceKerberos(name, userMatchingMode, groupMatchingMode string) string {
	return fmt.Sprintf(`
resource "authentik_source_kerberos" "name" {
  name                = "%[1]s"
  slug                = "%[1]s"
  realm               = "EXAMPLE.COM"
  sync_users          = false
  user_matching_mode  = "%[2]s"
  group_matching_mode = "%[3]s"
}
`, name, userMatchingMode, groupMatchingMode)
}
