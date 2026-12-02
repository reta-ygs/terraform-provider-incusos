package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osapi "github.com/lxc/incus-os/incus-osd/api"

	"github.com/reta-ygs/terraform-provider-incusos/internal/client"
)

var (
	_ resource.Resource                   = (*applicationResource)(nil)
	_ resource.ResourceWithImportState    = (*applicationResource)(nil)
	_ resource.ResourceWithValidateConfig = (*applicationResource)(nil)
)

const (
	defaultApplicationPollInterval = 500 * time.Millisecond
	defaultApplicationPollTimeout  = 30 * time.Second
)

type applicationResource struct {
	client       *client.Client
	pollInterval time.Duration
	pollTimeout  time.Duration
}

type applicationModel struct {
	ID                 types.String                 `tfsdk:"id"`
	Name               types.String                 `tfsdk:"name"`
	PinCurrentVersions types.Bool                   `tfsdk:"pin_current_versions"`
	Incus              *applicationIncusConfigModel `tfsdk:"incus"`
	IsPrimary          types.Bool                   `tfsdk:"is_primary"`
	Initialized        types.Bool                   `tfsdk:"initialized"`
	FriendlyVersion    types.String                 `tfsdk:"friendly_version"`
	Version            types.String                 `tfsdk:"version"`
	AvailableVersions  types.List                   `tfsdk:"available_versions"`
}

type applicationIncusConfigModel struct {
	Logging *applicationIncusLoggingModel `tfsdk:"logging"`
	LXCFS   *applicationIncusLXCFSModel   `tfsdk:"lxcfs"`
}

type applicationIncusLoggingModel struct {
	Debug   types.Bool `tfsdk:"debug"`
	Verbose types.Bool `tfsdk:"verbose"`
}

type applicationIncusLXCFSModel struct {
	CPUShares   types.Bool `tfsdk:"cpu_shares"`
	LoadAverage types.Bool `tfsdk:"load_average"`
}

func isIncusApplication(name string) bool {
	return name == "incus" || strings.HasPrefix(name, "incus-")
}

func validateIncusConfig(name string, hasIncus bool, diags *diag.Diagnostics) {
	if hasIncus && !isIncusApplication(name) {
		diags.AddAttributeError(
			path.Root("incus"),
			"Invalid Incus application configuration",
			fmt.Sprintf("The `incus` attribute can only be set when `name` is `incus` or an `incus-*` edition, got %q.", name),
		)
	}
}

func NewApplicationResource() resource.Resource {
	return &applicationResource{}
}

func (r *applicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (r *applicationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an IncusOS application (`/1.0/applications/{name}`), such as `gpu-support`, `debug`, `incus`, `migration-manager`, or `operations-center`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Application name (e.g., `gpu-support`, `debug`, `incus`).",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"pin_current_versions": schema.BoolAttribute{
				MarkdownDescription: "When true, prevent newer versions of this application from being downloaded.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"incus": schema.SingleNestedAttribute{
				MarkdownDescription: "Incus-specific application configuration (only valid when `name` is `incus` or an `incus-*` edition such as `incus-lts-7.0`). Changing these options restarts the Incus daemon.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"logging": schema.SingleNestedAttribute{
						MarkdownDescription: "Incus daemon logging options.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"debug": schema.BoolAttribute{
								MarkdownDescription: "Log debug messages in addition to informational messages.",
								Optional:            true,
							},
							"verbose": schema.BoolAttribute{
								MarkdownDescription: "Log informational messages rather than only warnings and errors.",
								Optional:            true,
							},
						},
					},
					"lxcfs": schema.SingleNestedAttribute{
						MarkdownDescription: "LXCFS behavior options for containers.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"cpu_shares": schema.BoolAttribute{
								MarkdownDescription: "Take container CPU allowance into account when reporting available CPUs.",
								Optional:            true,
							},
							"load_average": schema.BoolAttribute{
								MarkdownDescription: "Report a per-container load average rather than the host load average.",
								Optional:            true,
							},
						},
					},
				},
			},
			"is_primary": schema.BoolAttribute{
				MarkdownDescription: "Whether this is the primary application on the IncusOS host.",
				Computed:            true,
			},
			"initialized": schema.BoolAttribute{
				MarkdownDescription: "Whether the application has been initialized.",
				Computed:            true,
			},
			"friendly_version": schema.StringAttribute{
				MarkdownDescription: "Human-readable application version string.",
				Computed:            true,
			},
			"version": schema.StringAttribute{
				MarkdownDescription: "Installed application version identifier.",
				Computed:            true,
			},
			"available_versions": schema.ListAttribute{
				MarkdownDescription: "List of locally available versions for this application.",
				ElementType:         types.StringType,
				Computed:            true,
			},
		},
	}
}

func (r *applicationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var name types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("name"), &name)...)
	var incus types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("incus"), &incus)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if name.IsNull() || name.IsUnknown() || incus.IsNull() || incus.IsUnknown() {
		return
	}

	validateIncusConfig(name.ValueString(), true, &resp.Diagnostics)
}

func (r *applicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (r *applicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan applicationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	validateIncusConfig(name, plan.Incus != nil, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	adoptedPrimary := false
	if err := r.client.InstallApplication(ctx, name); err != nil {
		if !client.IsConflict(err) {
			resp.Diagnostics.AddError("Failed to install application", err.Error())

			return
		}

		// Primary applications (such as `incus`) are pre-installed on IncusOS and cannot be
		// re-installed via POST /1.0/applications; adopt them so Terraform can manage their config.
		existing, getErr := r.client.GetApplication(ctx, name)
		if getErr != nil || !existing.State.IsPrimary {
			resp.Diagnostics.AddError("Failed to install application", err.Error())

			return
		}

		adoptedPrimary = true
	}

	if isIncusApplication(name) {
		desired := plan.toIncusAPI()
		needsUpdate := plan.PinCurrentVersions.ValueBool() || plan.Incus != nil
		if adoptedPrimary {
			existingIncus, getErr := r.client.GetApplicationIncus(ctx, name)
			if getErr != nil {
				resp.Diagnostics.AddError("Failed to read application", getErr.Error())

				return
			}
			needsUpdate = existingIncus.Config != desired.Config
		}

		if needsUpdate {
			if err := r.client.UpdateApplicationIncus(ctx, name, desired); err != nil {
				resp.Diagnostics.AddError("Failed to configure application", err.Error())

				return
			}
			if err := r.waitForIncusConfig(ctx, name, desired.Config); err != nil {
				resp.Diagnostics.AddError("Failed to confirm application configuration", err.Error())

				return
			}
		}
	} else {
		desired := plan.toAPI()
		needsUpdate := plan.PinCurrentVersions.ValueBool()
		if adoptedPrimary {
			existing, getErr := r.client.GetApplication(ctx, name)
			if getErr != nil {
				resp.Diagnostics.AddError("Failed to read application", getErr.Error())

				return
			}
			needsUpdate = existing.Config != desired.Config
		}

		if needsUpdate {
			if err := r.client.UpdateApplication(ctx, name, desired); err != nil {
				resp.Diagnostics.AddError("Failed to configure application", err.Error())

				return
			}
			if adoptedPrimary {
				if err := r.waitForApplicationConfig(ctx, name, desired.Config); err != nil {
					resp.Diagnostics.AddError("Failed to confirm application configuration", err.Error())

					return
				}
			}
		}
	}

	r.readIntoModel(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *applicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state applicationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if state.Name.IsNull() || state.Name.ValueString() == "" {
		state.Name = state.ID
	}

	found := r.readIntoModel(ctx, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)

		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *applicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan applicationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	var state applicationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	validateIncusConfig(name, plan.Incus != nil, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if isIncusApplication(name) {
		desired := plan.toIncusAPI()
		if err := r.client.UpdateApplicationIncus(ctx, name, desired); err != nil {
			resp.Diagnostics.AddError("Failed to update application", err.Error())

			return
		}
		if err := r.waitForIncusConfig(ctx, name, desired.Config); err != nil {
			resp.Diagnostics.AddError("Failed to confirm application configuration", err.Error())

			return
		}
	} else {
		desired := plan.toAPI()
		if err := r.client.UpdateApplication(ctx, name, desired); err != nil {
			resp.Diagnostics.AddError("Failed to update application", err.Error())

			return
		}
		if state.IsPrimary.ValueBool() {
			if err := r.waitForApplicationConfig(ctx, name, desired.Config); err != nil {
				resp.Diagnostics.AddError("Failed to confirm application configuration", err.Error())

				return
			}
		}
	}

	r.readIntoModel(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *applicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state applicationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Primary applications (such as `incus`) cannot be uninstalled from IncusOS;
	// destroying the Terraform resource simply stops managing it in state.
	if state.IsPrimary.ValueBool() {
		return
	}

	if err := r.client.RemoveApplication(ctx, state.Name.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to remove application", err.Error())
	}
}

func (r *applicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}

func (m *applicationModel) toAPI() osapi.Application {
	return osapi.Application{
		Config: osapi.ApplicationConfig{
			PinCurrentVersions: m.PinCurrentVersions.ValueBool(),
		},
	}
}

func (m *applicationModel) toIncusAPI() osapi.ApplicationIncus {
	out := osapi.ApplicationIncus{
		Config: osapi.ApplicationIncusConfig{
			ApplicationConfig: osapi.ApplicationConfig{
				PinCurrentVersions: m.PinCurrentVersions.ValueBool(),
			},
		},
	}

	if m.Incus != nil {
		if m.Incus.Logging != nil {
			out.Config.Logging = osapi.ApplicationIncusConfigLogging{
				Debug:   m.Incus.Logging.Debug.ValueBool(),
				Verbose: m.Incus.Logging.Verbose.ValueBool(),
			}
		}

		if m.Incus.LXCFS != nil {
			out.Config.LXCFS = osapi.ApplicationIncusConfigLXCFS{
				CPUShares:   m.Incus.LXCFS.CPUShares.ValueBool(),
				LoadAverage: m.Incus.LXCFS.LoadAverage.ValueBool(),
			}
		}
	}

	return out
}

func (r *applicationResource) readIntoModel(ctx context.Context, model *applicationModel, diags *diag.Diagnostics) bool {
	name := model.Name.ValueString()
	if isIncusApplication(name) {
		res, err := r.client.GetApplicationIncus(ctx, name)
		if err != nil {
			if client.IsNotFound(err) {
				return false
			}

			diags.AddError("Failed to read application", err.Error())

			return false
		}

		prevIncus := model.Incus
		var prevLogging *applicationIncusLoggingModel
		var prevLXCFS *applicationIncusLXCFSModel
		if prevIncus != nil {
			prevLogging = prevIncus.Logging
			prevLXCFS = prevIncus.LXCFS
		}

		var logging *applicationIncusLoggingModel
		if res.Config.Logging.Debug || res.Config.Logging.Verbose || prevLogging != nil {
			logging = &applicationIncusLoggingModel{
				Debug:   boolValueOrNull(res.Config.Logging.Debug, prevLogging == nil || prevLogging.Debug.IsNull()),
				Verbose: boolValueOrNull(res.Config.Logging.Verbose, prevLogging == nil || prevLogging.Verbose.IsNull()),
			}
		}

		var lxcfs *applicationIncusLXCFSModel
		if res.Config.LXCFS.CPUShares || res.Config.LXCFS.LoadAverage || prevLXCFS != nil {
			lxcfs = &applicationIncusLXCFSModel{
				CPUShares:   boolValueOrNull(res.Config.LXCFS.CPUShares, prevLXCFS == nil || prevLXCFS.CPUShares.IsNull()),
				LoadAverage: boolValueOrNull(res.Config.LXCFS.LoadAverage, prevLXCFS == nil || prevLXCFS.LoadAverage.IsNull()),
			}
		}

		if logging != nil || lxcfs != nil || prevIncus != nil {
			model.Incus = &applicationIncusConfigModel{
				Logging: logging,
				LXCFS:   lxcfs,
			}
		} else {
			model.Incus = nil
		}

		model.ID = model.Name
		model.PinCurrentVersions = types.BoolValue(res.Config.PinCurrentVersions)
		model.IsPrimary = types.BoolValue(res.State.IsPrimary)
		model.Initialized = types.BoolValue(res.State.Initialized)
		model.FriendlyVersion = types.StringValue(res.State.FriendlyVersion)
		model.Version = types.StringValue(res.State.Version)
		model.AvailableVersions = stringSliceToList(ctx, res.State.AvailableVersions, false, diags)

		return true
	}

	res, err := r.client.GetApplication(ctx, name)
	if err != nil {
		if client.IsNotFound(err) {
			return false
		}

		diags.AddError("Failed to read application", err.Error())

		return false
	}

	model.ID = model.Name
	model.PinCurrentVersions = types.BoolValue(res.Config.PinCurrentVersions)
	model.Incus = nil
	model.IsPrimary = types.BoolValue(res.State.IsPrimary)
	model.Initialized = types.BoolValue(res.State.Initialized)
	model.FriendlyVersion = types.StringValue(res.State.FriendlyVersion)
	model.Version = types.StringValue(res.State.Version)
	model.AvailableVersions = stringSliceToList(ctx, res.State.AvailableVersions, false, diags)

	return true
}

func (r *applicationResource) getPollInterval() time.Duration {
	if r.pollInterval > 0 {
		return r.pollInterval
	}

	return defaultApplicationPollInterval
}

func (r *applicationResource) getPollTimeout() time.Duration {
	if r.pollTimeout > 0 {
		return r.pollTimeout
	}

	return defaultApplicationPollTimeout
}

// waitForIncusConfig polls GET /1.0/applications/{name} until the server reports the
// submitted configuration. IncusOS applies PUT updates for primary applications
// asynchronously after a 1-second delay and restarts the daemon, so an immediate GET
// can return stale state or a transient error.
func (r *applicationResource) waitForIncusConfig(ctx context.Context, name string, desired osapi.ApplicationIncusConfig) error {
	return r.waitForConfig(ctx, name, func(ctx context.Context) (bool, error) {
		res, err := r.client.GetApplicationIncus(ctx, name)
		if err != nil {
			return false, err
		}

		return res.Config == desired, nil
	})
}

func (r *applicationResource) waitForApplicationConfig(ctx context.Context, name string, desired osapi.ApplicationConfig) error {
	return r.waitForConfig(ctx, name, func(ctx context.Context) (bool, error) {
		res, err := r.client.GetApplication(ctx, name)
		if err != nil {
			return false, err
		}

		return res.Config == desired, nil
	})
}

func (r *applicationResource) waitForConfig(ctx context.Context, name string, check func(context.Context) (bool, error)) error {
	deadline := time.Now().Add(r.getPollTimeout())
	interval := r.getPollInterval()

	var lastErr error
	for {
		matched, err := check(ctx)
		switch {
		case err == nil:
			if matched {
				return nil
			}
			lastErr = nil
		case client.IsNotFound(err) || ctx.Err() != nil:
			return err
		default:
			lastErr = err
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			if lastErr != nil {
				return fmt.Errorf("timed out waiting for %q configuration to be applied (last error: %w)", name, lastErr)
			}

			return fmt.Errorf("timed out waiting for %q configuration to be applied", name)
		}

		timer := time.NewTimer(min(interval, remaining))
		select {
		case <-ctx.Done():
			timer.Stop()

			return ctx.Err()
		case <-timer.C:
		}
	}
}
