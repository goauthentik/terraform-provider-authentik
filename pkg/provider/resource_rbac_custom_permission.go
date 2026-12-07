package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	api "goauthentik.io/api/v3"
	"goauthentik.io/terraform-provider-authentik/pkg/helpers"
)

func resourceRBACCustomPermission() *schema.Resource {
	return &schema.Resource{
		Description:   "RBAC --- ",
		CreateContext: resourceRBACCustomPermissionCreate,
		ReadContext:   resourceRBACCustomPermissionRead,
		UpdateContext: resourceRBACCustomPermissionUpdate,
		DeleteContext: resourceRBACCustomPermissionDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"codename": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Must start with `custom_`, followed by lowercase letters, digits, and underscores.",
			},
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},
			"model": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Model the permission applies to, as `app_label.model_name`, for example `authentik_core.user`.",
			},
			"permission": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Full permission name, as `app_label.codename`.",
			},
		},
	}
}

func resourceRBACCustomPermissionSchemaToModel(d *schema.ResourceData) *api.CustomPermissionRequest {
	return &api.CustomPermissionRequest{
		Codename: d.Get("codename").(string),
		Name:     d.Get("name").(string),
		Model:    d.Get("model").(string),
	}
}

func resourceRBACCustomPermissionCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r := resourceRBACCustomPermissionSchemaToModel(d)
	res, hr, err := c.client.RbacAPI.RbacCustomPermissionsCreate(ctx).CustomPermissionRequest(*r).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(strconv.Itoa(int(res.Pk)))
	return resourceRBACCustomPermissionRead(ctx, d, m)
}

func resourceRBACCustomPermissionRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	id, err := strconv.ParseInt(d.Id(), 10, 32)
	if err != nil {
		return diag.FromErr(err)
	}

	res, hr, err := c.client.RbacAPI.RbacCustomPermissionsRetrieve(ctx, int32(id)).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	helpers.SetWrapper(d, "codename", res.Codename)
	helpers.SetWrapper(d, "name", res.Name)
	helpers.SetWrapper(d, "model", res.Model)
	helpers.SetWrapper(d, "permission", res.Permission)
	return diag.Diagnostics{}
}

func resourceRBACCustomPermissionUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	id, err := strconv.ParseInt(d.Id(), 10, 32)
	if err != nil {
		return diag.FromErr(err)
	}

	r := resourceRBACCustomPermissionSchemaToModel(d)
	_, hr, err := c.client.RbacAPI.RbacCustomPermissionsUpdate(ctx, int32(id)).CustomPermissionRequest(*r).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return resourceRBACCustomPermissionRead(ctx, d, m)
}

func resourceRBACCustomPermissionDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	id, err := strconv.ParseInt(d.Id(), 10, 32)
	if err != nil {
		return diag.FromErr(err)
	}
	hr, err := c.client.RbacAPI.RbacCustomPermissionsDestroy(ctx, int32(id)).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return diag.Diagnostics{}
}
