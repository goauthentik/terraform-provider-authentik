package provider

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResourceSystemSettingsSchemaToProvider(t *testing.T) {
	for _, tc := range []struct {
		name     string
		raw      map[string]any
		expected string
	}{
		// An unset base_url keeps the value configured in authentik, so it must not be sent.
		// authentik 2026.11 and later also reject an empty base_url.
		{"base_url not set", map[string]any{}, ""},
		{"base_url set", map[string]any{"base_url": "https://authentik.company"}, `"base_url":"https://authentik.company"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, resourceSystemSettings().Schema, tc.raw)
			r, diags := resourceSystemSettingsSchemaToProvider(d)
			require.False(t, diags.HasError())

			b, err := json.Marshal(r)
			require.NoError(t, err)
			if tc.expected == "" {
				assert.NotContains(t, string(b), `"base_url"`)
			} else {
				assert.Contains(t, string(b), tc.expected)
			}
		})
	}
}

func TestAccResourceSystemSettings(t *testing.T) {
	// System settings can't be deleted, so the last step sets the base URL to the instance under test.
	instanceURL := ""
	if u, err := url.Parse(os.Getenv("AUTHENTIK_URL")); err == nil {
		instanceURL = fmt.Sprintf("%s://%s", u.Scheme, u.Host)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccResourceSystemSettings("true", "https://authentik.example.com"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_system_settings.name", "default_user_change_username", "true"),
					resource.TestCheckResourceAttr("authentik_system_settings.name", "base_url", "https://authentik.example.com"),
				),
			},
			{
				// Without base_url, the update keeps the value configured in authentik
				Config: testAccResourceSystemSettings("false", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_system_settings.name", "default_user_change_username", "false"),
					resource.TestCheckResourceAttr("authentik_system_settings.name", "base_url", "https://authentik.example.com"),
				),
			},
			{
				// authentik removes the trailing slash, which must not cause a diff
				Config: testAccResourceSystemSettings("false", instanceURL+"/"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_system_settings.name", "base_url", instanceURL),
				),
			},
		},
	})
}

func testAccResourceSystemSettings(value string, baseURL string) string {
	baseURLAttr := ""
	if baseURL != "" {
		baseURLAttr = fmt.Sprintf("base_url = %q", baseURL)
	}
	return fmt.Sprintf(`
resource "authentik_system_settings" "name" {
  footer_links = [
	{
		name = "test"
		href = "https://google.com"
	}
  ]
  default_user_change_username = %[1]s
  %[2]s
}
`, value, baseURLAttr)
}
