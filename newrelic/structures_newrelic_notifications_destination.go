package newrelic

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/newrelic/newrelic-client-go/v2/pkg/ai"
	"github.com/newrelic/newrelic-client-go/v2/pkg/notifications"
)

func listValidNotificationsScopeTypes() []string {
	return []string{
		string(notifications.AiNotificationsEntityScopeTypeInputTypes.ACCOUNT),
		string(notifications.AiNotificationsEntityScopeTypeInputTypes.ORGANIZATION),
	}
}

func listValidNotificationsOAuth2GrantTypes() []string {
	return []string{
		string(notifications.AiNotificationsOAuth2GrantTypeTypes.AUTHORIZATION_CODE),
		string(notifications.AiNotificationsOAuth2GrantTypeTypes.CLIENT_CREDENTIALS),
	}
}

// migrateStateNewRelicNotificationDestinationV0toV1 currently facilitates migrating:
// remove is_user_authenticated argument
func migrateStateNewRelicNotificationDestinationV0toV1(ctx context.Context, rawState map[string]interface{}, meta interface{}) (map[string]interface{}, error) {
	delete(rawState, "is_user_authenticated")

	return rawState, nil
}

func expandNotificationDestination(d *schema.ResourceData) (*notifications.AiNotificationsDestinationInput, error) {
	destination := notifications.AiNotificationsDestinationInput{
		Name: d.Get("name").(string),
		Type: notifications.AiNotificationsDestinationType(d.Get("type").(string)),
	}

	if attr, ok := d.GetOk("auth_basic"); ok {
		destination.Auth = expandNotificationDestinationAuthBasic(attr.([]interface{}))
	}

	if attr, ok := d.GetOk("auth_token"); ok {
		destination.Auth = expandNotificationDestinationAuthToken(attr.([]interface{}))
	}

	if attr, ok := d.GetOk("auth_custom_header"); ok {
		destination.Auth = expandNotificationDestinationAuthCustomHeaders(attr.([]interface{}))
	}

	if attr, ok := d.GetOk("auth_oauth2"); ok {
		destination.Auth = expandNotificationDestinationAuthOAuth2(attr.([]interface{}))
	}

	properties := d.Get("property")
	props := properties.(*schema.Set).List()
	destination.Properties = expandNotificationDestinationProperties(props)

	if attr, ok := d.GetOk("secure_url"); ok {
		destination.SecureURL = expandNotificationDestinationSecureURLInput(attr.([]interface{}))
	}

	return &destination, nil
}

func expandNotificationDestinationSecureURLInput(url []interface{}) *notifications.AiNotificationsSecureURLInput {
	secureURLInput := notifications.AiNotificationsSecureURLInput{}

	for _, u := range url {
		uu := u.(map[string]interface{})
		secureURLInput.Prefix = uu["prefix"].(string)
		secureURLInput.SecureSuffix = notifications.SecureValue(uu["secure_suffix"].(string))
	}

	return &secureURLInput
}

func expandNotificationDestinationSecureURLUpdate(url []interface{}) *notifications.AiNotificationsSecureURLUpdate {
	secureURLUpdate := notifications.AiNotificationsSecureURLUpdate{}

	for _, u := range url {
		uu := u.(map[string]interface{})
		secureURLUpdate.Prefix = uu["prefix"].(string)
		secureURLUpdate.SecureSuffix = notifications.SecureValue(uu["secure_suffix"].(string))
	}

	return &secureURLUpdate
}

func expandNotificationDestinationAuthBasic(authRaw []interface{}) *notifications.AiNotificationsCredentialsInput {
	authInput := notifications.AiNotificationsCredentialsInput{}
	authInput.Type = notifications.AiNotificationsAuthTypeTypes.BASIC
	authInput.Basic = &notifications.AiNotificationsBasicAuthInput{}

	for _, a := range authRaw {
		aa := a.(map[string]interface{})
		authInput.Basic.User = aa["user"].(string)
		authInput.Basic.Password = notifications.SecureValue(aa["password"].(string))
	}

	return &authInput
}

func expandNotificationDestinationAuthToken(authRaw []interface{}) *notifications.AiNotificationsCredentialsInput {
	authInput := notifications.AiNotificationsCredentialsInput{}
	authInput.Type = notifications.AiNotificationsAuthTypeTypes.TOKEN
	authInput.Token = &notifications.AiNotificationsTokenAuthInput{}

	for _, a := range authRaw {
		aa := a.(map[string]interface{})
		authInput.Token.Token = notifications.SecureValue(aa["token"].(string))
		authInput.Token.Prefix = aa["prefix"].(string)
	}

	return &authInput
}

func expandNotificationDestinationAuthOAuth2(authRaw []interface{}) *notifications.AiNotificationsCredentialsInput {
	authInput := notifications.AiNotificationsCredentialsInput{}
	authInput.Type = notifications.AiNotificationsAuthTypeTypes.OAUTH2
	authInput.Oauth2 = &notifications.AiNotificationsOAuth2AuthInput{}

	for _, a := range authRaw {
		aa := a.(map[string]interface{})
		authInput.Oauth2.GrantType = notifications.AiNotificationsOAuth2GrantType(aa["grant_type"].(string))
		authInput.Oauth2.AccessTokenURL = aa["access_token_url"].(string)
		authInput.Oauth2.AuthorizationURL = aa["authorization_url"].(string)
		authInput.Oauth2.ClientId = aa["client_id"].(string)
		authInput.Oauth2.ClientSecret = notifications.SecureValue(aa["client_secret"].(string))
		authInput.Oauth2.Audience = aa["audience"].(string)
		authInput.Oauth2.Scope = aa["scope"].(string)
		authInput.Oauth2.Prefix = aa["prefix"].(string)
		authInput.Oauth2.Token = notifications.SecureValue(aa["token"].(string))
		authInput.Oauth2.RefreshToken = notifications.SecureValue(aa["refresh_token"].(string))
		authInput.Oauth2.Refreshable = aa["refreshable"].(bool)
		authInput.Oauth2.RefreshInterval = aa["refresh_interval"].(int)
	}

	return &authInput
}

func expandNotificationDestinationAuthCustomHeaders(authRaw []interface{}) *notifications.AiNotificationsCredentialsInput {
	authInput := notifications.AiNotificationsCredentialsInput{}
	authInput.Type = notifications.AiNotificationsAuthTypeTypes.CUSTOM_HEADERS

	customHeadersList := []notifications.AiNotificationsCustomHeaderInput{}

	for _, h := range authRaw {
		customHeadersList = append(customHeadersList, expandNotificationDestinationAuthCustomHeader(h.(map[string]interface{})))
	}

	customHeaders := notifications.AiNotificationsCustomHeadersAuthInput{CustomHeaders: customHeadersList}
	authInput.CustomHeaders = &customHeaders

	return &authInput
}

func expandNotificationDestinationAuthCustomHeader(authRaw map[string]interface{}) notifications.AiNotificationsCustomHeaderInput {
	customHeader := notifications.AiNotificationsCustomHeaderInput{}

	if key, ok := authRaw["key"]; ok {
		customHeader.Key = key.(string)
	}

	if value, ok := authRaw["value"]; ok {
		customHeader.Value = notifications.SecureValue(value.(string))
	}

	return customHeader
}

func expandNotificationDestinationUpdate(d *schema.ResourceData) (*notifications.AiNotificationsDestinationUpdate, error) {
	destination := notifications.AiNotificationsDestinationUpdate{
		Name:   d.Get("name").(string),
		Active: d.Get("active").(bool),
	}

	if attr, ok := d.GetOk("auth_basic"); ok {
		destination.Auth = expandNotificationDestinationAuthBasic(attr.([]interface{}))
	}

	if attr, ok := d.GetOk("auth_token"); ok {
		destination.Auth = expandNotificationDestinationAuthToken(attr.([]interface{}))
	}

	if attr, ok := d.GetOk("auth_custom_header"); ok {
		destination.Auth = expandNotificationDestinationAuthCustomHeaders(attr.([]interface{}))
	}

	if attr, ok := d.GetOk("auth_oauth2"); ok {
		destination.Auth = expandNotificationDestinationAuthOAuth2(attr.([]interface{}))
	}

	secureURL := d.Get("secure_url")
	destination.SecureURL = expandNotificationDestinationSecureURLUpdate(secureURL.([]interface{}))

	properties := d.Get("property")
	props := properties.(*schema.Set).List()
	destination.Properties = expandNotificationDestinationProperties(props)

	return &destination, nil
}

func expandNotificationDestinationProperties(properties []interface{}) []notifications.AiNotificationsPropertyInput {
	props := []notifications.AiNotificationsPropertyInput{}

	for _, p := range properties {
		props = append(props, expandNotificationDestinationProperty(p.(map[string]interface{})))
	}

	return props
}

func expandNotificationDestinationProperty(cfg map[string]interface{}) notifications.AiNotificationsPropertyInput {
	property := notifications.AiNotificationsPropertyInput{}

	if propertyKey, ok := cfg["key"]; ok {
		property.Key = propertyKey.(string)
	}

	if propertyValue, ok := cfg["value"]; ok {
		property.Value = propertyValue.(string)
	}

	if propertyDisplayValue, ok := cfg["display_value"]; ok {
		property.DisplayValue = propertyDisplayValue.(string)
	}

	if propertyLabel, ok := cfg["label"]; ok {
		property.Label = propertyLabel.(string)
	}

	return property
}

func flattenNotificationDestination(destination *notifications.AiNotificationsDestination, d *schema.ResourceData) error {
	if destination == nil {
		return nil
	}

	isOrgScoped := destination.Scope.Type == notifications.AiNotificationsEntityScopeTypeTypes.ORGANIZATION

	scopeData := []map[string]interface{}{
		{
			"type": string(destination.Scope.Type),
			"id":   destination.Scope.ID,
		},
	}
	if err := d.Set("scope", scopeData); err != nil {
		return err
	}

	var err error

	if err = d.Set("name", destination.Name); err != nil {
		return err
	}

	if err = d.Set("type", destination.Type); err != nil {
		return err
	}

	if err := d.Set("guid", destination.GUID); err != nil {
		return err
	}

	auth := flattenNotificationDestinationAuth(destination.Auth, d)

	var authAttr string
	switch destination.Auth.AuthType {
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.BASIC):
		authAttr = "auth_basic"
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.OAUTH2):
		// Slack destinations authenticate through a browser-based OAuth flow that is not managed via auth_oauth2.
		if !isOAuth2SlackType(destination.Type) {
			authAttr = "auth_oauth2"
		}
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.TOKEN):
		authAttr = "auth_token"
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.CUSTOM_HEADERS):
		authAttr = "auth_custom_header"
	}

	if authAttr != "" {
		if err := d.Set(authAttr, auth); err != nil {
			return fmt.Errorf("[DEBUG] Error setting notification auth: %#v", err)
		}
	}

	if err := d.Set("property", flattenNotificationDestinationProperties(destination.Properties)); err != nil {
		return err
	}

	if err := d.Set("active", destination.Active); err != nil {
		return err
	}

	// Only set account_id for non-org-scoped destinations (preserves backward compatibility)
	if !isOrgScoped {
		if err := d.Set("account_id", destination.AccountID); err != nil {
			return err
		}
	}

	if err := d.Set("status", destination.Status); err != nil {
		return err
	}

	if err := d.Set("last_sent", destination.LastSent); err != nil {
		return err
	}

	if err := d.Set("secure_url", flattenNotificationDestinationSecureURL(&destination.SecureURL, d)); err != nil {
		return err
	}

	return nil
}

func flattenNotificationDestinationAuth(a ai.AiNotificationsAuth, d *schema.ResourceData) []map[string]interface{} {
	authConfig := make([]map[string]interface{}, 1)

	switch a.AuthType {
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.BASIC):
		authConfig[0] = map[string]interface{}{
			"user":     a.User,
			"password": d.Get("auth_basic.0.password"),
		}
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.TOKEN):
		authConfig[0] = map[string]interface{}{
			"prefix": a.Prefix,
			"token":  d.Get("auth_token.0.token"),
		}
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.CUSTOM_HEADERS):
		customHeaders := flattenNotificationDestinationCustomHeaders(a.CustomHeaders, d)
		authConfig = customHeaders
	case ai.AiNotificationsAuthType(notifications.AiNotificationsAuthTypeTypes.OAUTH2):
		// Secrets, grant type and audience are not returned by the API, so they are kept from the config/state.
		authConfig[0] = map[string]interface{}{
			"access_token_url":  a.AccessTokenURL,
			"authorization_url": a.AuthorizationURL,
			"client_id":         a.ClientId,
			"prefix":            a.Prefix,
			"scope":             a.Scope,
			"refreshable":       a.Refreshable,
			"refresh_interval":  a.RefreshInterval,
			"grant_type":        d.Get("auth_oauth2.0.grant_type"),
			"audience":          d.Get("auth_oauth2.0.audience"),
			"client_secret":     d.Get("auth_oauth2.0.client_secret"),
			"token":             d.Get("auth_oauth2.0.token"),
			"refresh_token":     d.Get("auth_oauth2.0.refresh_token"),
		}
	}

	return authConfig
}

func flattenNotificationDestinationCustomHeaders(a []ai.AiNotificationsCustomHeaders, d *schema.ResourceData) []map[string]interface{} {
	customHeaders := []map[string]interface{}{}

	// Sorts the headers, so the created list will be consistent
	sort.Slice(a, func(i, j int) bool {
		return a[i].Key < a[j].Key
	})

	for _, customHeader := range a {
		customHeaders = append(customHeaders, flattenNotificationDestinationCustomHeader(customHeader, d, len(a)))
	}

	return customHeaders
}

func flattenNotificationDestinationCustomHeader(header ai.AiNotificationsCustomHeaders, d *schema.ResourceData, len int) map[string]interface{} {
	customHeaderResult := make(map[string]interface{})

	customHeaderResult["key"] = header.Key
	for i := 0; i <= len; i++ {
		keyPath := fmt.Sprintf("auth_custom_header.%d.key", i)
		if d.Get(keyPath) == header.Key {
			valuePath := fmt.Sprintf("auth_custom_header.%d.value", i)
			customHeaderResult["value"] = d.Get(valuePath)
		}
	}

	return customHeaderResult
}

func flattenNotificationDestinationProperties(p []notifications.AiNotificationsProperty) []map[string]interface{} {
	properties := []map[string]interface{}{}

	for _, property := range p {
		properties = append(properties, flattenNotificationDestinationProperty(property))
	}

	return properties
}

func flattenNotificationDestinationProperty(p notifications.AiNotificationsProperty) map[string]interface{} {
	propertyResult := make(map[string]interface{})

	propertyResult["key"] = p.Key
	propertyResult["value"] = p.Value
	propertyResult["display_value"] = p.DisplayValue
	propertyResult["label"] = p.Label

	return propertyResult
}

func flattenNotificationDestinationSecureURL(url *notifications.AiNotificationsSecureURL, d *schema.ResourceData) []map[string]interface{} {
	if url == nil || url.Prefix == "" {
		return nil
	}

	secureURLResult := make([]map[string]interface{}, 1)

	secureURLResult[0] = map[string]interface{}{
		"prefix":        url.Prefix,
		"secure_suffix": d.Get("secure_url.0.secure_suffix"),
	}

	return secureURLResult
}

func flattenNotificationDestinationSecureURLForDataSource(url *notifications.AiNotificationsSecureURL) []map[string]interface{} {
	if url == nil || url.Prefix == "" {
		return nil
	}

	secureURLResult := make([]map[string]interface{}, 1)

	secureURLResult[0] = map[string]interface{}{
		"prefix": url.Prefix,
	}

	return secureURLResult
}

func flattenNotificationDestinationDataSource(destination *notifications.AiNotificationsDestination, scope notifications.AiNotificationsEntityScopeInput, d *schema.ResourceData) error {
	if destination == nil {
		return nil
	}

	var err error

	d.SetId(destination.ID)

	if err = d.Set("name", destination.Name); err != nil {
		return err
	}

	if err = d.Set("type", destination.Type); err != nil {
		return err
	}

	if err := d.Set("property", flattenNotificationDestinationProperties(destination.Properties)); err != nil {
		return err
	}

	if err := d.Set("secure_url", flattenNotificationDestinationSecureURLForDataSource(&destination.SecureURL)); err != nil {
		return err
	}

	if err := d.Set("active", destination.Active); err != nil {
		return err
	}

	if err := d.Set("account_id", destination.AccountID); err != nil {
		return err
	}

	if err := d.Set("status", destination.Status); err != nil {
		return err
	}

	if err := d.Set("guid", destination.GUID); err != nil {
		return err
	}

	// Set scope from the input scope used for the query
	scopeData := []map[string]interface{}{
		{
			"type": string(scope.Type),
			"id":   scope.ID,
		},
	}
	if err := d.Set("scope", scopeData); err != nil {
		return err
	}

	return nil
}

func buildEntityScopeInput(d *schema.ResourceData, accountID int) *notifications.AiNotificationsEntityScopeInput {
	scopeList, ok := d.GetOk("scope")
	if ok {
		items, ok := scopeList.([]interface{})
		if ok && len(items) > 0 {
			scopeMap, ok := items[0].(map[string]interface{})
			if ok {
				return &notifications.AiNotificationsEntityScopeInput{
					Type: notifications.AiNotificationsEntityScopeTypeInput(scopeMap["type"].(string)),
					ID:   scopeMap["id"].(string),
				}
			}
		}
	}

	return &notifications.AiNotificationsEntityScopeInput{
		Type: notifications.AiNotificationsEntityScopeTypeInputTypes.ACCOUNT,
		ID:   strconv.Itoa(accountID),
	}
}
