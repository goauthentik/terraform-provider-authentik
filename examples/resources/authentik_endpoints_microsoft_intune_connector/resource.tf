# Create a Microsoft Intune connector

resource "authentik_endpoints_microsoft_intune_connector" "intune" {
  name          = "intune"
  client_id     = "00000000-0000-0000-0000-000000000000"
  client_secret = var.intune_client_secret
  tenant_id     = "00000000-0000-0000-0000-000000000000"
}
