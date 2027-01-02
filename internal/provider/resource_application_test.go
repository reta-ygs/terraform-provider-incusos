package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	osapi "github.com/lxc/incus-os/incus-osd/api"

	"github.com/reta-ygs/terraform-provider-incusos/internal/client"
)

func applicationTestSchema(t *testing.T) (resource.SchemaResponse, tftypes.Object) {
	t.Helper()

	r := NewApplicationResource()
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}

	objType, ok := schemaResp.Schema.Type().TerraformType(context.Background()).(tftypes.Object)
	if !ok {
		t.Fatalf("expected schema type to be tftypes.Object")
	}

	return schemaResp, objType
}

func baseApplicationRawValues(objType tftypes.Object, nameVal, incusVal tftypes.Value) tftypes.Value {
	return tftypes.NewValue(objType, map[string]tftypes.Value{
		"id":                   tftypes.NewValue(tftypes.String, nil),
		"name":                 nameVal,
		"pin_current_versions": tftypes.NewValue(tftypes.Bool, false),
		"incus":                incusVal,
		"is_primary":           tftypes.NewValue(tftypes.Bool, nil),
		"initialized":          tftypes.NewValue(tftypes.Bool, nil),
		"friendly_version":     tftypes.NewValue(tftypes.String, nil),
		"version":              tftypes.NewValue(tftypes.String, nil),
		"available_versions":   tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil),
	})
}

func TestApplicationValidateConfigUnknownNestedObjects(t *testing.T) {
	t.Parallel()

	schemaResp, objType := applicationTestSchema(t)
	incusType := objType.AttributeTypes["incus"].(tftypes.Object)
	loggingType := incusType.AttributeTypes["logging"].(tftypes.Object)
	lxcfsType := incusType.AttributeTypes["lxcfs"].(tftypes.Object)

	tests := []struct {
		name      string
		appName   tftypes.Value
		incus     tftypes.Value
		wantError bool
	}{
		{
			name:      "unknown incus object on incus app defers without error",
			appName:   tftypes.NewValue(tftypes.String, "incus"),
			incus:     tftypes.NewValue(incusType, tftypes.UnknownValue),
			wantError: false,
		},
		{
			name:      "unknown incus object on non-incus app defers without error",
			appName:   tftypes.NewValue(tftypes.String, "gpu-support"),
			incus:     tftypes.NewValue(incusType, tftypes.UnknownValue),
			wantError: false,
		},
		{
			name:    "unknown logging nested object on incus app passes",
			appName: tftypes.NewValue(tftypes.String, "incus"),
			incus: tftypes.NewValue(incusType, map[string]tftypes.Value{
				"logging": tftypes.NewValue(loggingType, tftypes.UnknownValue),
				"lxcfs":   tftypes.NewValue(lxcfsType, nil),
			}),
			wantError: false,
		},
		{
			name:    "unknown lxcfs nested object on incus app passes",
			appName: tftypes.NewValue(tftypes.String, "incus-lts-7.0"),
			incus: tftypes.NewValue(incusType, map[string]tftypes.Value{
				"logging": tftypes.NewValue(loggingType, nil),
				"lxcfs":   tftypes.NewValue(lxcfsType, tftypes.UnknownValue),
			}),
			wantError: false,
		},
		{
			name:    "known incus object with unknown logging on non-incus app rejects",
			appName: tftypes.NewValue(tftypes.String, "gpu-support"),
			incus: tftypes.NewValue(incusType, map[string]tftypes.Value{
				"logging": tftypes.NewValue(loggingType, tftypes.UnknownValue),
				"lxcfs":   tftypes.NewValue(lxcfsType, nil),
			}),
			wantError: true,
		},
		{
			name:    "known incus object on incus-ceph auxiliary app rejects",
			appName: tftypes.NewValue(tftypes.String, "incus-ceph"),
			incus: tftypes.NewValue(incusType, map[string]tftypes.Value{
				"logging": tftypes.NewValue(loggingType, map[string]tftypes.Value{
					"debug":   tftypes.NewValue(tftypes.Bool, true),
					"verbose": tftypes.NewValue(tftypes.Bool, nil),
				}),
				"lxcfs": tftypes.NewValue(lxcfsType, nil),
			}),
			wantError: true,
		},
		{
			name:    "known incus object on incus-linstor auxiliary app rejects",
			appName: tftypes.NewValue(tftypes.String, "incus-linstor"),
			incus: tftypes.NewValue(incusType, map[string]tftypes.Value{
				"logging": tftypes.NewValue(loggingType, map[string]tftypes.Value{
					"debug":   tftypes.NewValue(tftypes.Bool, true),
					"verbose": tftypes.NewValue(tftypes.Bool, nil),
				}),
				"lxcfs": tftypes.NewValue(lxcfsType, nil),
			}),
			wantError: true,
		},
		{
			name:    "unknown name with known incus object defers without error",
			appName: tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			incus: tftypes.NewValue(incusType, map[string]tftypes.Value{
				"logging": tftypes.NewValue(loggingType, map[string]tftypes.Value{
					"debug":   tftypes.NewValue(tftypes.Bool, true),
					"verbose": tftypes.NewValue(tftypes.Bool, nil),
				}),
				"lxcfs": tftypes.NewValue(lxcfsType, nil),
			}),
			wantError: false,
		},
	}

	r := &applicationResource{}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			raw := baseApplicationRawValues(objType, tc.appName, tc.incus)
			req := resource.ValidateConfigRequest{
				Config: tfsdk.Config{
					Raw:    raw,
					Schema: schemaResp.Schema,
				},
			}
			var resp resource.ValidateConfigResponse
			r.ValidateConfig(context.Background(), req, &resp)

			if tc.wantError && !resp.Diagnostics.HasError() {
				t.Fatalf("expected validation error, got none")
			}
			if !tc.wantError && resp.Diagnostics.HasError() {
				t.Fatalf("unexpected validation error: %v", resp.Diagnostics)
			}
		})
	}
}

func TestApplicationCreateAndUpdateRejectIncusForNonIncusName(t *testing.T) {
	t.Parallel()

	schemaResp, objType := applicationTestSchema(t)
	incusType := objType.AttributeTypes["incus"].(tftypes.Object)
	loggingType := incusType.AttributeTypes["logging"].(tftypes.Object)
	lxcfsType := incusType.AttributeTypes["lxcfs"].(tftypes.Object)

	var apiCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apiCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	c, err := client.New(client.Config{Address: srv.URL, AllowInsecureHTTPForTesting: true})
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}

	r := &applicationResource{client: c}
	planRaw := baseApplicationRawValues(
		objType,
		tftypes.NewValue(tftypes.String, "debug"),
		tftypes.NewValue(incusType, map[string]tftypes.Value{
			"logging": tftypes.NewValue(loggingType, map[string]tftypes.Value{
				"debug":   tftypes.NewValue(tftypes.Bool, true),
				"verbose": tftypes.NewValue(tftypes.Bool, nil),
			}),
			"lxcfs": tftypes.NewValue(lxcfsType, nil),
		}),
	)

	var createResp resource.CreateResponse
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Raw: planRaw, Schema: schemaResp.Schema},
	}, &createResp)
	if !createResp.Diagnostics.HasError() {
		t.Fatalf("expected Create to reject incus block for non-Incus application")
	}
	if apiCalls.Load() != 0 {
		t.Fatalf("expected 0 API calls when Create rejects invalid incus block, got %d", apiCalls.Load())
	}

	stateRaw := baseApplicationRawValues(
		objType,
		tftypes.NewValue(tftypes.String, "debug"),
		tftypes.NewValue(incusType, nil),
	)
	var updateResp resource.UpdateResponse
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  tfsdk.Plan{Raw: planRaw, Schema: schemaResp.Schema},
		State: tfsdk.State{Raw: stateRaw, Schema: schemaResp.Schema},
	}, &updateResp)
	if !updateResp.Diagnostics.HasError() {
		t.Fatalf("expected Update to reject incus block for non-Incus application")
	}
	if apiCalls.Load() != 0 {
		t.Fatalf("expected 0 API calls when Update rejects invalid incus block, got %d", apiCalls.Load())
	}
}

func TestApplicationWaitForIncusConfig(t *testing.T) {
	t.Parallel()

	desired := osapi.ApplicationIncusConfig{
		Logging: osapi.ApplicationIncusConfigLogging{
			Verbose: true,
		},
	}

	t.Run("converges after stale reads and transient error", func(t *testing.T) {
		t.Parallel()

		var getCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || strings.TrimPrefix(r.URL.Path, "/os") != "/1.0/applications/incus" {
				http.NotFound(w, r)
				return
			}

			n := getCalls.Add(1)
			if n == 2 {
				// Simulate transient error during daemon restart.
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}

			app := osapi.ApplicationIncus{}
			app.State.IsPrimary = true
			if n >= 3 {
				app.Config = desired
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type":        "sync",
				"status":      "Success",
				"status_code": 200,
				"metadata":    app,
			})
		}))
		t.Cleanup(srv.Close)

		c, err := client.New(client.Config{Address: srv.URL, AllowInsecureHTTPForTesting: true})
		if err != nil {
			t.Fatalf("client.New: %v", err)
		}

		r := &applicationResource{
			client:       c,
			pollInterval: 10 * time.Millisecond,
			pollTimeout:  500 * time.Millisecond,
		}

		if err := r.waitForIncusConfig(context.Background(), "incus", desired); err != nil {
			t.Fatalf("expected convergence, got error: %v", err)
		}
		if got := getCalls.Load(); got != 3 {
			t.Fatalf("expected 3 GET attempts before convergence, got %d", got)
		}
	})

	t.Run("times out when config never converges", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			app := osapi.ApplicationIncus{}
			app.State.IsPrimary = true

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type":        "sync",
				"status":      "Success",
				"status_code": 200,
				"metadata":    app,
			})
		}))
		t.Cleanup(srv.Close)

		c, err := client.New(client.Config{Address: srv.URL, AllowInsecureHTTPForTesting: true})
		if err != nil {
			t.Fatalf("client.New: %v", err)
		}

		r := &applicationResource{
			client:       c,
			pollInterval: 10 * time.Millisecond,
			pollTimeout:  50 * time.Millisecond,
		}

		err = r.waitForIncusConfig(context.Background(), "incus", desired)
		if err == nil {
			t.Fatalf("expected timeout error, got nil")
		}
		if !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("expected timeout error message, got: %v", err)
		}
	})
}
