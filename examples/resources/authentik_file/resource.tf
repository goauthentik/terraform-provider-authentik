# Upload all icons in a local folder and use one of them for an application

resource "authentik_file" "icon" {
  for_each = fileset("${path.module}/icons", "**/*.{svg,png}")

  name   = "application-icons/${each.value}"
  source = "${path.module}/icons/${each.value}"

  # Update references before the old file is deleted
  lifecycle {
    create_before_destroy = true
  }
}

resource "authentik_application" "example" {
  name      = "example-app"
  slug      = "example-app"
  meta_icon = authentik_file.icon["example.svg"].name
}
