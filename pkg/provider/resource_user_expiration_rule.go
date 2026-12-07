package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	api "goauthentik.io/api/v3"
	"goauthentik.io/terraform-provider-authentik/pkg/helpers"
)

func resourceUserExpirationRule() *schema.Resource {
	return &schema.Resource{
		Description:   "Enterprise --- ",
		CreateContext: resourceUserExpirationRuleCreate,
		ReadContext:   resourceUserExpirationRuleRead,
		UpdateContext: resourceUserExpirationRuleUpdate,
		DeleteContext: resourceUserExpirationRuleDelete,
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
				Default:  false,
			},
			"activity_basis": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          api.ACTIVITYBASISENUM_SUCCESSFUL_EVENTS,
				Description:      helpers.EnumToDescription(api.AllowedActivityBasisEnumEnumValues),
				ValidateDiagFunc: helpers.StringInEnum(api.AllowedActivityBasisEnumEnumValues),
			},
			"group": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Only expire members of this group (including descendant groups). Leave empty to apply to every user.",
			},
			"user_types": {
				Type:        schema.TypeList,
				Optional:    true,
				Computed:    true,
				Description: "Only expire users of these types. Service accounts are excluded by default.",
				Elem: &schema.Schema{
					Type:             schema.TypeString,
					Description:      helpers.EnumToDescription(api.AllowedUserTypeEnumEnumValues),
					ValidateDiagFunc: helpers.StringInEnum(api.AllowedUserTypeEnumEnumValues),
				},
			},
			"inactivity_duration": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "days=90",
				Description:      "How long a user may be inactive before they are expired.",
				ValidateDiagFunc: helpers.ValidateRelativeDuration,
			},
			"action": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          api.OFFBOARDINGACTIONENUM_DEACTIVATE,
				Description:      helpers.EnumToDescription(api.AllowedOffboardingActionEnumEnumValues),
				ValidateDiagFunc: helpers.StringInEnum(api.AllowedOffboardingActionEnumEnumValues),
			},
			"revoke_sessions": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  true,
			},
			"revoke_tokens": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  true,
			},
			"warn_before": {
				Type:             schema.TypeString,
				Optional:         true,
				Description:      "Schedule the offboarding and notify the user this long before they expire. Leave empty to expire users without warning.",
				ValidateDiagFunc: helpers.ValidateRelativeDuration,
			},
			"notification_transports": {
				Type:        schema.TypeList,
				Optional:    true,
				Description: "Transports used to warn the user. If none are selected, the notification is only shown in the authentik UI.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"exclude_superusers": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Never expire members of a superuser group.",
			},
			"policy_engine_mode": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          api.POLICYENGINEMODE_ANY,
				Description:      helpers.EnumToDescription(api.AllowedPolicyEngineModeEnumValues),
				ValidateDiagFunc: helpers.StringInEnum(api.AllowedPolicyEngineModeEnumValues),
			},
		},
	}
}

func resourceUserExpirationRuleSchemaToModel(d *schema.ResourceData) *api.UserExpirationRuleRequest {
	m := api.UserExpirationRuleRequest{
		Name:                   d.Get("name").(string),
		Enabled:                new(d.Get("enabled").(bool)),
		ActivityBasis:          api.ActivityBasisEnum(d.Get("activity_basis").(string)).Ptr(),
		Group:                  *api.NewNullableString(helpers.GetP[string](d, "group")),
		InactivityDuration:     new(d.Get("inactivity_duration").(string)),
		Action:                 api.OffboardingActionEnum(d.Get("action").(string)).Ptr(),
		RevokeSessions:         new(d.Get("revoke_sessions").(bool)),
		RevokeTokens:           new(d.Get("revoke_tokens").(bool)),
		WarnBefore:             *api.NewNullableString(helpers.GetP[string](d, "warn_before")),
		NotificationTransports: helpers.CastSlice[string](d, "notification_transports"),
		ExcludeSuperusers:      new(d.Get("exclude_superusers").(bool)),
		PolicyEngineMode:       api.PolicyEngineMode(d.Get("policy_engine_mode").(string)).Ptr(),
	}
	if _, ok := d.GetOk("user_types"); ok {
		m.UserTypes = helpers.CastSliceString[api.UserTypeEnum](helpers.CastSlice[string](d, "user_types"))
	}
	return &m
}

// userExpirationRuleWithoutGroup works around `group_obj` being null for rules without a group.
func userExpirationRuleWithoutGroup(res *api.UserExpirationRule, hr *http.Response, err error) (*api.UserExpirationRule, error) {
	return withNullObject(res, hr, err, "group_obj", `{"pk":"","name":""}`)
}

func resourceUserExpirationRuleCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r := resourceUserExpirationRuleSchemaToModel(d)
	res, hr, err := c.client.LifecycleAPI.LifecycleUserExpirationRulesCreate(ctx).UserExpirationRuleRequest(*r).Execute()
	res, err = userExpirationRuleWithoutGroup(res, hr, err)
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(*res.Pk)
	return resourceUserExpirationRuleRead(ctx, d, m)
}

func resourceUserExpirationRuleRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	res, hr, err := c.client.LifecycleAPI.LifecycleUserExpirationRulesRetrieve(ctx, d.Id()).Execute()
	res, err = userExpirationRuleWithoutGroup(res, hr, err)
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	helpers.SetWrapper(d, "name", res.Name)
	helpers.SetWrapper(d, "enabled", res.Enabled)
	helpers.SetWrapper(d, "activity_basis", res.ActivityBasis)
	helpers.SetWrapper(d, "group", res.Group.Get())
	helpers.SetWrapper(d, "user_types", helpers.ListConsistentMerge(
		helpers.CastSliceString[api.UserTypeEnum](helpers.CastSlice[string](d, "user_types")),
		res.UserTypes,
	))
	helpers.SetWrapper(d, "inactivity_duration", res.InactivityDuration)
	helpers.SetWrapper(d, "action", res.Action)
	helpers.SetWrapper(d, "revoke_sessions", res.RevokeSessions)
	helpers.SetWrapper(d, "revoke_tokens", res.RevokeTokens)
	helpers.SetWrapper(d, "warn_before", res.WarnBefore.Get())
	helpers.SetWrapper(d, "notification_transports", helpers.ListConsistentMerge(
		helpers.CastSlice[string](d, "notification_transports"),
		res.NotificationTransports,
	))
	helpers.SetWrapper(d, "exclude_superusers", res.ExcludeSuperusers)
	helpers.SetWrapper(d, "policy_engine_mode", res.PolicyEngineMode)
	return diag.Diagnostics{}
}

func resourceUserExpirationRuleUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	r := resourceUserExpirationRuleSchemaToModel(d)
	res, hr, err := c.client.LifecycleAPI.LifecycleUserExpirationRulesUpdate(ctx, d.Id()).UserExpirationRuleRequest(*r).Execute()
	_, err = userExpirationRuleWithoutGroup(res, hr, err)
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return resourceUserExpirationRuleRead(ctx, d, m)
}

func resourceUserExpirationRuleDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	hr, err := c.client.LifecycleAPI.LifecycleUserExpirationRulesDestroy(ctx, d.Id()).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return diag.Diagnostics{}
}
