package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "goauthentik.io/api/v3"
)

const testUserOffboardingResponse = `{"id":"0d70f5be-acb7-4159-b1eb-07fd30aef6d5","user":8,` +
	`"user_obj":{"pk":8,"username":"u","name":"u","is_active":true,"last_login":null,"email":"","attributes":{},"uid":"x"},` +
	`"scheduled_at":"2026-12-05T21:19:15Z","action":"deactivate","revoke_sessions":true,"revoke_tokens":true,"status":"pending",` +
	`"created_by_obj":{"pk":4,"username":"akadmin","name":"admin","is_active":true,"last_login":null,"email":"","attributes":{},"uid":"y"},` +
	`"created_at":"2026-12-04T21:19:33.010876Z","executed_at":null,"rule":null,"rule_obj":RULE_OBJ,"generated":false}`

func testUserOffboardingClient(t *testing.T, status int, body string) *APIClient {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	cfg := api.NewConfiguration()
	cfg.Servers = api.ServerConfigurations{{URL: srv.URL + "/api/v3"}}
	cfg.HTTPClient = srv.Client()
	return &APIClient{client: api.NewAPIClient(cfg)}
}

// authentik 2026.11 returns "rule_obj": null for offboardings that no rule created, which the
// 2026.11 client can't decode on its own.
func TestResourceUserOffboardingReadNullRule(t *testing.T) {
	client := testUserOffboardingClient(t, http.StatusOK, replaceRuleObj(testUserOffboardingResponse, "null"))
	d := schema.TestResourceDataRaw(t, resourceUserOffboarding().Schema, map[string]any{})
	d.SetId("0d70f5be-acb7-4159-b1eb-07fd30aef6d5")

	diags := resourceUserOffboardingRead(context.Background(), d, client)
	require.False(t, diags.HasError(), "%v", diags)
	assert.Equal(t, 8, d.Get("user"))
	assert.Equal(t, "deactivate", d.Get("action"))
	assert.Equal(t, "pending", d.Get("status"))
	assert.Equal(t, "2026-12-05T21:19:15Z", d.Get("scheduled_at"))
}

func TestResourceUserOffboardingReadWithRule(t *testing.T) {
	client := testUserOffboardingClient(t, http.StatusOK, replaceRuleObj(testUserOffboardingResponse, `{"pk":"r","name":"rule"}`))
	d := schema.TestResourceDataRaw(t, resourceUserOffboarding().Schema, map[string]any{})
	d.SetId("0d70f5be-acb7-4159-b1eb-07fd30aef6d5")

	diags := resourceUserOffboardingRead(context.Background(), d, client)
	require.False(t, diags.HasError(), "%v", diags)
	assert.Equal(t, "pending", d.Get("status"))
}

// Other decode failures and HTTP errors still surface.
func TestUserOffboardingWithoutRuleKeepsOtherErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"malformed response": {http.StatusOK, `{"id":"x","rule_obj":null}`},
		"not found":          {http.StatusNotFound, `{"detail":"Not found."}`},
	} {
		t.Run(name, func(t *testing.T) {
			client := testUserOffboardingClient(t, tc.status, tc.body)
			res, hr, err := client.client.LifecycleAPI.LifecycleUserOffboardingRetrieve(context.Background(), "x").Execute()
			require.Error(t, err)
			_, err = userOffboardingWithoutRule(res, hr, err)
			assert.Error(t, err)
		})
	}
}

func replaceRuleObj(body, ruleObj string) string {
	return strings.Replace(body, "RULE_OBJ", ruleObj, 1)
}

// authentik 2026.11 returns "group_obj": null for expiration rules without a group.
func TestResourceUserExpirationRuleReadNullGroup(t *testing.T) {
	client := testUserOffboardingClient(t, http.StatusOK, `{"pk":"r","pbm_uuid":"p","name":"rule","enabled":false,`+
		`"activity_basis":"last_login","group":null,"group_obj":null,"user_types":["internal","external"],`+
		`"inactivity_duration":"days=90","action":"deactivate","revoke_sessions":true,"revoke_tokens":true,`+
		`"warn_before":null,"notification_transports":[],"exclude_superusers":true,"policy_engine_mode":"any"}`)
	d := schema.TestResourceDataRaw(t, resourceUserExpirationRule().Schema, map[string]any{})
	d.SetId("r")

	diags := resourceUserExpirationRuleRead(context.Background(), d, client)
	require.False(t, diags.HasError(), "%v", diags)
	assert.Equal(t, "rule", d.Get("name"))
	assert.Equal(t, "last_login", d.Get("activity_basis"))
	assert.Equal(t, "", d.Get("group"))
	assert.Equal(t, []any{"internal", "external"}, d.Get("user_types"))
}
