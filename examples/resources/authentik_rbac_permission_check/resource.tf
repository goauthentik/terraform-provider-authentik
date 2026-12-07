# Create a permission check bound to listing users

resource "authentik_rbac_permission_check" "check" {
  name       = "users-list"
  expression = <<-EOT
    def has_permission(request):
        return request.user.is_active
  EOT
  endpoints  = ["core/users:list"]
}
