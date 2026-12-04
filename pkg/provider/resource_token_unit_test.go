package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "goauthentik.io/api/v3"
)

func TestResourceTokenUserObject(t *testing.T) {
	const (
		collectionPath = "/api/v3/core/tokens/"
		tokenPath      = collectionPath + "service-token/"
		keyPath        = tokenPath + "view_key/"
		fullUser       = `{
			"pk": 42,
			"username": "service-account",
			"name": "Service account",
			"uid": "user-42",
			"date_joined": "2026-08-01T00:00:00Z",
			"is_superuser": false,
			"groups_obj": [],
			"roles_obj": [],
			"avatar": "",
			"uuid": "135f59ec-4852-41ec-854e-948e4c873dfd",
			"password_change_date": "2026-08-01T00:00:00Z",
			"last_updated": "2026-08-01T00:00:00Z"
		}`
		partialUser = `{
			"pk": 42,
			"username": "service-account",
			"name": "Service account",
			"uid": "user-42"
		}`
	)
	tests := []struct {
		name      string
		user      string
		run       func(context.Context, *schema.ResourceData, any) diag.Diagnostics
		existing  bool
		getKey    bool
		wantCalls []string
	}{
		{"read full user", fullUser, resourceTokenRead, true, false, []string{"GET " + tokenPath}},
		{"read partial user", partialUser, resourceTokenRead, true, true, []string{"GET " + tokenPath, "GET " + keyPath}},
		{"create with partial user", partialUser, resourceTokenCreate, false, false, []string{"POST " + collectionPath, "GET " + tokenPath}},
		{"update with partial user", partialUser, resourceTokenUpdate, true, false, []string{"PUT " + tokenPath, "GET " + tokenPath}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			var callsMu sync.Mutex
			client := newTokenTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				callsMu.Lock()
				calls = append(calls, r.Method+" "+r.URL.Path)
				callsMu.Unlock()

				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case collectionPath, tokenPath:
					if r.Method == http.MethodPost {
						w.WriteHeader(http.StatusCreated)
					}
					_, _ = fmt.Fprintf(w, `{
						"pk": "3fdd6742-e0e9-4a4e-8ffe-e89ba190393d",
						"identifier": "service-token",
						"user": 42,
						"intent": "app_password",
						"description": "Service token",
						"expires": null,
						"expiring": false,
						"user_obj": %s
					}`, tc.user)
				case keyPath:
					_, _ = fmt.Fprint(w, `{"key":"test-key"}`)
				default:
					http.NotFound(w, r)
				}
			})

			d := schema.TestResourceDataRaw(t, resourceToken().Schema, map[string]any{
				"identifier":   "service-token",
				"user":         42,
				"retrieve_key": tc.getKey,
			})
			if tc.existing {
				d.SetId("service-token")
			}

			diags := tc.run(t.Context(), d, client)

			require.False(t, diags.HasError(), "%v", diags)
			callsMu.Lock()
			assert.Equal(t, tc.wantCalls, calls)
			callsMu.Unlock()
			assert.Equal(t, "service-token", d.Id())
			assert.Equal(t, "service-token", d.Get("identifier"))
			assert.Equal(t, 42, d.Get("user"))
			assert.Equal(t, "app_password", d.Get("intent"))
			assert.Equal(t, "Service token", d.Get("description"))
			if tc.getKey {
				assert.Equal(t, "test-key", d.Get("key"))
			} else {
				assert.Empty(t, d.Get("key"))
			}
		})
	}
}

func TestResourceTokenReadErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		wantError string
		wantID    string
	}{
		{"deleted token", http.StatusNotFound, `{"detail":"Not found."}`, "", ""},
		{"forbidden token", http.StatusForbidden, `{"detail":"Forbidden."}`, "403 Forbidden", "service-token"},
		{"missing identifier", http.StatusOK, `{
			"pk": "3fdd6742-e0e9-4a4e-8ffe-e89ba190393d",
			"user_obj": {"pk":42,"username":"service-account","name":"Service account","uid":"user-42"}
		}`, "no value given for required property identifier", "service-token"},
		{"invalid user", http.StatusOK, `{
			"pk": "3fdd6742-e0e9-4a4e-8ffe-e89ba190393d",
			"identifier": "service-token",
			"user_obj": {"pk":42,"username":"service-account","name":"Service account"}
		}`, "no value given for required property date_joined", "service-token"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newTokenTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/v3/core/tokens/service-token/", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			})
			d := schema.TestResourceDataRaw(t, resourceToken().Schema, nil)
			d.SetId("service-token")

			diags := resourceTokenRead(t.Context(), d, client)

			if tc.wantError == "" {
				assert.False(t, diags.HasError(), "%v", diags)
			} else {
				require.True(t, diags.HasError(), "%v", diags)
				assert.Contains(t, diags[0].Summary, tc.wantError)
			}
			assert.Equal(t, tc.wantID, d.Id())
		})
	}
}

func newTokenTestClient(t *testing.T, handler http.HandlerFunc) *APIClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	config := api.NewConfiguration()
	config.Servers = api.ServerConfigurations{{URL: server.URL + "/api/v3"}}
	config.HTTPClient = server.Client()
	return &APIClient{client: api.NewAPIClient(config)}
}
