package provider

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/lxc/incus/v7/shared/units"

	"github.com/reta-ygs/terraform-provider-incusos/internal/client"
)

type providerConfig struct {
	client                     *client.Client
	networkConfirmationTimeout time.Duration
}

func extractProviderConfig(providerData any, diags *diag.Diagnostics) *providerConfig {
	if providerData == nil {
		return nil
	}

	switch v := providerData.(type) {
	case *providerConfig:
		return v
	case *client.Client:
		return &providerConfig{
			client:                     v,
			networkConfirmationTimeout: defaultNetworkConfirmationTimeout,
		}
	default:
		diags.AddError(
			"Unexpected Provider Data Type",
			fmt.Sprintf("Expected *providerConfig, got: %T. Please report this issue to the provider developers.", providerData),
		)

		return nil
	}
}

func extractClient(providerData any, diags *diag.Diagnostics) *client.Client {
	cfg := extractProviderConfig(providerData, diags)
	if cfg == nil {
		return nil
	}

	return cfg.client
}

func listToStringSlice(ctx context.Context, list types.List, diags *diag.Diagnostics) []string {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}

	var out []string
	diags.Append(list.ElementsAs(ctx, &out, false)...)

	return out
}

func stringSliceToList(ctx context.Context, in []string, preserveNull bool, diags *diag.Diagnostics) types.List {
	if len(in) == 0 && preserveNull {
		return types.ListNull(types.StringType)
	}

	if in == nil {
		in = []string{}
	}

	list, d := types.ListValueFrom(ctx, types.StringType, in)
	diags.Append(d...)

	return list
}

func listToIntSlice(ctx context.Context, list types.List, diags *diag.Diagnostics) []int {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}

	var raw []int64
	diags.Append(list.ElementsAs(ctx, &raw, false)...)

	out := make([]int, len(raw))
	for i, v := range raw {
		out[i] = int(v)
	}

	return out
}

func intSliceToList(ctx context.Context, in []int, preserveNull bool, diags *diag.Diagnostics) types.List {
	if len(in) == 0 && preserveNull {
		return types.ListNull(types.Int64Type)
	}

	raw := make([]int64, len(in))
	for i, v := range in {
		raw[i] = int64(v)
	}

	list, d := types.ListValueFrom(ctx, types.Int64Type, raw)
	diags.Append(d...)

	return list
}

func mapToStringMap(ctx context.Context, m types.Map, diags *diag.Diagnostics) map[string]string {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}

	var out map[string]string
	diags.Append(m.ElementsAs(ctx, &out, false)...)

	return out
}

func stringMapToMap(ctx context.Context, in map[string]string, preserveNull bool, diags *diag.Diagnostics) types.Map {
	if len(in) == 0 && preserveNull {
		return types.MapNull(types.StringType)
	}

	if in == nil {
		in = map[string]string{}
	}

	m, d := types.MapValueFrom(ctx, types.StringType, in)
	diags.Append(d...)

	return m
}

func stringValueOrNull(s string, wasNull bool) types.String {
	if s == "" && wasNull {
		return types.StringNull()
	}

	return types.StringValue(s)
}

func intValueOrNull(v int, wasNull bool) types.Int64 {
	if v == 0 && wasNull {
		return types.Int64Null()
	}

	return types.Int64Value(int64(v))
}

func boolValueOrNull(v bool, wasNull bool) types.Bool {
	if !v && wasNull {
		return types.BoolNull()
	}

	return types.BoolValue(v)
}

type int64BetweenValidator struct {
	min int64
	max int64
}

func (v int64BetweenValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be between %d and %d", v.min, v.max)
}

func (v int64BetweenValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v int64BetweenValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	val := req.ConfigValue.ValueInt64()
	if val < v.min || val > v.max {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Attribute %s must be between %d and %d, got: %d", req.Path, v.min, v.max, val),
		)
	}
}

type stringOneOfValidator struct {
	allowed []string
}

func (v stringOneOfValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be one of: %s", strings.Join(v.allowed, ", "))
}

func (v stringOneOfValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringOneOfValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	val := req.ConfigValue.ValueString()
	if !slices.Contains(v.allowed, val) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Attribute %s must be one of [%s], got: %q", req.Path, strings.Join(v.allowed, ", "), val),
		)
	}
}

type int64AtLeastValidator struct {
	min int64
}

func (v int64AtLeastValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be at least %d", v.min)
}

func (v int64AtLeastValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v int64AtLeastValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	val := req.ConfigValue.ValueInt64()
	if val < v.min {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Attribute %s must be at least %d, got: %d", req.Path, v.min, val),
		)
	}
}

type stringUintBetweenValidator struct {
	min uint64
	max uint64
}

func (v stringUintBetweenValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be an integer between %d and %d", v.min, v.max)
}

func (v stringUintBetweenValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringUintBetweenValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	raw := req.ConfigValue.ValueString()
	val, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || val < v.min || val > v.max {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Attribute %s must be an integer between %d and %d, got: %q", req.Path, v.min, v.max, raw),
		)
	}
}

type stringCoalesceValidator struct{}

func (v stringCoalesceValidator) Description(_ context.Context) string {
	return `value must be a non-negative integer (microseconds) or "adaptive"`
}

func (v stringCoalesceValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringCoalesceValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	raw := req.ConfigValue.ValueString()
	if raw == "adaptive" {
		return
	}

	delay, err := strconv.Atoi(raw)
	if err != nil || delay < 0 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf(`Attribute %s must be a non-negative number of microseconds or "adaptive", got: %q`, req.Path, raw),
		)
	}
}

type stringPathPatternValidator struct{}

func (v stringPathPatternValidator) Description(_ context.Context) string {
	return "value must be a valid shell-style path pattern"
}

func (v stringPathPatternValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringPathPatternValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	raw := req.ConfigValue.ValueString()
	if _, err := path.Match(raw, ""); err != nil {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Pattern",
			fmt.Sprintf("Attribute %s has an invalid shell pattern %q: %s", req.Path, raw, err),
		)
	}
}

type stringWWNPrefixValidator struct{}

func (v stringWWNPrefixValidator) Description(_ context.Context) string {
	return `value must contain a non-empty WWN prefix after any leading "0x"`
}

func (v stringWWNPrefixValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringWWNPrefixValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	raw := req.ConfigValue.ValueString()
	if strings.TrimPrefix(raw, "0x") == "" {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid WWN Prefix",
			fmt.Sprintf(`Attribute %s must contain a non-empty WWN prefix after any leading "0x", got: %q`, req.Path, raw),
		)
	}
}

type stringNonEmptyValidator struct{}

func (v stringNonEmptyValidator) Description(_ context.Context) string {
	return "value must not be empty or whitespace"
}

func (v stringNonEmptyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringNonEmptyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Attribute %s must not be empty or whitespace", req.Path),
		)
	}
}

type stringByteSizeValidator struct{}

func (v stringByteSizeValidator) Description(_ context.Context) string {
	return `value must be a non-negative byte size string (e.g., "8GiB", "0") or empty`
}

func (v stringByteSizeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringByteSizeValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	raw := req.ConfigValue.ValueString()
	if raw == "" {
		return
	}

	size, err := units.ParseByteSizeString(raw)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Byte Size",
			fmt.Sprintf(`Attribute %s must be a non-negative byte size string (e.g., "8GiB", "0"), got %q: %s`, req.Path, raw, err),
		)

		return
	}

	if size < 0 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Byte Size",
			fmt.Sprintf(`Attribute %s must be a non-negative byte size string (e.g., "8GiB", "0"), got: %q`, req.Path, raw),
		)
	}
}
