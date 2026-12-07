# Configure system settings

resource "authentik_system_settings" "settings" {
  base_url                     = "https://authentik.company"
  default_user_change_username = true
}
