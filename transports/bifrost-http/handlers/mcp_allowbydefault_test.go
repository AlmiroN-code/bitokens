package handlers

import (
	"encoding/json"
	"testing"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMCPClientRequestReadsAllowByDefaultUnderBothKeys pins the create request's compatibility rule:
// allow_by_default decides when present, allow_on_all_virtual_keys is read in its absence, and the
// alias decode leaves the rest of the request intact.
func TestMCPClientRequestReadsAllowByDefaultUnderBothKeys(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"current key only", `{"name":"demo","allow_by_default":true}`, true},
		{"earlier key only", `{"name":"demo","allow_on_all_virtual_keys":true}`, true},
		{"both sent, current wins", `{"name":"demo","allow_by_default":false,"allow_on_all_virtual_keys":true}`, false},
		{"neither sent", `{"name":"demo"}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req MCPClientRequest
			require.NoError(t, json.Unmarshal([]byte(tc.raw), &req))
			assert.Equal(t, tc.want, req.AllowByDefault)
			assert.Equal(t, "demo", req.Name, "fields outside the alias must still decode")
		})
	}

	t.Run("fields of the outer request still decode", func(t *testing.T) {
		var req MCPClientRequest
		require.NoError(t, json.Unmarshal([]byte(`{"name":"demo","client_id":"c1","allow_on_all_virtual_keys":true,"user_headers":{"x-team":"a"}}`), &req))
		assert.True(t, req.AllowByDefault)
		assert.Equal(t, "c1", req.ClientID)
		assert.Equal(t, map[string]string{"x-team": "a"}, req.UserHeaders)
	})
}

// TestMCPClientUpdateRequestResolvedAllowByDefault pins PATCH semantics for the flag under both wire
// names: untouched when neither is sent, the current name deciding when both are.
func TestMCPClientUpdateRequestResolvedAllowByDefault(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		existing bool
		want     bool
	}{
		{"neither sent keeps existing true", `{"name":"demo"}`, true, true},
		{"neither sent keeps existing false", `{"name":"demo"}`, false, false},
		{"current key only", `{"allow_by_default":false}`, true, false},
		{"earlier key only", `{"allow_on_all_virtual_keys":true}`, false, true},
		{"both sent, current wins", `{"allow_by_default":true,"allow_on_all_virtual_keys":false}`, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req MCPClientUpdateRequest
			require.NoError(t, json.Unmarshal([]byte(tc.raw), &req))
			assert.Equal(t, tc.want, req.resolvedAllowByDefault(tc.existing))
		})
	}
}

// TestMCPClientRequestReadsServerTypeOnSlug pins the create request's server_type_on_slug decode: the wire
// value lands on the embedded table, absent and "inherit" inherit, and an unknown value refuses the request.
func TestMCPClientRequestReadsServerTypeOnSlug(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want schemas.MCPServerTypeOnSlug
	}{
		{"absent inherits", `{"name":"demo"}`, schemas.MCPServerTypeOnSlugInherit},
		{"inherit", `{"name":"demo","server_type_on_slug":"inherit"}`, schemas.MCPServerTypeOnSlugInherit},
		{"enabled", `{"name":"demo","server_type_on_slug":"enabled"}`, schemas.MCPServerTypeOnSlugEnabled},
		{"disabled", `{"name":"demo","is_code_mode_client":true,"server_type_on_slug":"disabled"}`, schemas.MCPServerTypeOnSlugDisabled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req MCPClientRequest
			require.NoError(t, json.Unmarshal([]byte(tc.raw), &req))
			assert.Equal(t, tc.want, req.ServerTypeOnSlug)
			assert.Equal(t, "demo", req.Name)
		})
	}

	var req MCPClientRequest
	assert.Error(t, json.Unmarshal([]byte(`{"name":"demo","server_type_on_slug":"on"}`), &req))
}

// TestMCPClientUpdateRequestReadsServerTypeOnSlug pins PATCH semantics: omitted leaves the field unset,
// "inherit" clears an override, and an unknown value is refused with a message naming the field.
func TestMCPClientUpdateRequestReadsServerTypeOnSlug(t *testing.T) {
	inherit, enabled, disabled := schemas.MCPServerTypeOnSlugInherit, schemas.MCPServerTypeOnSlugEnabled, schemas.MCPServerTypeOnSlugDisabled
	cases := []struct {
		name string
		raw  string
		want *schemas.MCPServerTypeOnSlug
	}{
		{"omitted keeps the stored value", `{}`, nil},
		{"null keeps the stored value", `{"server_type_on_slug":null}`, nil},
		{"inherit clears an override", `{"server_type_on_slug":"inherit"}`, &inherit},
		{"enabled sets", `{"server_type_on_slug":"enabled"}`, &enabled},
		{"disabled sets", `{"server_type_on_slug":"disabled"}`, &disabled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req MCPClientUpdateRequest
			require.NoError(t, json.Unmarshal([]byte(tc.raw), &req))
			assert.Equal(t, tc.want, req.ServerTypeOnSlug)
		})
	}

	for _, raw := range []string{`{"server_type_on_slug":"true"}`, `{"last_user_credential":"on"}`} {
		var req MCPClientUpdateRequest
		err := json.Unmarshal([]byte(raw), &req)
		require.Error(t, err, raw)
		var settingErr *schemas.MCPInvalidSettingError
		require.ErrorAs(t, err, &settingErr, raw)
		assert.Contains(t, settingErr.Error(), `must be one of "inherit", "enabled", "disabled"`, raw)
	}
}
