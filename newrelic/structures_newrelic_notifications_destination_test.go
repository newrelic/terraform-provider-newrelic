//go:build unit

package newrelic

import (
	"encoding/json"
	"testing"

	"github.com/newrelic/newrelic-client-go/v2/pkg/ai"
	"github.com/newrelic/newrelic-client-go/v2/pkg/notifications"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpandNotificationDestination(t *testing.T) {
	user := "test-user"
	basicAuthType := ai.AiNotificationsAuth{
		AuthType: "BASIC",
		User:     user,
	}
	basicAuth := map[string]interface{}{
		"user":     user,
		"password": "123456",
	}
	customHeadersAuthType := ai.AiNotificationsAuth{
		AuthType: "CUSTOM_HEADERS",
		CustomHeaders: []ai.AiNotificationsCustomHeaders{
			{
				Key: "testKey1",
			},
		},
	}
	customHeadersAuth := map[string]interface{}{
		"key":   "testKey1",
		"value": "testValue1",
	}
	webhookProperty := map[string]interface{}{
		"key":   "url",
		"value": "https://webhook.com",
	}
	emailProperty := map[string]interface{}{
		"key":   "email",
		"value": "example@email.com",
	}

	cases := map[string]struct {
		Data         map[string]interface{}
		ExpectErr    bool
		ExpectReason string
		Expanded     *notifications.AiNotificationsDestination
	}{
		"valid webhook destination  (no auth)": {
			Data: map[string]interface{}{
				"name":     "webhook-test",
				"type":     "WEBHOOK",
				"property": []interface{}{webhookProperty},
			},
			Expanded: &notifications.AiNotificationsDestination{
				Name: "webhook-test",
				Type: notifications.AiNotificationsDestinationTypeTypes.WEBHOOK,
				Properties: []notifications.AiNotificationsProperty{
					{
						Key:   "url",
						Value: "https://webhook.com",
					},
				},
			},
		},
		"valid pager duty destination (no properties)": {
			Data: map[string]interface{}{
				"name":       "pd-service-test",
				"type":       "PAGERDUTY_SERVICE_INTEGRATION",
				"auth_basic": []interface{}{basicAuth},
			},
			Expanded: &notifications.AiNotificationsDestination{
				Name: "pd-service-test",
				Type: notifications.AiNotificationsDestinationTypeTypes.PAGERDUTY_SERVICE_INTEGRATION,
				Auth: basicAuthType,
			},
		},
		"valid email destination (no auth)": {
			Data: map[string]interface{}{
				"name":     "email-test",
				"type":     "EMAIL",
				"property": []interface{}{emailProperty},
			},
			Expanded: &notifications.AiNotificationsDestination{
				Name: "email-test",
				Type: notifications.AiNotificationsDestinationTypeTypes.EMAIL,
				Properties: []notifications.AiNotificationsProperty{
					{
						Key:   "email",
						Value: "example@email.com",
					},
				},
			},
		},
		"valid secureURL webhook destination": {
			Data: map[string]interface{}{
				"name":     "webhook-test",
				"type":     "WEBHOOK",
				"property": []interface{}{webhookProperty},
			},
			Expanded: &notifications.AiNotificationsDestination{
				Name:       "webhook-test",
				Type:       notifications.AiNotificationsDestinationTypeTypes.WEBHOOK,
				Properties: []notifications.AiNotificationsProperty{},
				SecureURL: notifications.AiNotificationsSecureURL{
					Prefix: "https://webhook.com",
				},
			},
		},
		"valid webhook destination with custom headers auth": {
			Data: map[string]interface{}{
				"name":               "webhook-test",
				"type":               "WEBHOOK",
				"property":           []interface{}{webhookProperty},
				"auth_custom_header": []interface{}{customHeadersAuth},
			},
			Expanded: &notifications.AiNotificationsDestination{
				Name: "webhook-test",
				Type: notifications.AiNotificationsDestinationTypeTypes.WEBHOOK,
				Properties: []notifications.AiNotificationsProperty{
					{
						Key:   "email",
						Value: "example@email.com",
					},
				},
				Auth: customHeadersAuthType,
			},
		},
		"valid webhook destination with organization scope": {
			Data: map[string]interface{}{
				"name":     "webhook-test",
				"type":     "WEBHOOK",
				"property": []interface{}{webhookProperty},
				"scope": []interface{}{
					map[string]interface{}{
						"type": "ORGANIZATION",
						"id":   "mock-organization-id",
					},
				},
			},
			Expanded: &notifications.AiNotificationsDestination{
				Name: "webhook-test",
				Type: notifications.AiNotificationsDestinationTypeTypes.WEBHOOK,
				Properties: []notifications.AiNotificationsProperty{
					{
						Key:   "url",
						Value: "https://webhook.com",
					},
				},
			},
		},
		"valid webhook destination with account scope": {
			Data: map[string]interface{}{
				"name":     "webhook-test",
				"type":     "WEBHOOK",
				"property": []interface{}{webhookProperty},
				"scope": []interface{}{
					map[string]interface{}{
						"type": "ACCOUNT",
						"id":   "12345678",
					},
				},
			},
			Expanded: &notifications.AiNotificationsDestination{
				Name: "webhook-test",
				Type: notifications.AiNotificationsDestinationTypeTypes.WEBHOOK,
				Properties: []notifications.AiNotificationsProperty{
					{
						Key:   "url",
						Value: "https://webhook.com",
					},
				},
			},
		},
	}

	r := resourceNewRelicNotificationDestination()

	for _, tc := range cases {
		d := r.TestResourceData()

		for k, v := range tc.Data {
			if err := d.Set(k, v); err != nil {
				t.Fatalf("err: %s", err)
			}
		}

		expanded, err := expandNotificationDestination(d)

		if tc.ExpectErr {
			assert.NotNil(t, err)
			assert.Equal(t, err.Error(), tc.ExpectReason)
		} else {
			assert.Nil(t, err)
		}

		if tc.Expanded != nil {
			assert.Equal(t, tc.Expanded.Name, expanded.Name)
		}
	}
}

func TestFlattenNotificationDestination(t *testing.T) {
	r := resourceNewRelicNotificationDestination()
	guid := notifications.EntityGUID("testdestinationentityguid")

	cases := map[string]struct {
		Data         map[string]interface{}
		ExpectErr    bool
		ExpectReason string
		Flattened    *notifications.AiNotificationsDestination
	}{
		"minimal": {
			Data: map[string]interface{}{
				"name": "testing123",
				"type": "WEBHOOK",
				"guid": "testdestinationentityguid",
			},
			Flattened: &notifications.AiNotificationsDestination{
				Name: "testing123",
				Type: "WEBHOOK",
				GUID: guid,
			},
		},
	}

	for _, tc := range cases {
		if tc.Flattened != nil {
			d := r.TestResourceData()
			err := flattenNotificationDestination(tc.Flattened, d)
			assert.NoError(t, err)

			for k, v := range tc.Data {
				var x interface{}
				var ok bool
				if x, ok = d.GetOk(k); !ok {
					t.Fatalf("err: %s", err)
				}

				if k == "auth" {
					testFlattenNotificationDestinationAuth(t, v, tc.Flattened.Auth)
				} else {
					assert.Equal(t, x, v)
				}
			}
		}
	}
}

func TestFlattenNotificationDestinationDataSource(t *testing.T) {
	r := dataSourceNewRelicNotificationDestination()
	guid := notifications.EntityGUID("testdestinationentityguid")

	cases := map[string]struct {
		Data         map[string]interface{}
		ExpectErr    bool
		ExpectReason string
		Flattened    *notifications.AiNotificationsDestination
	}{
		"minimal": {
			Data: map[string]interface{}{
				"name": "testing123",
				"type": "WEBHOOK",
				"guid": "testdestinationentityguid",
			},
			Flattened: &notifications.AiNotificationsDestination{
				Name: "testing123",
				Type: "WEBHOOK",
				GUID: guid,
			},
		},
	}

	for _, tc := range cases {
		if tc.Flattened != nil {
			d := r.TestResourceData()
			err := flattenNotificationDestinationDataSource(tc.Flattened, notifications.AiNotificationsEntityScopeInput{}, d)
			assert.NoError(t, err)

			for k, v := range tc.Data {
				var x interface{}
				var ok bool
				if x, ok = d.GetOk(k); !ok {
					t.Fatalf("err: %s", err)
				}

				assert.Equal(t, x, v)
			}
		}
	}
}

func TestFlattenNotificationDestinationWithScope_OrganizationScope(t *testing.T) {
	r := resourceNewRelicNotificationDestination()
	guid := notifications.EntityGUID("testguid")

	destination := &notifications.AiNotificationsDestination{
		Name: "org-dest",
		Type: "WEBHOOK",
		GUID: guid,
		Scope: notifications.AiNotificationsEntityScope{
			Type: notifications.AiNotificationsEntityScopeTypeTypes.ORGANIZATION,
			ID:   "org-uuid-123",
		},
		Active: true,
	}

	d := r.TestResourceData()
	err := flattenNotificationDestination(destination, d)
	assert.NoError(t, err)

	assert.Equal(t, "org-dest", d.Get("name"))
	assert.Equal(t, string("WEBHOOK"), d.Get("type"))

	scopeList := d.Get("scope").([]interface{})
	assert.Len(t, scopeList, 1)
	scopeMap := scopeList[0].(map[string]interface{})
	assert.Equal(t, "ORGANIZATION", scopeMap["type"])
	assert.Equal(t, "org-uuid-123", scopeMap["id"])
}

func TestFlattenNotificationDestinationWithScope_AccountScope(t *testing.T) {
	r := resourceNewRelicNotificationDestination()
	guid := notifications.EntityGUID("testguid")

	destination := &notifications.AiNotificationsDestination{
		Name:      "acct-dest",
		Type:      "WEBHOOK",
		GUID:      guid,
		AccountID: 12345,
		Scope: notifications.AiNotificationsEntityScope{
			Type: notifications.AiNotificationsEntityScopeTypeTypes.ACCOUNT,
			ID:   "12345",
		},
		Active: true,
	}

	d := r.TestResourceData()
	err := flattenNotificationDestination(destination, d)
	assert.NoError(t, err)

	assert.Equal(t, "acct-dest", d.Get("name"))

	scopeList := d.Get("scope").([]interface{})
	assert.Len(t, scopeList, 1)
	scopeMap := scopeList[0].(map[string]interface{})
	assert.Equal(t, "ACCOUNT", scopeMap["type"])
	assert.Equal(t, "12345", scopeMap["id"])

	assert.Equal(t, 12345, d.Get("account_id"))
}

func TestFlattenNotificationDestination_SetsAccountScope(t *testing.T) {
	r := resourceNewRelicNotificationDestination()
	guid := notifications.EntityGUID("testguid")

	destination := &notifications.AiNotificationsDestination{
		Name:      "acct-dest",
		Type:      "WEBHOOK",
		GUID:      guid,
		AccountID: 99999,
		Scope: notifications.AiNotificationsEntityScope{
			Type: notifications.AiNotificationsEntityScopeTypeTypes.ACCOUNT,
			ID:   "99999",
		},
		Active: true,
	}

	d := r.TestResourceData()
	err := flattenNotificationDestination(destination, d)
	assert.NoError(t, err)

	scopeList := d.Get("scope").([]interface{})
	assert.Len(t, scopeList, 1)
	scopeMap := scopeList[0].(map[string]interface{})
	assert.Equal(t, "ACCOUNT", scopeMap["type"])
	assert.Equal(t, "99999", scopeMap["id"])
}

func TestFlattenNotificationDestinationDataSource_OrgScope(t *testing.T) {
	r := dataSourceNewRelicNotificationDestination()
	guid := notifications.EntityGUID("testguid")

	destination := &notifications.AiNotificationsDestination{
		ID:        "dest-id-123",
		Name:      "org-dest",
		Type:      "WEBHOOK",
		GUID:      guid,
		AccountID: 12345,
		Scope: notifications.AiNotificationsEntityScope{
			Type: notifications.AiNotificationsEntityScopeTypeTypes.ORGANIZATION,
			ID:   "org-uuid-456",
		},
		Active: true,
	}

	scope := notifications.AiNotificationsEntityScopeInput{
		Type: notifications.AiNotificationsEntityScopeTypeInputTypes.ORGANIZATION,
		ID:   "org-uuid-456",
	}

	d := r.TestResourceData()
	err := flattenNotificationDestinationDataSource(destination, scope, d)
	assert.NoError(t, err)

	assert.Equal(t, "org-dest", d.Get("name"))

	scopeList := d.Get("scope").([]interface{})
	assert.Len(t, scopeList, 1)
	scopeMap := scopeList[0].(map[string]interface{})
	assert.Equal(t, "ORGANIZATION", scopeMap["type"])
	assert.Equal(t, "org-uuid-456", scopeMap["id"])
}

func TestFlattenNotificationDestinationDataSource_AccountScope(t *testing.T) {
	r := dataSourceNewRelicNotificationDestination()
	guid := notifications.EntityGUID("testguid")

	destination := &notifications.AiNotificationsDestination{
		ID:        "dest-id-789",
		Name:      "acct-dest",
		Type:      "WEBHOOK",
		GUID:      guid,
		AccountID: 54321,
		Active:    true,
	}

	scope := notifications.AiNotificationsEntityScopeInput{
		Type: notifications.AiNotificationsEntityScopeTypeInputTypes.ACCOUNT,
		ID:   "54321",
	}

	d := r.TestResourceData()
	err := flattenNotificationDestinationDataSource(destination, scope, d)
	assert.NoError(t, err)

	scopeList := d.Get("scope").([]interface{})
	assert.Len(t, scopeList, 1)
	scopeMap := scopeList[0].(map[string]interface{})
	assert.Equal(t, "ACCOUNT", scopeMap["type"])
	assert.Equal(t, "54321", scopeMap["id"])
}

func testFlattenNotificationDestinationAuth(t *testing.T, v interface{}, auth ai.AiNotificationsAuth) {
	for ck, cv := range v.(map[string]interface{}) {
		switch ck {
		case "type":
			assert.Equal(t, cv, string(auth.AuthType))
		case "user":
			assert.Equal(t, cv, auth.User)
		}
	}
}

// Only the credentials block matching the chosen auth type may be sent;
// the others must be omitted (null), not serialized as empty objects.
func TestExpandNotificationDestinationAuth_OnlyChosenTypeSerialized(t *testing.T) {
	cases := map[string]struct {
		auth    *notifications.AiNotificationsCredentialsInput
		present string
		absent  []string
	}{
		"custom headers": {
			auth: expandNotificationDestinationAuthCustomHeaders([]interface{}{
				map[string]interface{}{"key": "X-Api-Key", "value": "v"},
			}),
			present: "customHeaders",
			absent:  []string{"basic", "token", "oauth2"},
		},
		"basic": {
			auth: expandNotificationDestinationAuthBasic([]interface{}{
				map[string]interface{}{"user": "u", "password": "p"},
			}),
			present: "basic",
			absent:  []string{"customHeaders", "token", "oauth2"},
		},
		"token": {
			auth: expandNotificationDestinationAuthToken([]interface{}{
				map[string]interface{}{"prefix": "Bearer", "token": "t"},
			}),
			present: "token",
			absent:  []string{"customHeaders", "basic", "oauth2"},
		},
		"oauth2 m2m": {
			auth: expandNotificationDestinationAuthOAuth2([]interface{}{
				map[string]interface{}{
					"grant_type":        "CLIENT_CREDENTIALS",
					"access_token_url":  "https://auth.example.com/oauth/token",
					"authorization_url": "",
					"client_id":         "id",
					"client_secret":     "secret",
					"audience":          "aud",
					"scope":             "read:alerts",
					"prefix":            "Bearer",
					"token":             "",
					"refresh_token":     "",
					"refreshable":       false,
					"refresh_interval":  0,
				},
			}),
			present: "oauth2",
			absent:  []string{"customHeaders", "basic", "token"},
		},
		"oauth2 authorization code": {
			auth: expandNotificationDestinationAuthOAuth2([]interface{}{
				map[string]interface{}{
					"grant_type":        "AUTHORIZATION_CODE",
					"access_token_url":  "https://auth.example.com/oauth/token",
					"authorization_url": "https://auth.example.com/oauth/authorize",
					"client_id":         "id",
					"client_secret":     "secret",
					"audience":          "",
					"scope":             "offline_access",
					"prefix":            "Bearer",
					"token":             "access",
					"refresh_token":     "refresh",
					"refreshable":       true,
					"refresh_interval":  3600,
				},
			}),
			present: "oauth2",
			absent:  []string{"customHeaders", "basic", "token"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(tc.auth)
			assert.NoError(t, err)

			var got map[string]interface{}
			assert.NoError(t, json.Unmarshal(raw, &got))

			assert.Contains(t, got, tc.present)
			for _, key := range tc.absent {
				assert.NotContains(t, got, key)
			}
		})
	}
}

// The oauth2 object must carry every field of the chosen grant type.
func TestExpandNotificationDestinationAuthOAuth2_Fields(t *testing.T) {
	cases := map[string]struct {
		input    map[string]interface{}
		expected map[string]interface{}
	}{
		"client credentials (m2m)": {
			input: map[string]interface{}{
				"grant_type":        "CLIENT_CREDENTIALS",
				"access_token_url":  "https://auth.example.com/oauth/token",
				"authorization_url": "",
				"client_id":         "id",
				"client_secret":     "secret",
				"audience":          "aud",
				"scope":             "read:alerts",
				"prefix":            "Bearer",
				"token":             "",
				"refresh_token":     "",
				"refreshable":       false,
				"refresh_interval":  0,
			},
			expected: map[string]interface{}{
				"grantType":      "CLIENT_CREDENTIALS",
				"accessTokenUrl": "https://auth.example.com/oauth/token",
				"clientId":       "id",
				"clientSecret":   "secret",
				"audience":       "aud",
				"scope":          "read:alerts",
				"prefix":         "Bearer",
				"refreshable":    false,
			},
		},
		"authorization code": {
			input: map[string]interface{}{
				"grant_type":        "AUTHORIZATION_CODE",
				"access_token_url":  "https://auth.example.com/oauth/token",
				"authorization_url": "https://auth.example.com/oauth/authorize",
				"client_id":         "id",
				"client_secret":     "secret",
				"audience":          "",
				"scope":             "offline_access",
				"prefix":            "Bearer",
				"token":             "access",
				"refresh_token":     "refresh",
				"refreshable":       true,
				"refresh_interval":  3600,
			},
			expected: map[string]interface{}{
				"grantType":        "AUTHORIZATION_CODE",
				"accessTokenUrl":   "https://auth.example.com/oauth/token",
				"authorizationUrl": "https://auth.example.com/oauth/authorize",
				"clientId":         "id",
				"clientSecret":     "secret",
				"scope":            "offline_access",
				"prefix":           "Bearer",
				"token":            "access",
				"refreshToken":     "refresh",
				"refreshable":      true,
				"refreshInterval":  float64(3600),
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			auth := expandNotificationDestinationAuthOAuth2([]interface{}{tc.input})
			assert.Equal(t, notifications.AiNotificationsAuthTypeTypes.OAUTH2, auth.Type)

			raw, err := json.Marshal(auth)
			assert.NoError(t, err)

			var top map[string]json.RawMessage
			assert.NoError(t, json.Unmarshal(raw, &top))

			var oauth2 map[string]interface{}
			assert.NoError(t, json.Unmarshal(top["oauth2"], &oauth2))

			for key, want := range tc.expected {
				assert.Equal(t, want, oauth2[key], key)
			}
		})
	}
}

// Slack destinations report OAUTH2 auth for their browser-based flow; that must not
// be written into auth_oauth2, or users would get a permanent diff on imported destinations.
func TestFlattenNotificationDestination_OAuth2Auth(t *testing.T) {
	cases := map[string]struct {
		destinationType notifications.AiNotificationsDestinationType
		expectedBlocks  int
	}{
		"webhook stores auth_oauth2":     {notifications.AiNotificationsDestinationTypeTypes.WEBHOOK, 1},
		"slack skips auth_oauth2":        {notifications.AiNotificationsDestinationTypeTypes.SLACK, 0},
		"slack collab skips auth_oauth2": {notifications.AiNotificationsDestinationTypeTypes.SLACK_COLLABORATION, 0},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := resourceNewRelicNotificationDestination().TestResourceData()
			destination := &notifications.AiNotificationsDestination{
				ID:   "id",
				Name: "name",
				Type: tc.destinationType,
				Auth: ai.AiNotificationsAuth{
					AuthType: ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.OAUTH2),
					ClientId: "client",
				},
			}

			assert.NoError(t, flattenNotificationDestination(destination, d))
			assert.Equal(t, tc.expectedBlocks, d.Get("auth_oauth2.#"))
		})
	}
}

func testWebhookProperty() []interface{} {
	return []interface{}{
		map[string]interface{}{"key": "url", "value": "https://example.com/webhook"},
	}
}

// Every webhook auth type, as the user would write it in configuration.
func testWebhookAuthConfigs() map[string]struct {
	config  map[string]interface{}
	present string // key expected in the serialized credentials; empty when no auth is configured
} {
	return map[string]struct {
		config  map[string]interface{}
		present string
	}{
		"no auth": {
			config: map[string]interface{}{},
		},
		"basic": {
			config: map[string]interface{}{
				"auth_basic": []interface{}{map[string]interface{}{"user": "u", "password": "p"}},
			},
			present: "basic",
		},
		"token": {
			config: map[string]interface{}{
				"auth_token": []interface{}{map[string]interface{}{"prefix": "Bearer", "token": "t"}},
			},
			present: "token",
		},
		"single custom header": {
			config: map[string]interface{}{
				"auth_custom_header": []interface{}{
					map[string]interface{}{"key": "X-Api-Key", "value": "v1"},
				},
			},
			present: "customHeaders",
		},
		"multiple custom headers": {
			config: map[string]interface{}{
				"auth_custom_header": []interface{}{
					map[string]interface{}{"key": "X-Api-Key", "value": "v1"},
					map[string]interface{}{"key": "X-Tenant-Id", "value": "v2"},
				},
			},
			present: "customHeaders",
		},
		"oauth2 m2m minimal": {
			config: map[string]interface{}{
				"auth_oauth2": []interface{}{map[string]interface{}{
					"grant_type":       "CLIENT_CREDENTIALS",
					"access_token_url": "https://auth.example.com/oauth/token",
					"client_id":        "id",
					"client_secret":    "secret",
				}},
			},
			present: "oauth2",
		},
		"oauth2 m2m full": {
			config: map[string]interface{}{
				"auth_oauth2": []interface{}{map[string]interface{}{
					"grant_type":       "CLIENT_CREDENTIALS",
					"access_token_url": "https://auth.example.com/oauth/token",
					"client_id":        "id",
					"client_secret":    "secret",
					"audience":         "https://api.example.com",
					"scope":            "read:alerts",
				}},
			},
			present: "oauth2",
		},
		"oauth2 authorization code": {
			config: map[string]interface{}{
				"auth_oauth2": []interface{}{map[string]interface{}{
					"grant_type":        "AUTHORIZATION_CODE",
					"access_token_url":  "https://auth.example.com/oauth/token",
					"authorization_url": "https://auth.example.com/oauth/authorize",
					"client_id":         "id",
					"client_secret":     "secret",
					"scope":             "offline_access",
				}},
			},
			present: "oauth2",
		},
	}
}

// Create and update must both send exactly the credentials object of the configured auth type.
func TestExpandNotificationDestination_AllWebhookAuthTypes(t *testing.T) {
	r := resourceNewRelicNotificationDestination()
	allAuthKeys := []string{"basic", "token", "customHeaders", "oauth2"}

	for name, tc := range testWebhookAuthConfigs() {
		tc := tc
		t.Run(name, func(t *testing.T) {
			raw := map[string]interface{}{
				"name":     "webhook-auth-test",
				"type":     "WEBHOOK",
				"property": testWebhookProperty(),
			}
			for k, v := range tc.config {
				raw[k] = v
			}

			createInput, err := expandNotificationDestination(schema.TestResourceDataRaw(t, r.Schema, raw))
			require.NoError(t, err)
			updateInput, err := expandNotificationDestinationUpdate(schema.TestResourceDataRaw(t, r.Schema, raw))
			require.NoError(t, err)

			for flow, auth := range map[string]*notifications.AiNotificationsCredentialsInput{
				"create": createInput.Auth,
				"update": updateInput.Auth,
			} {
				if tc.present == "" {
					assert.Nil(t, auth, flow)
					continue
				}
				require.NotNil(t, auth, flow)

				serialized, err := json.Marshal(auth)
				require.NoError(t, err)

				var got map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(serialized, &got))

				assert.Contains(t, got, "type", flow)
				for _, key := range allAuthKeys {
					if key == tc.present {
						assert.Contains(t, got, key, flow)
					} else {
						assert.NotContains(t, got, key, flow)
					}
				}
			}
		})
	}
}

func TestExpandNotificationDestination_OAuth2GrantTypeAndAudience(t *testing.T) {
	r := resourceNewRelicNotificationDestination()

	for name, grant := range map[string]notifications.AiNotificationsOAuth2GrantType{
		"oauth2 m2m full":           notifications.AiNotificationsOAuth2GrantTypeTypes.CLIENT_CREDENTIALS,
		"oauth2 authorization code": notifications.AiNotificationsOAuth2GrantTypeTypes.AUTHORIZATION_CODE,
	} {
		t.Run(name, func(t *testing.T) {
			raw := map[string]interface{}{
				"name":     "webhook-auth-test",
				"type":     "WEBHOOK",
				"property": testWebhookProperty(),
			}
			for k, v := range testWebhookAuthConfigs()[name].config {
				raw[k] = v
			}

			for flow, auth := range map[string]*notifications.AiNotificationsCredentialsInput{
				"create": func() *notifications.AiNotificationsCredentialsInput {
					in, err := expandNotificationDestination(schema.TestResourceDataRaw(t, r.Schema, raw))
					require.NoError(t, err)
					return in.Auth
				}(),
				"update": func() *notifications.AiNotificationsCredentialsInput {
					in, err := expandNotificationDestinationUpdate(schema.TestResourceDataRaw(t, r.Schema, raw))
					require.NoError(t, err)
					return in.Auth
				}(),
			} {
				require.NotNil(t, auth, flow)
				require.NotNil(t, auth.Oauth2, flow)
				assert.Equal(t, notifications.AiNotificationsAuthTypeTypes.OAUTH2, auth.Type, flow)
				assert.Equal(t, grant, auth.Oauth2.GrantType, flow)
			}
		})
	}
}

// Configuration validation: grant type is restricted and the auth blocks are mutually exclusive.
func TestValidateNotificationDestination_OAuth2(t *testing.T) {
	r := resourceNewRelicNotificationDestination()
	oauth2 := func(grant string) []interface{} {
		return []interface{}{map[string]interface{}{
			"grant_type":       grant,
			"access_token_url": "https://auth.example.com/oauth/token",
			"client_id":        "id",
			"client_secret":    "secret",
		}}
	}

	cases := map[string]struct {
		extra     map[string]interface{}
		expectErr bool
	}{
		"client credentials is valid":      {map[string]interface{}{"auth_oauth2": oauth2("CLIENT_CREDENTIALS")}, false},
		"authorization code is valid":      {map[string]interface{}{"auth_oauth2": oauth2("AUTHORIZATION_CODE")}, false},
		"unknown grant type is rejected":   {map[string]interface{}{"auth_oauth2": oauth2("PASSWORD")}, true},
		"lowercase grant type is rejected": {map[string]interface{}{"auth_oauth2": oauth2("client_credentials")}, true},
		"oauth2 with basic is rejected": {map[string]interface{}{
			"auth_oauth2": oauth2("CLIENT_CREDENTIALS"),
			"auth_basic":  []interface{}{map[string]interface{}{"user": "u", "password": "p"}},
		}, true},
		"oauth2 with token is rejected": {map[string]interface{}{
			"auth_oauth2": oauth2("CLIENT_CREDENTIALS"),
			"auth_token":  []interface{}{map[string]interface{}{"prefix": "Bearer", "token": "t"}},
		}, true},
		"oauth2 with custom header is rejected": {map[string]interface{}{
			"auth_oauth2":        oauth2("CLIENT_CREDENTIALS"),
			"auth_custom_header": []interface{}{map[string]interface{}{"key": "k", "value": "v"}},
		}, true},
		"two oauth2 blocks are rejected": {map[string]interface{}{
			"auth_oauth2": append(oauth2("CLIENT_CREDENTIALS"), oauth2("CLIENT_CREDENTIALS")...),
		}, true},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			raw := map[string]interface{}{
				"name":     "webhook-auth-test",
				"type":     "WEBHOOK",
				"property": testWebhookProperty(),
			}
			for k, v := range tc.extra {
				raw[k] = v
			}

			diags := r.Validate(terraform.NewResourceConfigRaw(raw))
			assert.Equal(t, tc.expectErr, diags.HasError(), "%v", diags)
		})
	}
}

// Reading a destination back must keep secrets, grant type and audience from state,
// and only populate the block of the auth type returned by the API.
func TestFlattenNotificationDestination_AllWebhookAuthTypes(t *testing.T) {
	r := resourceNewRelicNotificationDestination()
	authBlocks := []string{"auth_basic", "auth_token", "auth_custom_header", "auth_oauth2"}

	cases := map[string]struct {
		configName string
		api        ai.AiNotificationsAuth
		block      string // empty when no auth block should be set
		expected   map[string]interface{}
	}{
		"no auth": {
			configName: "no auth",
			api:        ai.AiNotificationsAuth{},
		},
		"basic": {
			configName: "basic",
			api: ai.AiNotificationsAuth{
				AuthType: ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.BASIC),
				User:     "u",
			},
			block:    "auth_basic",
			expected: map[string]interface{}{"0.user": "u", "0.password": "p"},
		},
		"token": {
			configName: "token",
			api: ai.AiNotificationsAuth{
				AuthType: ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.TOKEN),
				Prefix:   "Bearer",
			},
			block:    "auth_token",
			expected: map[string]interface{}{"0.prefix": "Bearer", "0.token": "t"},
		},
		"multiple custom headers": {
			configName: "multiple custom headers",
			api: ai.AiNotificationsAuth{
				AuthType: ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.CUSTOM_HEADERS),
				CustomHeaders: []ai.AiNotificationsCustomHeaders{
					{Key: "X-Api-Key"},
					{Key: "X-Tenant-Id"},
				},
			},
			block:    "auth_custom_header",
			expected: map[string]interface{}{"0.key": "X-Api-Key", "0.value": "v1", "1.key": "X-Tenant-Id", "1.value": "v2"},
		},
		"oauth2 m2m full": {
			configName: "oauth2 m2m full",
			api: ai.AiNotificationsAuth{
				AuthType:       ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.OAUTH2),
				AccessTokenURL: "https://auth.example.com/oauth/token",
				ClientId:       "id",
				Scope:          "read:alerts",
			},
			block: "auth_oauth2",
			expected: map[string]interface{}{
				"0.grant_type":       "CLIENT_CREDENTIALS",
				"0.access_token_url": "https://auth.example.com/oauth/token",
				"0.client_id":        "id",
				"0.client_secret":    "secret",
				"0.audience":         "https://api.example.com",
				"0.scope":            "read:alerts",
			},
		},
		"oauth2 authorization code": {
			configName: "oauth2 authorization code",
			api: ai.AiNotificationsAuth{
				AuthType:         ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.OAUTH2),
				AccessTokenURL:   "https://auth.example.com/oauth/token",
				AuthorizationURL: "https://auth.example.com/oauth/authorize",
				ClientId:         "id",
				Scope:            "offline_access",
			},
			block: "auth_oauth2",
			expected: map[string]interface{}{
				"0.grant_type":        "AUTHORIZATION_CODE",
				"0.access_token_url":  "https://auth.example.com/oauth/token",
				"0.authorization_url": "https://auth.example.com/oauth/authorize",
				"0.client_id":         "id",
				"0.client_secret":     "secret",
				"0.scope":             "offline_access",
			},
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			raw := map[string]interface{}{
				"name":     "webhook-auth-test",
				"type":     "WEBHOOK",
				"property": testWebhookProperty(),
			}
			for k, v := range testWebhookAuthConfigs()[tc.configName].config {
				raw[k] = v
			}
			d := schema.TestResourceDataRaw(t, r.Schema, raw)

			destination := &notifications.AiNotificationsDestination{
				ID:   "id",
				Name: "webhook-auth-test",
				Type: notifications.AiNotificationsDestinationTypeTypes.WEBHOOK,
				Auth: tc.api,
			}
			require.NoError(t, flattenNotificationDestination(destination, d))

			for _, block := range authBlocks {
				if block == tc.block {
					continue
				}
				assert.Equal(t, 0, d.Get(block+".#"), block)
			}
			if tc.block == "" {
				return
			}

			for path, want := range tc.expected {
				assert.Equal(t, want, d.Get(tc.block+"."+path), tc.block+"."+path)
			}
		})
	}
}
