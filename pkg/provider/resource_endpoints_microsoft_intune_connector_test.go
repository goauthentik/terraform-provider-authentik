package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

func TestAccResourceEndpointsMicrosoftIntuneConnector(t *testing.T) {
	rName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckEnterprise(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceEndpointsMicrosoftIntuneConnector(rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_endpoints_microsoft_intune_connector.name", "name", rName),
					resource.TestCheckResourceAttr("authentik_endpoints_microsoft_intune_connector.name", "enabled", "true"),
					resource.TestCheckResourceAttr("authentik_endpoints_microsoft_intune_connector.name", "tenant_id", "tenant"),
				),
			},
			{
				Config: testAccResourceEndpointsMicrosoftIntuneConnector(rName + "test"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_endpoints_microsoft_intune_connector.name", "name", rName+"test"),
				),
			},
		},
	})
}

func testAccResourceEndpointsMicrosoftIntuneConnector(name string) string {
	return fmt.Sprintf(`
resource "authentik_endpoints_microsoft_intune_connector" "name" {
  name          = "%[1]s"
  client_id     = "client"
  client_secret = "secret"
  tenant_id     = "tenant"
}
`, name)
}
