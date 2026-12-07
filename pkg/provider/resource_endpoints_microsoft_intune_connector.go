package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	api "goauthentik.io/api/v3"
	"goauthentik.io/terraform-provider-authentik/pkg/helpers"
)

func resourceEndpointsMicrosoftIntuneConnector() *schema.Resource {
	return &schema.Resource{
		Description:   "Endpoint Devices --- ",
		CreateContext: resourceEndpointsMicrosoftIntuneConnectorCreate,
		ReadContext:   resourceEndpointsMicrosoftIntuneConnectorRead,
		UpdateContext: resourceEndpointsMicrosoftIntuneConnectorUpdate,
		DeleteContext: resourceEndpointsMicrosoftIntuneConnectorDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},
			"enabled": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  true,
			},
			"client_id": {
				Type:     schema.TypeString,
				Required: true,
			},
			"client_secret": {
				Type:      schema.TypeString,
				Required:  true,
				Sensitive: true,
			},
			"tenant_id": {
				Type:     schema.TypeString,
				Required: true,
			},
			"certificate_authorities": {
				Type:        schema.TypeList,
				Optional:    true,
				Description: "Certificate authorities which issue device certificates via Intune, used by the endpoint stage to validate certificates.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
		},
	}
}

func resourceEndpointsMicrosoftIntuneConnectorSchemaToProvider(d *schema.ResourceData) *api.MicrosoftIntuneConnectorRequest {
	return &api.MicrosoftIntuneConnectorRequest{
		Name:                   d.Get("name").(string),
		Enabled:                new(d.Get("enabled").(bool)),
		ClientId:               d.Get("client_id").(string),
		ClientSecret:           d.Get("client_secret").(string),
		TenantId:               d.Get("tenant_id").(string),
		CertificateAuthorities: helpers.CastSlice[string](d, "certificate_authorities"),
	}
}

func resourceEndpointsMicrosoftIntuneConnectorCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r := resourceEndpointsMicrosoftIntuneConnectorSchemaToProvider(d)
	res, hr, err := c.client.EndpointsAPI.EndpointsMicrosoftIntuneConnectorsCreate(ctx).MicrosoftIntuneConnectorRequest(*r).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(*res.ConnectorUuid)
	return resourceEndpointsMicrosoftIntuneConnectorRead(ctx, d, m)
}

func resourceEndpointsMicrosoftIntuneConnectorRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	res, hr, err := c.client.EndpointsAPI.EndpointsMicrosoftIntuneConnectorsRetrieve(ctx, d.Id()).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	helpers.SetWrapper(d, "name", res.Name)
	helpers.SetWrapper(d, "enabled", res.Enabled)
	helpers.SetWrapper(d, "client_id", res.ClientId)
	helpers.SetWrapper(d, "tenant_id", res.TenantId)
	helpers.SetWrapper(d, "certificate_authorities", helpers.ListConsistentMerge(
		helpers.CastSlice[string](d, "certificate_authorities"),
		res.CertificateAuthorities,
	))
	return diag.Diagnostics{}
}

func resourceEndpointsMicrosoftIntuneConnectorUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r := resourceEndpointsMicrosoftIntuneConnectorSchemaToProvider(d)
	res, hr, err := c.client.EndpointsAPI.EndpointsMicrosoftIntuneConnectorsUpdate(ctx, d.Id()).MicrosoftIntuneConnectorRequest(*r).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(*res.ConnectorUuid)
	return resourceEndpointsMicrosoftIntuneConnectorRead(ctx, d, m)
}

func resourceEndpointsMicrosoftIntuneConnectorDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	hr, err := c.client.EndpointsAPI.EndpointsMicrosoftIntuneConnectorsDestroy(ctx, d.Id()).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return diag.Diagnostics{}
}
