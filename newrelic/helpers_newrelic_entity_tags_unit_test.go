//go:build unit

package newrelic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	nr "github.com/newrelic/newrelic-client-go/v2/newrelic"
	"github.com/newrelic/newrelic-client-go/v2/pkg/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tagMeta(key string, values ...entities.EntityTagValueWithMetadata) entities.EntityTagWithMetadata {
	return entities.EntityTagWithMetadata{Key: key, Values: values}
}

func editable(v string) entities.EntityTagValueWithMetadata {
	return entities.EntityTagValueWithMetadata{Mutable: true, Value: v}
}

func readOnly(v string) entities.EntityTagValueWithMetadata {
	return entities.EntityTagValueWithMetadata{Mutable: false, Value: v}
}

func requested(keys ...string) []entities.TaggingTagInput {
	out := make([]entities.TaggingTagInput, len(keys))
	for i, k := range keys {
		out[i] = entities.TaggingTagInput{Key: k, Values: []string{"v"}}
	}
	return out
}

func TestFindReadOnlyTagKeys(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		requested []entities.TaggingTagInput
		existing  []entities.EntityTagWithMetadata
		expected  []readOnlyTagKey
	}{
		{
			name:      "entity without tags",
			requested: requested("team"),
			expected:  nil,
		},
		{
			name:      "requested key is new on the entity",
			requested: requested("team"),
			existing:  []entities.EntityTagWithMetadata{tagMeta("language", readOnly("go"))},
			expected:  nil,
		},
		{
			name:      "key whose values are all editable is allowed",
			requested: requested("team"),
			existing:  []entities.EntityTagWithMetadata{tagMeta("team", editable("a"), editable("b"))},
			expected:  nil,
		},
		{
			name:      "key with only a read-only value is rejected",
			requested: requested("aag.app"),
			existing:  []entities.EntityTagWithMetadata{tagMeta("aag.app", readOnly("orig"))},
			expected:  []readOnlyTagKey{{Key: "aag.app", ReadOnlyValues: []string{"orig"}}},
		},
		{
			name:      "key mixing read-only and editable values is rejected, reporting only the read-only ones",
			requested: requested("aag.app"),
			existing:  []entities.EntityTagWithMetadata{tagMeta("aag.app", readOnly("orig"), editable("added"))},
			expected:  []readOnlyTagKey{{Key: "aag.app", ReadOnlyValues: []string{"orig"}}},
		},
		{
			name:      "read-only keys that were not requested are ignored",
			requested: requested("team"),
			existing: []entities.EntityTagWithMetadata{
				tagMeta("account", readOnly("acct")),
				tagMeta("team", editable("a")),
			},
			expected: nil,
		},
		{
			// not a reserved key for the API, yet read-only on an APM entity: the decision must come from the
			// per-value flag and not from a fixed list of key names
			name:      "language is rejected when its value is read-only",
			requested: requested("language"),
			existing:  []entities.EntityTagWithMetadata{tagMeta("language", readOnly("go"))},
			expected:  []readOnlyTagKey{{Key: "language", ReadOnlyValues: []string{"go"}}},
		},
		{
			name:      "several rejected keys are reported in key order with sorted values",
			requested: requested("b.key", "a.key", "team"),
			existing: []entities.EntityTagWithMetadata{
				tagMeta("b.key", readOnly("z"), readOnly("y")),
				tagMeta("team", editable("a")),
				tagMeta("a.key", readOnly("x")),
			},
			expected: []readOnlyTagKey{
				{Key: "a.key", ReadOnlyValues: []string{"x"}},
				{Key: "b.key", ReadOnlyValues: []string{"y", "z"}},
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, findReadOnlyTagKeys(tc.requested, tc.existing))
		})
	}
}

func TestReadOnlyTagKeysError(t *testing.T) {
	t.Parallel()

	err := readOnlyTagKeysError("entity-guid-1", []readOnlyTagKey{
		{Key: "aag.app", ReadOnlyValues: []string{"orig"}},
		{Key: "period", ReadOnlyValues: []string{"1440", "720"}},
	})

	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, `"aag.app" (read-only value(s): "orig")`)
	assert.Contains(t, msg, `"period" (read-only value(s): "1440", "720")`)
	assert.Contains(t, msg, "entity-guid-1")
	assert.Contains(t, msg, "Use a different tag key")
	// keys reserved by New Relic are reported through this same error, and the acceptance tests match on this word
	assert.Contains(t, msg, "reserved")
}

// newMockNerdGraphClient serves the given JSON body for every request and records the request bodies.
func newMockNerdGraphClient(t *testing.T, responseBody string) (*nr.NewRelic, *[][]byte) {
	t.Helper()

	var requestBodies [][]byte

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		requestBodies = append(requestBodies, body)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, err = w.Write([]byte(responseBody))
		require.NoError(t, err)
	}))
	t.Cleanup(ts.Close)

	client, err := nr.New(
		nr.ConfigPersonalAPIKey("test-api-key"),
		nr.ConfigNerdGraphBaseURL(ts.URL),
	)
	require.NoError(t, err)

	return client, &requestBodies
}

const mixedKeyResponse = `{"data":{"actor":{"entity":{"tagsWithMetadata":[
	{"key":"aag.app","values":[{"mutable":false,"value":"orig"},{"mutable":true,"value":"added"}]},
	{"key":"team","values":[{"mutable":true,"value":"a"}]}
]}}}}`

func TestGetEntityReadOnlyTagKeys_ReadsTagMetadataForTheEntity(t *testing.T) {
	t.Parallel()

	client, bodies := newMockNerdGraphClient(t, mixedKeyResponse)

	keys, err := getEntityReadOnlyTagKeys(context.Background(), client, "guid-123", requested("aag.app", "team"))

	require.NoError(t, err)
	assert.Equal(t, []readOnlyTagKey{{Key: "aag.app", ReadOnlyValues: []string{"orig"}}}, keys)

	require.Len(t, *bodies, 1)
	var sent struct {
		Query     string                 `json:"query"`
		Variables map[string]interface{} `json:"variables"`
	}
	require.NoError(t, json.Unmarshal((*bodies)[0], &sent))
	assert.Contains(t, sent.Query, "tagsWithMetadata")
	assert.Equal(t, "guid-123", sent.Variables["guid"])
}

func TestGetEntityReadOnlyTagKeys_UnknownEntityIsLeftToTheTaggingMutation(t *testing.T) {
	t.Parallel()

	client, _ := newMockNerdGraphClient(t, `{"data":{"actor":{"entity":null}}}`)

	keys, err := getEntityReadOnlyTagKeys(context.Background(), client, "missing", requested("team"))

	require.NoError(t, err)
	assert.Empty(t, keys)
}

func TestEnsureEntityTagsAreEditable(t *testing.T) {
	t.Parallel()

	t.Run("rejects a key that holds a read-only value", func(t *testing.T) {
		t.Parallel()
		client, _ := newMockNerdGraphClient(t, mixedKeyResponse)

		diags := ensureEntityTagsAreEditable(context.Background(), client, "guid-123", requested("aag.app"))

		require.True(t, diags.HasError())
		assert.Contains(t, diags[0].Summary, `"aag.app" (read-only value(s): "orig")`)
	})

	t.Run("allows keys that are editable or new", func(t *testing.T) {
		t.Parallel()
		client, _ := newMockNerdGraphClient(t, mixedKeyResponse)

		assert.False(t, ensureEntityTagsAreEditable(context.Background(), client, "guid-123", requested("team", "brand.new")).HasError())
	})

	t.Run("fails closed when the lookup itself fails", func(t *testing.T) {
		t.Parallel()
		client, _ := newMockNerdGraphClient(t, `{"errors":[{"message":"boom"}]}`)

		diags := ensureEntityTagsAreEditable(context.Background(), client, "guid-123", requested("team"))

		require.True(t, diags.HasError())
		assert.Contains(t, diags[0].Summary, "could not check whether the tags of entity guid-123 can be modified")
	})
}
