package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	api "goauthentik.io/api/v3"
	"goauthentik.io/terraform-provider-authentik/pkg/helpers"
)

func resourceToken() *schema.Resource {
	return &schema.Resource{
		Description:   "Directory --- ",
		CreateContext: resourceTokenCreate,
		ReadContext:   resourceTokenRead,
		UpdateContext: resourceTokenUpdate,
		DeleteContext: resourceTokenDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			// Computed
			"key": {
				Type:      schema.TypeString,
				Sensitive: true,
				Computed:  true,
			},
			"expires_in": {
				Type:     schema.TypeInt,
				Computed: true,
			},
			// Meta
			"retrieve_key": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
			},
			// Actual
			"identifier": {
				Type:     schema.TypeString,
				Required: true,
			},
			"user": {
				Type:     schema.TypeInt,
				Required: true,
			},
			"intent": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          api.INTENTENUM_API,
				Description:      helpers.EnumToDescription(api.AllowedIntentEnumEnumValues),
				ValidateDiagFunc: helpers.StringInEnum(api.AllowedIntentEnumEnumValues),
			},
			"expires": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"expiring": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  true,
			},
			"description": {
				Type:     schema.TypeString,
				Optional: true,
			},
		},
	}
}

func resourceTokenSchemaToModel(d *schema.ResourceData) (*api.TokenRequest, diag.Diagnostics) {
	m := api.TokenRequest{
		Identifier:  d.Get("identifier").(string),
		User:        new(int32(d.Get("user").(int))),
		Expiring:    new(d.Get("expiring").(bool)),
		Description: helpers.GetP[string](d, "description"),
	}

	if l, ok := d.Get("expires").(string); ok && l != "" {
		t, err := time.Parse(time.RFC3339, l)
		if err != nil {
			return nil, diag.FromErr(err)
		}
		m.Expires.Set(&t)
	}
	int := api.IntentEnum(d.Get("intent").(string))
	m.Intent = &int
	return &m, nil
}

func decodeTokenResponse(token *api.Token, response *http.Response, err error) (*api.Token, *http.Response, error) {
	var apiErr *api.GenericOpenAPIError
	if response == nil || response.StatusCode < 200 || response.StatusCode >= 300 || !errors.As(err, &apiErr) {
		return token, response, err
	}
	if apiErr.Error() != "no value given for required property date_joined" {
		return token, response, err
	}

	// shortcut: Authentik 2026.11 returns a partial token owner. Remove this fallback when the SDK supports the new response.
	type tokenFields api.Token
	partial := struct {
		tokenFields
		UserObj *api.PartialUser `json:"user_obj"`
	}{}
	if json.Unmarshal(apiErr.Body(), &partial) != nil || partial.Pk == "" || partial.Identifier == "" || partial.UserObj == nil {
		return token, response, err
	}

	decoded := api.Token(partial.tokenFields)
	return &decoded, response, nil
}

func resourceTokenCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	app, diags := resourceTokenSchemaToModel(d)
	if diags != nil {
		return diags
	}

	res, hr, err := decodeTokenResponse(c.client.CoreAPI.CoreTokensCreate(ctx).TokenRequest(*app).Execute())
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(res.Identifier)
	return resourceTokenRead(ctx, d, m)
}

func resourceTokenRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	var diags diag.Diagnostics
	c := m.(*APIClient)

	res, hr, err := decodeTokenResponse(c.client.CoreAPI.CoreTokensRetrieve(ctx, d.Id()).Execute())
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	helpers.SetWrapper(d, "identifier", res.Identifier)
	helpers.SetWrapper(d, "user", res.User)
	helpers.SetWrapper(d, "description", res.Description)
	helpers.SetWrapper(d, "intent", res.Intent)
	if res.Expires.IsSet() && res.Expires.Get() != nil {
		helpers.SetWrapper(d, "expires_in", time.Until(*res.Expires.Get()).Seconds())
	}
	if rt, ok := d.Get("retrieve_key").(bool); ok && rt {
		res, hr, err := c.client.CoreAPI.CoreTokensViewKeyRetrieve(ctx, d.Id()).Execute()
		if err != nil {
			return helpers.HTTPToDiag(d, hr, err)
		}
		helpers.SetWrapper(d, "key", res.Key)
	}
	return diags
}

func resourceTokenUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	app, di := resourceTokenSchemaToModel(d)
	if di != nil {
		return di
	}
	res, hr, err := decodeTokenResponse(c.client.CoreAPI.CoreTokensUpdate(ctx, d.Id()).TokenRequest(*app).Execute())
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(res.Identifier)
	return resourceTokenRead(ctx, d, m)
}

func resourceTokenDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	hr, err := c.client.CoreAPI.CoreTokensDestroy(ctx, d.Id()).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return diag.Diagnostics{}
}
