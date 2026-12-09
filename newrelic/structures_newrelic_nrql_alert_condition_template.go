package newrelic

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/newrelic/newrelic-client-go/v2/newrelic"
	"github.com/newrelic/newrelic-client-go/v2/pkg/alerts"
)

// A NRQL alert condition with a `template` block is created from a New Relic Smart Alerts condition
// template, with the configuration's changes to it. There's no update for such a condition, so any
// change replaces it. Create sends alertsConditionCreate and polls the request it returns until the
// condition is created; Read, Update, Delete and import are those of a condition without a template.
//
// The attributes a template supplies aren't made Computed: that would also keep a value the
// configuration removes from a condition without a template, instead of clearing it. Instead, with a
// template, each gets a DiffSuppressFunc that suppresses its diff when the configuration leaves it out
// (null in d.GetRawConfig()), so the template's value stands. Without a template nothing is suppressed,
// and validateNrqlConditionTemplate requires what the schema required.

// templateRequestPollInterval is how often create polls conditionRequest while the condition's thresholds
// are generated. A variable so tests can shorten it.
var templateRequestPollInterval = 3 * time.Second

var (
	// Required without a template, but Optional so a template can supply them.
	requiredWithoutTemplateAttributes     = []string{"name", "nrql"}
	requiredWithoutTemplateTermAttributes = []string{"threshold"}

	// Optional today; their schema doesn't change. aggregation_window is already Computed.
	templateOptionalAttributes = []string{
		"description", "runbook_url", "title_template", "critical", "warning",
		"expiration_duration", "open_violation_on_expiration", "close_violations_on_expiration",
		"ignore_on_expected_termination", "aggregation_window", "slide_by", "fill_option",
		"fill_value", "aggregation_method", "aggregation_delay", "aggregation_timer",
		"evaluation_delay", "baseline_direction", "signal_seasonality",
		// They keep their schema defaults, as a term's operator does. A condition with a template doesn't
		// send them, and their diffs are suppressed like the others'.
		"type", "enabled", "violation_time_limit_seconds",
	}
	templateOptionalTermAttributes = []string{
		"threshold_duration", "threshold_occurrences", "prediction",
		// operator keeps its schema default, which a condition with a template doesn't send. CustomizeDiff
		// can't apply the default to conditions without a template instead: it can only set top-level
		// Computed attributes.
		"operator", "disable_health_status_reporting", "disable_event_creation",
	}

	// What a condition with a template may set: the fields of alertsConditionCreate's input.
	templateAllowedAttributes = []string{
		"account_id", "policy_id", "template", "name", "description",
		"title_template", "nrql", "aggregation_window", "critical", "warning",
	}
	templateAllowedNrqlAttributes = []string{"query"}
	templateAllowedTermAttributes = []string{"threshold_duration", "threshold_generation", "user_defined_threshold"}

	// Term attributes that only apply to a condition with a template.
	templateOnlyTermAttributes = []string{"threshold_generation", "user_defined_threshold"}

	// What CustomizeDiff replaces a condition with a template for, when it changes.
	templateReplacedAttributes = []string{
		"account_id", "template", "name", "description", "title_template", "nrql", "aggregation_window", "critical", "warning",
	}

	templatePriorities = []string{"critical", "warning"}
)

// nrqlAlertConditionTemplateAttributes are added to the newrelic_nrql_alert_condition schema.
func nrqlAlertConditionTemplateAttributes() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"template": {
			Type:     schema.TypeList,
			Optional: true,
			MaxItems: 1,
			// Any change to a condition with a template replaces it.
			ForceNew:    true,
			Description: "The template to create the condition from. Attributes the configuration leaves out come from the template.",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"id": {
						Type:        schema.TypeString,
						Required:    true,
						ForceNew:    true,
						Description: "The template's id.",
					},
					"version": {
						Type:        schema.TypeInt,
						Required:    true,
						ForceNew:    true,
						Description: "The template revision. Changing it replaces the condition.",
					},
				},
			},
		},
	}
}

// termTemplateAttributes are added to the critical and warning blocks.
func termTemplateAttributes() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		// nrqlCondition doesn't return threshold generation settings or user-defined thresholds, so
		// Read keeps the values last applied.
		"threshold_generation": {
			Type:        schema.TypeList,
			Optional:    true,
			MaxItems:    1,
			Description: "Settings for generating the term's per-signal thresholds, for a condition with a template. Each defaults to the template term's. Changing one generates the thresholds again.",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"multiplier": nullableFloatSchema("Adjusts each generated threshold by a factor of 1.2 to the power of the multiplier."),
					"min_value":  nullableFloatSchema("The lowest threshold generation may produce."),
					"max_value":  nullableFloatSchema("The highest threshold generation may produce."),
					"threshold_scope": {
						Type:        schema.TypeList,
						Optional:    true,
						Elem:        &schema.Schema{Type: schema.TypeString},
						Description: "Attributes to group signals by, one threshold per group. Each must be a FACET attribute of the condition's query.",
					},
				},
			},
		},
		"user_defined_threshold": {
			Type:        schema.TypeList,
			Optional:    true,
			Description: "A threshold that replaces the generated one for the signals matching its facets, for a condition with a template.",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"threshold": {
						Type:     schema.TypeFloat,
						Required: true,
					},
					"facet": {
						Type:     schema.TypeList,
						Required: true,
						MinItems: 1,
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"name": {
									Type:     schema.TypeString,
									Required: true,
								},
								"value": {
									Type:     schema.TypeString,
									Optional: true,
								},
							},
						},
					},
				},
			},
		},
	}
}

// addNrqlAlertConditionTemplateSchema adds the template attributes to the resource schema. The
// attributes a template supplies become Optional where they were Required, and suppress their diffs
// when a template supplies them.
func addNrqlAlertConditionTemplateSchema(s map[string]*schema.Schema) {
	for k, v := range nrqlAlertConditionTemplateAttributes() {
		s[k] = v
	}

	for _, priority := range templatePriorities {
		term := s[priority].Elem.(*schema.Resource).Schema
		for k, v := range termTemplateAttributes() {
			term[k] = v
		}
		for _, k := range requiredWithoutTemplateTermAttributes {
			makeTemplateSupplied(term[k])
		}
		for _, k := range append(append([]string{}, requiredWithoutTemplateTermAttributes...), templateOptionalTermAttributes...) {
			suppressWhenTemplateSupplies(term[k])
		}
	}

	for _, k := range requiredWithoutTemplateAttributes {
		makeTemplateSupplied(s[k])
	}
	for _, k := range append(append([]string{}, requiredWithoutTemplateAttributes...), templateOptionalAttributes...) {
		if contains(templatePriorities, k) {
			// A term block the configuration leaves out keeps the template's term. The block's suppress
			// function also runs for every attribute in it.
			suppressWhenTemplateSuppliesTerm(s[k])
		} else {
			suppressWhenTemplateSupplies(s[k])
		}
	}
}

// makeTemplateSupplied turns a Required attribute into one a template can supply. Without a template,
// validateNrqlConditionTemplate still requires it.
func makeTemplateSupplied(s *schema.Schema) {
	s.Required = false
	s.Optional = true
}

func suppressWhenTemplateSupplies(s *schema.Schema) {
	existing := s.DiffSuppressFunc
	s.DiffSuppressFunc = func(k, old, new string, d *schema.ResourceData) bool {
		if templateSupplies(k, d) {
			return true
		}
		return existing != nil && existing(k, old, new, d)
	}
}

func suppressWhenTemplateSuppliesTerm(s *schema.Schema) {
	existing := s.DiffSuppressFunc
	s.DiffSuppressFunc = func(k, old, new string, d *schema.ResourceData) bool {
		if hasNrqlConditionTemplate(d) && !termBlockConfigured(d.GetRawConfig(), strings.SplitN(k, ".", 2)[0]) {
			return true
		}
		return existing != nil && existing(k, old, new, d)
	}
}

// hasNrqlConditionTemplate reports whether the condition has a template, in the plan or state.
func hasNrqlConditionTemplate(d interface{ Get(string) interface{} }) bool {
	template, ok := d.Get("template").([]interface{})
	return ok && len(template) > 0
}

// templateSupplies reports whether the attribute at key comes from the condition's template: the
// condition has a template and the configuration leaves the attribute out.
func templateSupplies(key string, d *schema.ResourceData) bool {
	if !hasNrqlConditionTemplate(d) {
		return false
	}
	return rawConfigValue(d.GetRawConfig(), key).IsNull()
}

// termBlockConfigured reports whether the configuration has the critical or warning block.
func termBlockConfigured(config cty.Value, priority string) bool {
	return !rawConfigValue(config, priority+".0").IsNull()
}

// rawConfigValue returns the configuration value at a flatmap key such as "critical.0.operator", or a
// null value when the configuration leaves it, or a block containing it, out. A count key ("nrql.#") of
// an empty collection is null too, since that's how Terraform sends a list or set block that's left out.
func rawConfigValue(v cty.Value, key string) cty.Value {
	for _, part := range strings.Split(key, ".") {
		if v.IsNull() || !v.IsKnown() {
			return cty.NullVal(cty.DynamicPseudoType)
		}
		t := v.Type()
		switch {
		case t.IsObjectType():
			if !t.HasAttribute(part) {
				return cty.NullVal(cty.DynamicPseudoType)
			}
			v = v.GetAttr(part)
		case t.IsListType() || t.IsTupleType() || t.IsSetType():
			if part == "#" || part == "%" {
				// Terraform sends a block the configuration leaves out as an empty collection.
				if v.IsKnown() && v.LengthInt() == 0 {
					return cty.NullVal(cty.DynamicPseudoType)
				}
				return v
			}
			var index int
			if _, err := fmt.Sscanf(part, "%d", &index); err != nil || index >= v.LengthInt() {
				return cty.NullVal(cty.DynamicPseudoType)
			}
			v = v.Index(cty.NumberIntVal(int64(index)))
		default:
			return cty.NullVal(cty.DynamicPseudoType)
		}
	}
	return v
}

// validateNrqlConditionTemplate checks the configuration at plan time. Without a template, it requires
// what the schema requires for a condition without one. With a template, it allows only what
// alertsConditionCreate takes. The provider doesn't read the template: alertsConditionCreate rejects a
// term block for a priority the template doesn't have, at apply.
func validateNrqlConditionTemplate(d *schema.ResourceDiff) []error {
	config := d.GetRawConfig()
	if config.IsNull() {
		return nil
	}

	if template := rawConfigValue(config, "template"); !template.IsKnown() {
		return nil
	} else if template.IsNull() || template.LengthInt() == 0 {
		return validateNrqlConditionWithoutTemplate(config)
	}

	s := resourceNewRelicNrqlAlertCondition().Schema
	var errs []error
	for _, k := range configuredAttributes(config, s) {
		if !contains(templateAllowedAttributes, k) {
			errs = append(errs, fmt.Errorf("%s can't be set on a condition created from a template", k))
		}
	}
	if nrql := rawConfigValue(config, "nrql.0"); !nrql.IsNull() {
		for _, k := range configuredAttributes(nrql, s["nrql"].Elem.(*schema.Resource).Schema) {
			if !contains(templateAllowedNrqlAttributes, k) {
				errs = append(errs, fmt.Errorf("nrql.%s can't be set on a condition created from a template", k))
			}
		}
	}
	for _, priority := range templatePriorities {
		block := rawConfigValue(config, priority+".0")
		if block.IsNull() {
			continue
		}
		for _, k := range configuredAttributes(block, s[priority].Elem.(*schema.Resource).Schema) {
			if !contains(templateAllowedTermAttributes, k) {
				errs = append(errs, fmt.Errorf("%s.%s can't be set on a condition created from a template", priority, k))
			}
		}
		errs = append(errs, validateUserDefinedThresholdScope(priority, block)...)
	}
	return errs
}

// forceNewOnTemplateChange replaces an existing condition with a template when the configuration
// changes it: there's no update for such a condition.
//
// It forces each changed key in the plan, not the top-level attribute: ForceNew on a block doesn't
// mark a change nested in it as requiring replacement, and HasChange on a block also reports
// attributes whose diffs a template suppressed, since it reads schema defaults from the configuration.
func forceNewOnTemplateChange(d *schema.ResourceDiff) error {
	if d.Id() == "" || !hasNrqlConditionTemplate(d) {
		return nil
	}
	for _, k := range templateReplacedAttributes {
		changed := d.GetChangedKeysPrefix(k)
		sort.Strings(changed)
		for _, key := range changed {
			// A list's count isn't in the schema; forcing the list covers it.
			key = strings.TrimSuffix(key, ".#")
			if !d.HasChange(key) {
				continue
			}
			if err := d.ForceNew(key); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateUserDefinedThresholdScope checks that, with a threshold scope, each user-defined threshold
// names exactly the scope's attributes: thresholds are then one per group, keyed by those attributes.
// Without a scope they must name every facet of the query, which the backend checks.
func validateUserDefinedThresholdScope(priority string, block cty.Value) []error {
	scopeValue := rawConfigValue(block, "threshold_generation.0.threshold_scope")
	if !scopeValue.IsWhollyKnown() || scopeValue.IsNull() || scopeValue.LengthInt() == 0 {
		return nil
	}
	var scope []string
	for _, v := range scopeValue.AsValueSlice() {
		scope = append(scope, v.AsString())
	}
	sort.Strings(scope)

	thresholds := rawConfigValue(block, "user_defined_threshold")
	if !thresholds.IsWhollyKnown() || thresholds.IsNull() {
		return nil
	}
	var errs []error
	for i, threshold := range thresholds.AsValueSlice() {
		var names []string
		facets := rawConfigValue(threshold, "facet")
		if facets.IsNull() {
			continue
		}
		for _, facet := range facets.AsValueSlice() {
			names = append(names, rawConfigValue(facet, "name").AsString())
		}
		sort.Strings(names)
		if strings.Join(names, ",") != strings.Join(scope, ",") {
			errs = append(errs, fmt.Errorf(
				"%s.user_defined_threshold.%d must name exactly the threshold_scope attributes (%s), since thresholds are one per scope group; it names %s",
				priority, i, strings.Join(scope, ", "), strings.Join(names, ", "),
			))
		}
	}
	return errs
}

func validateNrqlConditionWithoutTemplate(config cty.Value) []error {
	var errs []error
	for _, k := range requiredWithoutTemplateAttributes {
		v := rawConfigValue(config, k)
		if v.IsKnown() && (v.IsNull() || v.Type().IsListType() && v.LengthInt() == 0) {
			errs = append(errs, fmt.Errorf("%s is required for a condition without a template", k))
		}
	}
	for _, priority := range templatePriorities {
		block := rawConfigValue(config, priority+".0")
		if block.IsNull() {
			continue
		}
		for _, k := range requiredWithoutTemplateTermAttributes {
			if v := rawConfigValue(block, k); v.IsKnown() && v.IsNull() {
				errs = append(errs, fmt.Errorf("%s.%s is required for a condition without a template", priority, k))
			}
		}
		for _, k := range templateOnlyTermAttributes {
			if v := rawConfigValue(block, k); v.IsKnown() && !v.IsNull() && v.LengthInt() > 0 {
				errs = append(errs, fmt.Errorf("%s.%s requires template", priority, k))
			}
		}
	}
	return errs
}

// configuredAttributes returns the attributes the configuration sets in a block, sorted, from the
// attributes in its schema.
func configuredAttributes(block cty.Value, s map[string]*schema.Schema) []string {
	var out []string
	for k := range s {
		v := rawConfigValue(block, k)
		if v.IsNull() {
			continue
		}
		if t := v.Type(); v.IsKnown() && (t.IsListType() || t.IsSetType()) && v.LengthInt() == 0 {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// configured reports whether the configuration sets the attribute at key.
func configured(d *schema.ResourceData, key string) bool {
	return !rawConfigValue(d.GetRawConfig(), key).IsNull()
}

func templatePriority(priority string) alerts.NrqlConditionPriority {
	return alerts.NrqlConditionPriority(strings.ToUpper(priority))
}

// expandUserDefinedThresholds returns a term's user-defined thresholds. A facet the configuration gives
// no value matches a signal that has no value for the attribute.
func expandUserDefinedThresholds(d *schema.ResourceData, priority string) []alerts.AlertsScopedThresholdInput {
	out := []alerts.AlertsScopedThresholdInput{}
	for i, raw := range d.Get(priority + ".0.user_defined_threshold").([]interface{}) {
		block := raw.(map[string]interface{})
		threshold := alerts.AlertsScopedThresholdInput{Threshold: block["threshold"].(float64), Facets: []alerts.AlertsFacetValueInput{}}
		for j, rawFacet := range block["facet"].([]interface{}) {
			facet := rawFacet.(map[string]interface{})
			var value *string
			if configured(d, fmt.Sprintf("%s.0.user_defined_threshold.%d.facet.%d.value", priority, i, j)) {
				value = stringPtr(facet["value"].(string))
			}
			threshold.Facets = append(threshold.Facets, alerts.AlertsFacetValueInput{Name: facet["name"].(string), Value: value})
		}
		out = append(out, threshold)
	}
	return out
}

func expandThresholdScope(d *schema.ResourceData, key string) []string {
	var scope []string
	for _, attr := range d.Get(key).([]interface{}) {
		scope = append(scope, attr.(string))
	}
	return scope
}

// nullableFloatSchema is an optional number held as a string, so state keeps a setting the configuration
// leaves out ("") apart from 0: the plugin SDK stores an unset TypeFloat as 0. The configuration sets it as
// a number, which Terraform converts.
func nullableFloatSchema(description string) *schema.Schema {
	return &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		ValidateFunc: validateNullableFloat,
		Description:  description,
	}
}

func validateNullableFloat(v interface{}, k string) ([]string, []error) {
	s := v.(string)
	if s == "" {
		return nil, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, []error{fmt.Errorf("%s must be a number, got %q", k, s)}
	}
	return nil, nil
}

// expandThresholdGeneration returns the term's threshold generation settings the configuration sets, or
// nil when it sets none.
func expandThresholdGeneration(d *schema.ResourceData, priority string) *alerts.AlertsConditionThresholdGenerationInput {
	prefix := priority + ".0.threshold_generation.0."
	generation := alerts.AlertsConditionThresholdGenerationInput{}
	set := false
	for k, field := range map[string]**float64{
		"multiplier": &generation.Multiplier,
		"min_value":  &generation.MinValue,
		"max_value":  &generation.MaxValue,
	} {
		if s := d.Get(prefix + k).(string); s != "" {
			// validateNullableFloat has checked it parses.
			v, _ := strconv.ParseFloat(s, 64)
			*field = &v
			set = true
		}
	}
	if configured(d, prefix+"threshold_scope") {
		if scope := expandThresholdScope(d, prefix+"threshold_scope"); len(scope) > 0 {
			generation.ThresholdScope = scope
			set = true
		}
	}
	if !set {
		return nil
	}
	return &generation
}

// expandConditionFromTemplateInput returns alertsConditionCreate's condition: the configuration's
// changes to the template.
func expandConditionFromTemplateInput(d *schema.ResourceData) alerts.AlertsConditionInput {
	condition := alerts.AlertsConditionInput{}
	if configured(d, "name") {
		condition.Name = stringPtr(d.Get("name").(string))
	}
	if configured(d, "description") {
		condition.Description = stringPtr(d.Get("description").(string))
	}
	if configured(d, "title_template") {
		condition.Alerts = &alerts.AlertsAlertBehaviorInput{TitleTemplate: stringPtr(d.Get("title_template").(string))}
	}
	nrql := &alerts.AlertsNrqlConditionDataInput{}
	if configured(d, "nrql.0.query") {
		nrql.Query = stringPtr(d.Get("nrql.0.query").(string))
	}
	if configured(d, "aggregation_window") {
		nrql.Window = &alerts.AlertsQueryWindowInput{Size: intPtr(d.Get("aggregation_window").(int))}
	}
	if nrql.Query != nil || nrql.Window != nil {
		condition.Data = &alerts.AlertsConditionDataInput{Nrql: nrql}
	}

	// Without a configured term block, terms is left out and the template's terms stand.
	var staticTerms []alerts.AlertsStaticConditionTermInput
	for _, priority := range templatePriorities {
		if !configured(d, priority+".0") {
			continue
		}
		term := alerts.AlertsStaticConditionTermInput{Priority: templatePriority(priority)}
		if configured(d, priority+".0.threshold_duration") {
			term.ThresholdDuration = intPtr(d.Get(priority + ".0.threshold_duration").(int))
		}
		term.ThresholdGeneration = expandThresholdGeneration(d, priority)
		if thresholds := expandUserDefinedThresholds(d, priority); len(thresholds) > 0 {
			term.UserDefinedThresholds = &thresholds
		}
		staticTerms = append(staticTerms, term)
	}
	if len(staticTerms) > 0 {
		condition.Terms = &alerts.AlertsConditionTermsInput{StaticTerms: staticTerms}
	}
	return condition
}

// awaitConditionRequest polls conditionRequest until the request is no longer IN_PROGRESS, or the timeout
// passes. A FAILED request is an error with its error's code and message. The plugin SDK ends a create's context at its
// timeout, so that's a timeout too. A timeout or a poll error names the request, which may still complete.
func awaitConditionRequest(
	ctx context.Context,
	client *newrelic.NewRelic,
	accountID int,
	requestID string,
	timeout time.Duration,
) (*alerts.AlertsConditionRequest, error) {
	timedOut := fmt.Errorf(
		"timed out after %s waiting for request %s to create the NRQL alert condition. The request may still complete, creating a condition this configuration doesn't manage",
		timeout, requestID,
	)
	deadline := time.Now().Add(timeout)
	for {
		request, err := client.Alerts.GetConditionRequestWithContext(ctx, accountID, requestID)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, timedOut
		}
		if err != nil {
			return nil, fmt.Errorf(
				"polling request %s to create the NRQL alert condition failed: %w. The request may still complete, creating a condition this configuration doesn't manage",
				requestID, withNerdGraphErrorDetail(err),
			)
		}
		// A new request may not be readable yet.
		if request != nil {
			switch request.Status {
			case alerts.AlertsConditionRequestStatusTypes.SUCCEEDED:
				return request, nil
			case alerts.AlertsConditionRequestStatusTypes.FAILED:
				detail := "no error given"
				if request.Error != nil {
					detail = string(request.Error.Code) + ": " + request.Error.Message
				}
				return nil, fmt.Errorf("creating the NRQL alert condition from its template failed: %s", detail)
			}
		}
		if time.Now().After(deadline) {
			return nil, timedOut
		}
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, timedOut
			}
			return nil, ctx.Err()
		case <-time.After(templateRequestPollInterval):
			// The interval has passed, so poll again.
		}
	}
}

// resourceNewRelicNrqlAlertConditionCreateFromTemplate sends alertsConditionCreate and waits for the
// request to create the condition, then waits for it to be readable and reads it. Nothing is saved to
// state unless the request creates the condition.
func resourceNewRelicNrqlAlertConditionCreateFromTemplate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConfig := meta.(*ProviderConfig)
	client := providerConfig.NewClient
	accountID := selectAccountID(providerConfig, d)
	policyID := d.Get("policy_id").(int)
	template := alerts.AlertsConditionTemplateReferenceInput{
		ID:      d.Get("template.0.id").(string),
		Version: d.Get("template.0.version").(int),
	}

	log.Printf("[INFO] Creating New Relic NRQL alert condition from template %s version %d via NerdGraph API", template.ID, template.Version)

	created, err := client.Alerts.CreateConditionFromTemplateWithContext(ctx, accountID, strconv.Itoa(policyID), template,
		expandConditionFromTemplateInput(d))
	if err != nil {
		return diag.FromErr(withNerdGraphErrorDetail(err))
	}
	if created == nil {
		return diag.Errorf("error creating nrql alert condition: response was nil")
	}

	request, err := awaitConditionRequest(ctx, client, accountID, created.RequestID, d.Timeout(schema.TimeoutCreate))
	if err != nil {
		return diag.FromErr(err)
	}
	if request.ConditionID == nil {
		return diag.Errorf("request %s to create the NRQL alert condition completed without a condition id", request.RequestID)
	}
	conditionID, err := strconv.Atoi(*request.ConditionID)
	if err != nil {
		return diag.FromErr(err)
	}
	// Set first, so a condition that isn't readable in time stays in state, tainted, rather than unmanaged.
	d.SetId(serializeIDs([]int{policyID, conditionID}))
	if _, err := awaitNrqlConditionReadable(ctx, client, accountID, conditionID, nrqlConditionCreateReadTimeout); err != nil {
		return diag.Errorf("NRQL alert condition %d was created but couldn't be read: %s", conditionID, err)
	}

	diags := resourceNewRelicNrqlAlertConditionRead(ctx, d, meta)
	if d.Id() == "" && !diags.HasError() {
		return diag.Errorf("NRQL alert condition %d was created but not found", conditionID)
	}
	return diags
}

// templateTermState is a condition with a template's term attributes that nrqlCondition doesn't return,
// by priority.
type templateTermState map[string]map[string]interface{}

// readTemplateTermState returns the term attributes Read keeps from the state, or nil for a condition
// without a template.
func readTemplateTermState(d *schema.ResourceData) templateTermState {
	if !hasNrqlConditionTemplate(d) {
		return nil
	}
	out := templateTermState{}
	for _, priority := range templatePriorities {
		if len(d.Get(priority).([]interface{})) == 0 {
			continue
		}
		out[priority] = map[string]interface{}{}
		for _, k := range templateOnlyTermAttributes {
			out[priority][k] = d.Get(priority + ".0." + k)
		}
	}
	return out
}

// restoreTemplateTermState sets the term attributes Read kept on the terms read.
func restoreTemplateTermState(d *schema.ResourceData, terms templateTermState) error {
	for priority, attributes := range terms {
		blocks := d.Get(priority).([]interface{})
		if len(blocks) == 0 {
			continue
		}
		block := blocks[0].(map[string]interface{})
		for k, v := range attributes {
			block[k] = v
		}
		if err := d.Set(priority, []interface{}{block}); err != nil {
			return fmt.Errorf("[DEBUG] Error setting nrql alert condition `%s`: %v", priority, err)
		}
	}
	return nil
}

// withNerdGraphErrorDetail adds the field and reason of each validation error NerdGraph reported to
// err's message. The alerts GraphQL error's message alone is often just "Validation Error".
func withNerdGraphErrorDetail(err error) error {
	var graphQLError *alerts.GraphQLErrorResponse
	if !errors.As(err, &graphQLError) {
		return err
	}
	var details []string
	for _, e := range graphQLError.Errors {
		for _, v := range e.Extensions.ValidationErrors {
			details = append(details, v.Name+": "+v.Reason)
		}
	}
	if len(details) == 0 {
		return err
	}
	return fmt.Errorf("%w (%s)", err, strings.Join(details, "; "))
}

func stringPtr(s string) *string { return &s }

func intPtr(i int) *int { return &i }

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
