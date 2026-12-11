//go:build unit

package newrelic

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/newrelic/newrelic-client-go/v2/pkg/workloads"
	"github.com/stretchr/testify/require"
)

func TestFormatEntitySearchQueryTags(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Simple single tag",
			input:    "tags.accountId = '12345678'",
			expected: "`tags.accountId` = '12345678'",
		},
		{
			name:     "Multiple tags with AND",
			input:    "tags.accountId = '12345678' AND tags.environment='production' AND tags.language='java'",
			expected: "`tags.accountId` = '12345678' AND `tags.environment`='production' AND `tags.language`='java'",
		},
		{
			name:     "Tags with OR",
			input:    "tags.env='prod' OR tags.env='staging'",
			expected: "`tags.env`='prod' OR `tags.env`='staging'",
		},
		{
			name:     "Already backticked tags should not be modified",
			input:    "`tags.accountId` = '12345678' AND tags.environment='production'",
			expected: "`tags.accountId` = '12345678' AND `tags.environment`='production'",
		},
		{
			name:     "All tags already backticked",
			input:    "`tags.accountId` = '12345678' AND `tags.environment`='production'",
			expected: "`tags.accountId` = '12345678' AND `tags.environment`='production'",
		},
		{
			name:     "Tags with underscores",
			input:    "tags.account_id = '123' AND tags.env_name='test'",
			expected: "`tags.account_id` = '123' AND `tags.env_name`='test'",
		},
		{
			name:     "Tags with numbers",
			input:    "tags.version2 = '1.0' AND tags.cluster3='prod'",
			expected: "`tags.version2` = '1.0' AND `tags.cluster3`='prod'",
		},
		{
			name:     "Complex query with parentheses",
			input:    "(tags.env='prod' OR tags.env='staging') AND tags.app='myapp'",
			expected: "(`tags.env`='prod' OR `tags.env`='staging') AND `tags.app`='myapp'",
		},
		{
			name:     "Tag at the beginning of query",
			input:    "tags.environment='prod'",
			expected: "`tags.environment`='prod'",
		},
		{
			name:     "Tag at the end of query",
			input:    "type='APPLICATION' AND tags.env='prod'",
			expected: "type='APPLICATION' AND `tags.env`='prod'",
		},
		{
			name:     "Mixed conditions with non-tag fields",
			input:    "type='APPLICATION' AND tags.accountId='123' AND name LIKE 'prod%'",
			expected: "type='APPLICATION' AND `tags.accountId`='123' AND name LIKE 'prod%'",
		},
		{
			name:     "Empty query",
			input:    "",
			expected: "",
		},
		{
			name:     "Query without tags",
			input:    "type='APPLICATION' AND name='myapp'",
			expected: "type='APPLICATION' AND name='myapp'",
		},
		{
			name:     "Nested tags - tags.tags.REPOSITORY",
			input:    "tags.tags.REPOSITORY = 'myrepo'",
			expected: "`tags.tags.REPOSITORY` = 'myrepo'",
		},
		{
			name:     "Multiple nested tags",
			input:    "tags.tags.REPOSITORY = 'repo1' AND tags.tags.BRANCH='main'",
			expected: "`tags.tags.REPOSITORY` = 'repo1' AND `tags.tags.BRANCH`='main'",
		},
		{
			name:     "Mixed single and nested tags",
			input:    "tags.environment='prod' AND tags.tags.REPOSITORY='myrepo'",
			expected: "`tags.environment`='prod' AND `tags.tags.REPOSITORY`='myrepo'",
		},
		{
			name:     "Three-level nested tags",
			input:    "tags.foo.bar.baz = 'value'",
			expected: "`tags.foo.bar.baz` = 'value'",
		},
		{
			name:     "Nested tags with underscores",
			input:    "tags.tags.REPOSITORY_NAME = 'test_repo'",
			expected: "`tags.tags.REPOSITORY_NAME` = 'test_repo'",
		},
		{
			name:     "Already backticked nested tags",
			input:    "`tags.tags.REPOSITORY` = 'myrepo' AND tags.tags.BRANCH='main'",
			expected: "`tags.tags.REPOSITORY` = 'myrepo' AND `tags.tags.BRANCH`='main'",
		},
		{
			name:     "Complex query with nested tags and parentheses",
			input:    "(tags.tags.REPOSITORY='repo1' OR tags.tags.REPOSITORY='repo2') AND tags.env='prod'",
			expected: "(`tags.tags.REPOSITORY`='repo1' OR `tags.tags.REPOSITORY`='repo2') AND `tags.env`='prod'",
		},
		{
			name:     "Four-level nested tags",
			input:    "tags.tags.tags.tags.REPO = 'test'",
			expected: "`tags.tags.tags.tags.REPO` = 'test'",
		},
		{
			name:     "Five-level nested tags",
			input:    "tags.a.b.c.d.e = 'value'",
			expected: "`tags.a.b.c.d.e` = 'value'",
		},
		{
			name:     "Deep nesting with multiple conditions",
			input:    "tags.tags.tags.REPO='r1' AND tags.tags.BRANCH='main' AND tags.ENV='prod'",
			expected: "`tags.tags.tags.REPO`='r1' AND `tags.tags.BRANCH`='main' AND `tags.ENV`='prod'",
		},
		{
			name:     "Mixed depth nested tags in one query",
			input:    "tags.a='1' AND tags.b.c='2' AND tags.d.e.f='3' AND tags.g.h.i.j='4'",
			expected: "`tags.a`='1' AND `tags.b.c`='2' AND `tags.d.e.f`='3' AND `tags.g.h.i.j`='4'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatEntitySearchQueryTags(tt.input)
			if result != tt.expected {
				t.Errorf("formatEntitySearchQueryTags() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestExpandWorkloadResourceInputs(t *testing.T) {
	tests := []struct {
		name     string
		input    []interface{}
		expected []workloads.WorkloadResourceInput
	}{
		{
			name:     "No resources",
			input:    []interface{}{},
			expected: []workloads.WorkloadResourceInput{},
		},
		{
			name: "All fields set",
			input: []interface{}{
				map[string]interface{}{"id": 0, "link": "https://example.com/runbook", "text": "Runbook", "type": "CONFLUENCE"},
			},
			expected: []workloads.WorkloadResourceInput{
				{Link: "https://example.com/runbook", Text: "Runbook", Type: "CONFLUENCE"},
			},
		},
		{
			name: "Only link set, optional text and type are empty",
			input: []interface{}{
				map[string]interface{}{"id": 0, "link": "https://example.com/other", "text": "", "type": ""},
			},
			expected: []workloads.WorkloadResourceInput{
				{Link: "https://example.com/other"},
			},
		},
		{
			name: "Server assigned id is not sent",
			input: []interface{}{
				map[string]interface{}{"id": 42, "link": "https://example.com/a", "text": "A", "type": "JIRA"},
			},
			expected: []workloads.WorkloadResourceInput{
				{Link: "https://example.com/a", Text: "A", Type: "JIRA"},
			},
		},
		{
			name: "Multiple resources",
			input: []interface{}{
				map[string]interface{}{"id": 0, "link": "https://example.com/1", "text": "One", "type": "GITHUB"},
				map[string]interface{}{"id": 0, "link": "https://example.com/2", "text": "", "type": ""},
			},
			expected: []workloads.WorkloadResourceInput{
				{Link: "https://example.com/1", Text: "One", Type: "GITHUB"},
				{Link: "https://example.com/2"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, expandWorkloadResourceInputs(tt.input))
		})
	}
}

func TestFlattenWorkloadResources(t *testing.T) {
	t.Run("Nil input returns an empty, non-nil slice", func(t *testing.T) {
		got := flattenWorkloadResources(nil)
		require.NotNil(t, got)
		require.Len(t, got, 0)
	})

	t.Run("Empty input returns an empty slice", func(t *testing.T) {
		got := flattenWorkloadResources([]workloads.WorkloadResource{})
		require.NotNil(t, got)
		require.Len(t, got, 0)
	})

	t.Run("Maps every field using the schema key names", func(t *testing.T) {
		in := []workloads.WorkloadResource{
			{ID: 1, Link: "https://example.com/runbook", Text: "Runbook", Type: "CONFLUENCE"},
			{ID: 2, Link: "https://example.com/other"},
		}

		expected := []interface{}{
			map[string]interface{}{"id": 1, "link": "https://example.com/runbook", "text": "Runbook", "type": "CONFLUENCE"},
			map[string]interface{}{"id": 2, "link": "https://example.com/other", "text": "", "type": ""},
		}

		require.Equal(t, expected, flattenWorkloadResources(in))
	})
}

func TestValidateWorkloadResourceLink(t *testing.T) {
	tests := []struct {
		name        string
		link        string
		wantSummary string
	}{
		{name: "https URL", link: "https://example.com/runbook"},
		{name: "http URL with port and query", link: "http://example.com:8080/path?a=b"},
		{name: "uppercase scheme", link: "HTTPS://EXAMPLE.COM"},
		{name: "surrounding whitespace is trimmed for URLs", link: "  https://example.com  "},
		{name: "non-http scheme", link: "ftp://example.com/file"},
		{name: "mailto link", link: "mailto:team@example.com"},
		{name: "bare email address", link: "team@example.com"},
		{name: "empty string", link: "", wantSummary: "resources.link must not be empty"},
		{name: "whitespace only", link: "   ", wantSummary: "resources.link must not be empty"},
		{name: "no scheme", link: "example.com/runbook", wantSummary: `Invalid link "example.com/runbook"`},
		{name: "scheme-relative URL", link: "//example.com", wantSummary: `Invalid link "//example.com"`},
		{name: "http without host", link: "https://", wantSummary: `Invalid link "https://"`},
		{name: "javascript scheme", link: "javascript:alert(1)", wantSummary: `Invalid link "javascript:alert(1)"`},
		{name: "javascript scheme, mixed case", link: "JavaScript:alert(1)", wantSummary: `Invalid link "JavaScript:alert(1)"`},
		{name: "data scheme", link: "data:text/html,<h1>hi</h1>", wantSummary: `Invalid link "data:text/html,<h1>hi</h1>"`},
		{name: "vbscript scheme", link: "vbscript:msgbox(1)", wantSummary: `Invalid link "vbscript:msgbox(1)"`},
		{name: "email with surrounding whitespace", link: " team@example.com ", wantSummary: `Invalid link " team@example.com "`},
		{name: "email with display name", link: "Team <team@example.com>", wantSummary: `Invalid link "Team <team@example.com>"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := cty.GetAttrPath("resources")

			diags := validateWorkloadResourceLink(tt.link, path)

			if tt.wantSummary == "" {
				require.Empty(t, diags)
				return
			}

			require.Len(t, diags, 1)
			require.Equal(t, diag.Error, diags[0].Severity)
			require.Equal(t, tt.wantSummary, diags[0].Summary)
			require.Equal(t, path, diags[0].AttributePath)
		})
	}
}
