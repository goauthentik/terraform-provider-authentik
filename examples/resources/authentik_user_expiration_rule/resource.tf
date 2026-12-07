# Deactivate users that have been inactive for 90 days, warning them a week before

resource "authentik_user_expiration_rule" "rule" {
  name                = "inactive-users"
  enabled             = true
  inactivity_duration = "days=90"
  warn_before         = "days=7"
}
