# Create a custom permission on users

resource "authentik_rbac_custom_permission" "permission" {
  codename = "custom_approve_access"
  name     = "Can approve access"
  model    = "authentik_core.user"
}
