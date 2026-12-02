//go:build unit

package newrelic

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeUnifiedNerdGraph serves the NerdGraph operations the Smart Alerts condition templates use, and
// records the requests the tests check. The handlers are added as the operations are.
type fakeUnifiedNerdGraph struct {
	mu sync.Mutex
	t  *testing.T

	// ops is every request's operation, in order, e.g. "standards".
	ops []string
	// standardsPages are the standardsSearch responses, one per page, as the JSON of the search result.
	// A request's cursor selects the page: none is the first, "page-N" is the Nth (0-based).
	standardsPages []string
	// standardsCursors is each standardsSearch request's cursor, "" for none.
	standardsCursors []string
	// standardsFilters is each standardsSearch request's filter.
	standardsFilters []interface{}

	// nrqlCondition is the condition without a template the NRQL condition APIs serve, nil until it's
	// created and after it's deleted.
	nrqlCondition map[string]interface{}
	// nrqlCreates and nrqlUpdates are the condition inputs of each create and update mutation.
	nrqlCreates []map[string]interface{}
	nrqlUpdates []map[string]interface{}

	// conditionCreates are the variables of each alertsConditionCreate.
	conditionCreates []map[string]interface{}
	// requestIDs are the request ids each conditionRequest asked for.
	requestIDs []string
	// requestStatuses are the statuses conditionRequest returns for each create's request, in order; the
	// last repeats. SUCCEEDED creates the condition from the template with the create's changes.
	requestStatuses []string
	// requestFailError is a FAILED request's error.
	requestFailError map[string]interface{}
	// requestPolls counts the polls of the last create's request.
	requestPolls int
	// requestCompleted reports whether the last create's request created its condition.
	requestCompleted bool
	// createdConditions counts the conditions created from the template, for their ids.
	createdConditions int
	// nrqlReadsNotFound is how many of the next nrqlCondition reads answer Not Found, as a read right
	// after a write may.
	nrqlReadsNotFound int
	// requestPollError, when set, is the GraphQL error every conditionRequest answers.
	requestPollError string
	// templateWarningTerm gives template 411 a WARNING term as well as its CRITICAL one. No real template
	// has a warning term yet.
	templateWarningTerm bool
}

const (
	fakeTemplateQuery = "SELECT max(cpuPercent) AS 'CPU usage (%)' FROM SystemSample FACET entityName AS 'entityName'"
	fakeRequestID     = "c1f6a2e0-3b7d-4f1a-9a52-6d0e8b4c2f71"
	// fakeTemplateConditionID is the id of the first condition created from the template; each next one
	// adds 1.
	fakeTemplateConditionID = 48213377
)

// applyTemplateConditionInput sets the condition to the one template 411 creates with the changes in an
// alertsConditionCreate's condition input, as nrqlCondition returns it: its terms' thresholds are 0,
// since the thresholds are generated per signal.
func (f *fakeUnifiedNerdGraph) applyTemplateConditionInput(input map[string]interface{}) {
	id := strconv.Itoa(fakeTemplateConditionID + f.createdConditions)
	f.createdConditions++

	term := map[string]interface{}{
		"operator": "ABOVE", "priority": "CRITICAL", "threshold": 0, "thresholdDuration": 300,
		"thresholdOccurrences": "ALL", "disableHealthStatusReporting": false, "disableEventCreation": false,
	}
	terms := map[interface{}]map[string]interface{}{"CRITICAL": term}
	if f.templateWarningTerm {
		terms["WARNING"] = map[string]interface{}{
			"operator": "ABOVE", "priority": "WARNING", "threshold": 0, "thresholdDuration": 600,
			"thresholdOccurrences": "AT_LEAST_ONCE", "disableHealthStatusReporting": false, "disableEventCreation": false,
		}
	}
	signal := map[string]interface{}{
		"aggregationWindow": 60, "evaluationOffset": nil, "evaluationDelay": nil, "fillOption": "NONE", "fillValue": nil,
		"aggregationMethod": "EVENT_FLOW", "aggregationDelay": 120, "aggregationTimer": nil, "slideBy": nil,
	}
	condition := map[string]interface{}{
		"id": id, "name": "CPU usage (%) (Infrastructure Agent)", "description": "", "titleTemplate": nil,
		"nrql":   map[string]interface{}{"query": fakeTemplateQuery, "dataAccountId": 1234567, "evaluationOffset": nil},
		"terms":  []interface{}{},
		"signal": signal,
	}
	if v, ok := input["name"]; ok {
		condition["name"] = v
	}
	if v, ok := input["description"]; ok {
		condition["description"] = v
	}
	if alerts, ok := input["alerts"].(map[string]interface{}); ok {
		condition["titleTemplate"] = alerts["titleTemplate"]
	}
	if data, ok := input["data"].(map[string]interface{}); ok {
		nrql := data["nrql"].(map[string]interface{})
		if v, ok := nrql["query"]; ok {
			condition["nrql"].(map[string]interface{})["query"] = v
		}
		if window, ok := nrql["window"].(map[string]interface{}); ok {
			signal["aggregationWindow"] = window["size"]
		}
	}
	termChanges, _ := input["terms"].(map[string]interface{})
	staticTerms, _ := termChanges["staticTerms"].([]interface{})
	for _, raw := range staticTerms {
		change := raw.(map[string]interface{})
		changed, ok := terms[change["priority"]]
		if !ok {
			f.t.Errorf("template 411 has no %v term", change["priority"])
			continue
		}
		if v, ok := change["thresholdDuration"]; ok {
			changed["thresholdDuration"] = v
		}
	}
	condition["terms"] = []interface{}{term}
	if warning, ok := terms["WARNING"]; ok {
		condition["terms"] = append(condition["terms"].([]interface{}), warning)
	}

	var base map[string]interface{}
	if err := json.Unmarshal([]byte(fakeNrqlCondition), &base); err != nil {
		f.t.Fatal(err)
	}
	for k, v := range condition {
		base[k] = v
	}
	f.nrqlCondition = base
}

// conditionRequestJSON returns the last create's request at its next poll, with the fields of its
// status's type: conditionId for SUCCEEDED, error for FAILED.
func (f *fakeUnifiedNerdGraph) conditionRequestJSON() string {
	statuses := f.requestStatuses
	if len(statuses) == 0 {
		statuses = []string{"IN_PROGRESS", "IN_PROGRESS", "SUCCEEDED"}
	}
	poll := f.requestPolls
	f.requestPolls++
	if poll >= len(statuses) {
		poll = len(statuses) - 1
	}

	request := map[string]interface{}{"requestId": fakeRequestID, "status": statuses[poll]}
	switch statuses[poll] {
	case "SUCCEEDED":
		if !f.requestCompleted {
			f.requestCompleted = true
			f.applyTemplateConditionInput(f.conditionCreates[len(f.conditionCreates)-1]["condition"].(map[string]interface{}))
		}
		request["conditionId"] = f.nrqlCondition["id"]
	case "FAILED":
		request["error"] = f.requestFailError
	}
	b, err := json.Marshal(request)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

// fakeNrqlCondition is the condition the NRQL condition APIs return before a mutation's input is applied.
const fakeNrqlCondition = `{
	"id":"778","name":"Queue depth","policyId":"7654321","enabled":true,"type":"STATIC","entityGuid":"MTIzNDU2N3xBSU9QU3xDT05ESVRJT058Nzc4",
	"description":"","runbookUrl":"","titleTemplate":null,"targetEntity":null,
	"nrql":{"query":"SELECT max(queueDepth) FROM QueueSample FACET queueName","dataAccountId":1234567,"evaluationOffset":null},
	"terms":[],
	"violationTimeLimit":"THREE_DAYS","violationTimeLimitSeconds":259200,
	"expiration":{"closeViolationsOnExpiration":false,"expirationDuration":null,"openViolationOnExpiration":false,"ignoreOnExpectedTermination":false},
	"signal":{"aggregationWindow":60,"evaluationOffset":null,"evaluationDelay":null,"fillOption":"NONE","fillValue":null,
		"aggregationMethod":"EVENT_FLOW","aggregationDelay":120,"aggregationTimer":null,"slideBy":null}}`

// applyNrqlConditionInput sets the condition to fakeNrqlCondition with the mutation input's fields, so
// a field the input leaves out takes fakeNrqlCondition's value, and returns its JSON.
func (f *fakeUnifiedNerdGraph) applyNrqlConditionInput(input map[string]interface{}) string {
	var condition map[string]interface{}
	if err := json.Unmarshal([]byte(fakeNrqlCondition), &condition); err != nil {
		f.t.Fatal(err)
	}
	for k, v := range input {
		condition[k] = v
	}
	f.nrqlCondition = condition
	return f.nrqlConditionJSON()
}

func (f *fakeUnifiedNerdGraph) nrqlConditionJSON() string {
	if f.nrqlCondition == nil {
		return "null"
	}
	b, err := json.Marshal(f.nrqlCondition)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

func (f *fakeUnifiedNerdGraph) operations() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ops...)
}

// newFakeUnifiedNerdGraph starts the fake and points the provider at it.
func newFakeUnifiedNerdGraph(t *testing.T) *fakeUnifiedNerdGraph {
	f := &fakeUnifiedNerdGraph{t: t}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)

	t.Setenv("NEW_RELIC_API_KEY", "NRAK-TEST")
	t.Setenv("NEW_RELIC_ACCOUNT_ID", "1234567")
	t.Setenv("NEW_RELIC_REGION", "US")
	t.Setenv("NEW_RELIC_NERDGRAPH_API_URL", server.URL)

	interval := templateRequestPollInterval
	templateRequestPollInterval = time.Millisecond
	t.Cleanup(func() { templateRequestPollInterval = interval })
	return f
}

func (f *fakeUnifiedNerdGraph) opCount(op string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, o := range f.ops {
		if o == op {
			n++
		}
	}
	return n
}

func (f *fakeUnifiedNerdGraph) cursors() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.standardsCursors...)
}

func (f *fakeUnifiedNerdGraph) filters() []interface{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]interface{}(nil), f.standardsFilters...)
}

func (f *fakeUnifiedNerdGraph) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string                 `json:"query"`
		Variables map[string]interface{} `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	var body string
	switch {
	case strings.Contains(req.Query, "standardsSearch("):
		f.ops = append(f.ops, "standards")
		page := 0
		cursor, _ := req.Variables["cursor"].(string)
		f.standardsCursors = append(f.standardsCursors, cursor)
		f.standardsFilters = append(f.standardsFilters, req.Variables["filter"])
		if cursor != "" {
			switch cursor {
			case "page-1":
				page = 1
			case "page-2":
				page = 2
			default:
				http.Error(w, "unexpected cursor "+cursor, http.StatusBadRequest)
				return
			}
		}
		body = `{"data":{"actor":{"account":{"alerts":{"standardsSearch":` + f.standardsPages[page] + `}}}}}`
	case strings.Contains(req.Query, "alertsNrqlConditionStaticCreate("):
		f.ops = append(f.ops, "nrqlCreate")
		input, _ := req.Variables["condition"].(map[string]interface{})
		f.nrqlCreates = append(f.nrqlCreates, input)
		body = `{"data":{"alertsNrqlConditionStaticCreate":` + f.applyNrqlConditionInput(input) + `}}`
	case strings.Contains(req.Query, "alertsNrqlConditionStaticUpdate("):
		f.ops = append(f.ops, "nrqlUpdate")
		input, _ := req.Variables["condition"].(map[string]interface{})
		f.nrqlUpdates = append(f.nrqlUpdates, input)
		body = `{"data":{"alertsNrqlConditionStaticUpdate":` + f.applyNrqlConditionInput(input) + `}}`
	case strings.Contains(req.Query, "alertsConditionCreate("):
		f.ops = append(f.ops, "conditionCreate")
		f.conditionCreates = append(f.conditionCreates, req.Variables)
		f.requestPolls, f.requestCompleted = 0, false
		body = fmt.Sprintf(`{"data":{"alertsConditionCreate":{"requestId":%q}}}`, fakeRequestID)
	case strings.Contains(req.Query, "conditionRequest("):
		f.ops = append(f.ops, "conditionRequest")
		requestID, _ := req.Variables["requestId"].(string)
		f.requestIDs = append(f.requestIDs, requestID)
		if f.requestPollError != "" {
			body = fmt.Sprintf(`{"errors":[{"message":%q}],"data":{"actor":{"account":{"alerts":{"conditionRequest":null}}}}}`, f.requestPollError)
			break
		}
		body = `{"data":{"actor":{"account":{"alerts":{"conditionRequest":` + f.conditionRequestJSON() + `}}}}}`
	case strings.Contains(req.Query, "alertsConditionDelete("):
		f.ops = append(f.ops, "delete")
		f.nrqlCondition = nil
		body = `{"data":{"alertsConditionDelete":{"id":"778"}}}`
	case strings.Contains(req.Query, "policy(id: $policyID)"):
		f.ops = append(f.ops, "policy")
		body = `{"data":{"actor":{"account":{"alerts":{"policy":{"id":"7654321","name":"Smart Alerts","incidentPreference":"PER_POLICY","accountId":1234567}}}}}}`
	case strings.Contains(req.Query, "nrqlCondition(id: $id)"):
		f.ops = append(f.ops, "nrqlRead")
		if f.nrqlReadsNotFound > 0 && f.nrqlCondition != nil {
			f.nrqlReadsNotFound--
			body = `{"errors":[{"message":"Not Found"}],"data":{"actor":{"account":{"alerts":{"nrqlCondition":null}}}}}`
			break
		}
		body = `{"data":{"actor":{"account":{"alerts":{"nrqlCondition":` + f.nrqlConditionJSON() + `}}}}}`
	default:
		http.Error(w, "unexpected query: "+req.Query, http.StatusBadRequest)
		return
	}
	_, _ = w.Write([]byte(body))
}
