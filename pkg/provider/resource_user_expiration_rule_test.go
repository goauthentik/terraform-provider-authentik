package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

// Step 1 has no group, which the 2026.11 client can't decode on its own (group_obj is null).
func TestAccResourceUserExpirationRule(t *testing.T) {
	rName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckEnterprise(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceUserExpirationRule(rName, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_user_expiration_rule.name", "name", rName),
					resource.TestCheckResourceAttr("authentik_user_expiration_rule.name", "enabled", "false"),
					resource.TestCheckResourceAttr("authentik_user_expiration_rule.name", "inactivity_duration", "days=90"),
					resource.TestCheckResourceAttr("authentik_user_expiration_rule.name", "group", ""),
				),
			},
			{
				Config: testAccResourceUserExpirationRule(rName+"test", true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_user_expiration_rule.name", "name", rName+"test"),
					resource.TestCheckResourceAttr("authentik_user_expiration_rule.name", "warn_before", "days=7"),
					resource.TestCheckResourceAttrPair("authentik_user_expiration_rule.name", "group", "authentik_group.group", "id"),
				),
			},
		},
	})
}

func testAccResourceUserExpirationRule(name string, group bool) string {
	extra := ""
	if group {
		extra = `
  group       = authentik_group.group.id
  warn_before = "days=7"
  user_types  = ["internal"]`
	}
	return fmt.Sprintf(`
resource "authentik_group" "group" {
  name = "%[1]s"
}

resource "authentik_user_expiration_rule" "name" {
  name = "%[1]s"%[2]s
}
`, name, extra)
}
