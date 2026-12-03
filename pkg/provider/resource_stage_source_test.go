package provider

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResourceStageSourceSchemaToProvider(t *testing.T) {
	for _, tc := range []struct {
		name     string
		raw      map[string]any
		expected string
	}{
		// An empty list must still be sent, so that removing the attribute clears it in authentik
		{"not set", map[string]any{"name": "test"}, `"resume_on_match_failures":[]`},
		{"set", map[string]any{"name": "test", "resume_on_match_failures": []any{"missing_property"}}, `"resume_on_match_failures":["missing_property"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, resourceStageSource().Schema, tc.raw)
			b, err := json.Marshal(resourceStageSourceSchemaToProvider(d))
			require.NoError(t, err)
			assert.Contains(t, string(b), tc.expected)
		})
	}
}

func TestAccResourceStageSource(t *testing.T) {
	rName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckEnterprise(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceStageSource(rName, `resume_on_match_failures = ["missing_property"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_stage_source.name", "name", rName),
					resource.TestCheckResourceAttrPair("authentik_stage_source.name", "source", "authentik_source_oauth.name", "uuid"),
					resource.TestCheckResourceAttr("authentik_stage_source.name", "resume_timeout", "minutes=5"),
					resource.TestCheckResourceAttr("authentik_stage_source.name", "resume_on_match_failures.#", "1"),
					resource.TestCheckResourceAttr("authentik_stage_source.name", "resume_on_match_failures.0", "missing_property"),
				),
			},
			{
				Config: testAccResourceStageSource(rName+"test", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_stage_source.name", "name", rName+"test"),
					resource.TestCheckResourceAttr("authentik_stage_source.name", "resume_timeout", "minutes=5"),
					resource.TestCheckResourceAttr("authentik_stage_source.name", "resume_on_match_failures.#", "0"),
				),
			},
			{
				Config: testAccResourceStageSource(rName, `resume_on_match_failures = ["missing_property"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_stage_source.name", "name", rName),
					resource.TestCheckResourceAttr("authentik_stage_source.name", "resume_on_match_failures.#", "1"),
					resource.TestCheckResourceAttr("authentik_stage_source.name", "resume_on_match_failures.0", "missing_property"),
				),
			},
		},
	})
}

func testAccResourceStageSource(name string, extra string) string {
	return fmt.Sprintf(`
data "authentik_flow" "default-authorization-flow" {
  slug = "default-provider-authorization-implicit-consent"
}

resource "authentik_source_oauth" "name" {
  name                = "%[1]s"
  slug                = "%[1]s"
  authentication_flow = data.authentik_flow.default-authorization-flow.id
  enrollment_flow     = data.authentik_flow.default-authorization-flow.id

  provider_type   = "discord"
  consumer_key    = "foo"
  consumer_secret = "bar"
}

resource "authentik_stage_source" "name" {
  name           = "%[1]s"
  source         = authentik_source_oauth.name.uuid
  resume_timeout = "minutes=5"
  %[2]s
}
`, name, extra)
}
