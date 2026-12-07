package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	api "goauthentik.io/api/v3"
	"goauthentik.io/terraform-provider-authentik/pkg/helpers"
)

func resourceRBACPermissionCheck() *schema.Resource {
	return &schema.Resource{
		Description:   "RBAC --- ",
		CreateContext: resourceRBACPermissionCheckCreate,
		ReadContext:   resourceRBACPermissionCheckRead,
		UpdateContext: resourceRBACPermissionCheckUpdate,
		DeleteContext: resourceRBACPermissionCheckDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},
			"expression": {
				Type:             schema.TypeString,
				Required:         true,
				DiffSuppressFunc: helpers.DiffSuppressExpression,
			},
			"endpoints": {
				Type:        schema.TypeList,
				Required:    true,
				Description: "API endpoints this check is bound to, for example `core/users:list`.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
		},
	}
}

func resourceRBACPermissionCheckSchemaToModel(d *schema.ResourceData) *api.PermissionCheckRequest {
	return &api.PermissionCheckRequest{
		Name:       d.Get("name").(string),
		Expression: d.Get("expression").(string),
		Endpoints:  helpers.CastSlice[string](d, "endpoints"),
	}
}

func resourceRBACPermissionCheckCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r := resourceRBACPermissionCheckSchemaToModel(d)
	res, hr, err := c.client.RbacAPI.RbacPermissionChecksCreate(ctx).PermissionCheckRequest(*r).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(res.Pk)
	return resourceRBACPermissionCheckRead(ctx, d, m)
}

func resourceRBACPermissionCheckRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	res, hr, err := c.client.RbacAPI.RbacPermissionChecksRetrieve(ctx, d.Id()).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	helpers.SetWrapper(d, "name", res.Name)
	helpers.SetWrapper(d, "expression", res.Expression)
	helpers.SetWrapper(d, "endpoints", helpers.ListConsistentMerge(
		helpers.CastSlice[string](d, "endpoints"),
		res.Endpoints,
	))
	return diag.Diagnostics{}
}

func resourceRBACPermissionCheckUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r := resourceRBACPermissionCheckSchemaToModel(d)
	_, hr, err := c.client.RbacAPI.RbacPermissionChecksUpdate(ctx, d.Id()).PermissionCheckRequest(*r).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return resourceRBACPermissionCheckRead(ctx, d, m)
}

func resourceRBACPermissionCheckDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	hr, err := c.client.RbacAPI.RbacPermissionChecksDestroy(ctx, d.Id()).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return diag.Diagnostics{}
}
