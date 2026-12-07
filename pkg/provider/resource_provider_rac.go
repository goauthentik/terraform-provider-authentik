package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	api "goauthentik.io/api/v3"
	"goauthentik.io/terraform-provider-authentik/pkg/helpers"
)

func resourceProviderRAC() *schema.Resource {
	return &schema.Resource{
		Description:   "Applications --- ",
		CreateContext: resourceProviderRACCreate,
		ReadContext:   resourceProviderRACRead,
		UpdateContext: resourceProviderRACUpdate,
		DeleteContext: resourceProviderRACDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},

			"authentication_flow": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"authorization_flow": {
				Type:     schema.TypeString,
				Required: true,
			},
			"property_mappings": {
				Type: schema.TypeList,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
				Optional: true,
			},
			"settings": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "{}",
				Description:      helpers.JSONDescription,
				DiffSuppressFunc: helpers.DiffSuppressJSON,
				ValidateDiagFunc: helpers.ValidateJSON,
			},
			"access_group": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Only devices in this access group can be accessed through this provider. When left empty, every device the user has access to can be accessed.",
			},
			"maximum_connections": {
				Type:        schema.TypeInt,
				Optional:    true,
				Default:     1,
				Description: "Maximum concurrent connections to a single device. Can be set to -1 to disable the limit.",
			},
			"auth_mode": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          api.RACPROVIDERAUTHMODEENUM_PROMPT,
				Description:      helpers.EnumToDescription(api.AllowedRACProviderAuthModeEnumEnumValues),
				ValidateDiagFunc: helpers.StringInEnum(api.AllowedRACProviderAuthModeEnumEnumValues),
			},
			"connection_expiry": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "seconds=0",
				Description:      helpers.RelativeDurationDescription,
				ValidateDiagFunc: helpers.ValidateRelativeDuration,
			},
		},
	}
}

func resourceProviderRACSchemaToProvider(d *schema.ResourceData) (*api.RACProviderRequest, diag.Diagnostics) {
	r := api.RACProviderRequest{
		Name:               d.Get("name").(string),
		AuthorizationFlow:  d.Get("authorization_flow").(string),
		PropertyMappings:   helpers.CastSlice[string](d, "property_mappings"),
		ConnectionExpiry:   new(d.Get("connection_expiry").(string)),
		AuthenticationFlow: *api.NewNullableString(helpers.GetP[string](d, "authentication_flow")),
		AccessGroup:        *api.NewNullableString(helpers.GetP[string](d, "access_group")),
		MaximumConnections: helpers.GetIntP(d, "maximum_connections"),
		AuthMode:           api.RACProviderAuthModeEnum(d.Get("auth_mode").(string)).Ptr(),
	}
	attr, err := helpers.GetJSON[map[string]any](d, ("settings"))
	r.Settings = attr
	return &r, err
}

func resourceProviderRACCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r, diags := resourceProviderRACSchemaToProvider(d)
	if diags != nil {
		return diags
	}

	res, hr, err := c.client.ProvidersAPI.ProvidersRacCreate(ctx).RACProviderRequest(*r).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(strconv.Itoa(int(res.Pk)))
	return resourceProviderRACRead(ctx, d, m)
}

func resourceProviderRACRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	id, err := strconv.ParseInt(d.Id(), 10, 32)
	if err != nil {
		return diag.FromErr(err)
	}
	res, hr, err := c.client.ProvidersAPI.ProvidersRacRetrieve(ctx, int32(id)).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	helpers.SetWrapper(d, "name", res.Name)
	helpers.SetWrapper(d, "authentication_flow", res.AuthenticationFlow.Get())
	helpers.SetWrapper(d, "authorization_flow", res.AuthorizationFlow)
	helpers.SetWrapper(d, "connection_expiry", res.ConnectionExpiry)
	helpers.SetWrapper(d, "access_group", res.AccessGroup.Get())
	helpers.SetWrapper(d, "maximum_connections", res.MaximumConnections)
	helpers.SetWrapper(d, "auth_mode", res.AuthMode)
	helpers.SetWrapper(d, "property_mappings", helpers.ListConsistentMerge(
		helpers.CastSlice[string](d, "property_mappings"),
		res.PropertyMappings,
	))
	return helpers.SetJSON(d, "settings", res.Settings)
}

func resourceProviderRACUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	id, err := strconv.ParseInt(d.Id(), 10, 32)
	if err != nil {
		return diag.FromErr(err)
	}
	app, diags := resourceProviderRACSchemaToProvider(d)
	if diags != nil {
		return diags
	}

	res, hr, err := c.client.ProvidersAPI.ProvidersRacUpdate(ctx, int32(id)).RACProviderRequest(*app).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(strconv.Itoa(int(res.Pk)))
	return resourceProviderRACRead(ctx, d, m)
}

func resourceProviderRACDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	id, err := strconv.ParseInt(d.Id(), 10, 32)
	if err != nil {
		return diag.FromErr(err)
	}
	hr, err := c.client.ProvidersAPI.ProvidersRacDestroy(ctx, int32(id)).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return diag.Diagnostics{}
}
