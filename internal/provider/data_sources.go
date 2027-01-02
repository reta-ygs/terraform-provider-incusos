package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	osapi "github.com/lxc/incus-os/incus-osd/api"

	"github.com/reta-ygs/terraform-provider-incusos/internal/client"
)

// ==================== data.incusos_server ====================

var _ datasource.DataSource = (*serverDataSource)(nil)

type serverDataSource struct{ client *client.Client }

type serverDataSourceModel struct {
	ID                 types.String `tfsdk:"id"`
	Hostname           types.String `tfsdk:"hostname"`
	MachineID          types.String `tfsdk:"machine_id"`
	OSName             types.String `tfsdk:"os_name"`
	OSVersion          types.String `tfsdk:"os_version"`
	OSVersionAlternate types.String `tfsdk:"os_version_alternate"`
	OSVersionNext      types.String `tfsdk:"os_version_next"`
	SystemIsReady      types.Bool   `tfsdk:"system_is_ready"`
	Uptime             types.Int64  `tfsdk:"uptime"`
}

func NewServerDataSource() datasource.DataSource { return &serverDataSource{} }

func (d *serverDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server"
}

func (d *serverDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads basic IncusOS server environment information from `GET /1.0`.",
		Attributes: map[string]schema.Attribute{
			"id":                   schema.StringAttribute{Computed: true},
			"hostname":             schema.StringAttribute{Computed: true},
			"machine_id":           schema.StringAttribute{Computed: true},
			"os_name":              schema.StringAttribute{Computed: true},
			"os_version":           schema.StringAttribute{Computed: true},
			"os_version_alternate": schema.StringAttribute{Computed: true},
			"os_version_next":      schema.StringAttribute{Computed: true},
			"system_is_ready":      schema.BoolAttribute{Computed: true},
			"uptime":               schema.Int64Attribute{Computed: true},
		},
	}
}

func (d *serverDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *serverDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	info, err := d.client.GetServerInfo(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read IncusOS server info", err.Error())
		return
	}
	env := info.Environment
	state := serverDataSourceModel{
		ID:                 types.StringValue(env.MachineID),
		Hostname:           types.StringValue(env.Hostname),
		MachineID:          types.StringValue(env.MachineID),
		OSName:             types.StringValue(env.OSName),
		OSVersion:          types.StringValue(env.OSVersion),
		OSVersionAlternate: types.StringValue(env.OSVersionAlternate),
		OSVersionNext:      types.StringValue(env.OSVersionNext),
		SystemIsReady:      types.BoolValue(env.SystemIsReady),
		Uptime:             types.Int64Value(env.Uptime),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ==================== data.incusos_system_storage ====================

var _ datasource.DataSource = (*systemStorageDataSource)(nil)

type systemStorageDataSource struct{ client *client.Client }

type systemStorageDataSourceModel struct {
	ID                      types.String                   `tfsdk:"id"`
	ScrubSchedule           types.String                   `tfsdk:"scrub_schedule"`
	TrimSchedule            types.String                   `tfsdk:"trim_schedule"`
	DeviceRules             []systemStorageDeviceRuleModel `tfsdk:"device_rules"`
	RootPartitionSizeBytes  types.Int64                    `tfsdk:"root_partition_size_in_bytes"`
	RootPartitionAvailBytes types.Int64                    `tfsdk:"root_partition_available_in_bytes"`
	Drives                  []systemStorageDriveDataModel  `tfsdk:"drives"`
	PoolNames               types.List                     `tfsdk:"pool_names"`
}

type systemStorageDriveDataModel struct {
	ID              types.String                      `tfsdk:"id"`
	ModelFamily     types.String                      `tfsdk:"model_family"`
	ModelName       types.String                      `tfsdk:"model_name"`
	SerialNumber    types.String                      `tfsdk:"serial_number"`
	Bus             types.String                      `tfsdk:"bus"`
	CapacityInBytes types.Int64                       `tfsdk:"capacity_in_bytes"`
	Boot            types.Bool                        `tfsdk:"boot"`
	Multipath       types.Bool                        `tfsdk:"multipath"`
	Removable       types.Bool                        `tfsdk:"removable"`
	Remote          types.Bool                        `tfsdk:"remote"`
	Transport       types.String                      `tfsdk:"transport"`
	Queue           *systemStorageDriveQueueDataModel `tfsdk:"queue"`
	WWN             types.String                      `tfsdk:"wwn"`
	SMART           *systemStorageDriveSMARTDataModel `tfsdk:"smart"`
	MemberPool      types.String                      `tfsdk:"member_pool"`
	Encrypted       types.Bool                        `tfsdk:"encrypted"`
}

type systemStorageDriveQueueDataModel struct {
	Scheduler    types.String `tfsdk:"scheduler"`
	WriteCache   types.String `tfsdk:"write_cache"`
	FUA          types.Bool   `tfsdk:"fua"`
	Rotational   types.Bool   `tfsdk:"rotational"`
	RqAffinity   types.Int64  `tfsdk:"rq_affinity"`
	NrRequests   types.Int64  `tfsdk:"nr_requests"`
	MaxSectorsKB types.Int64  `tfsdk:"max_sectors_kb"`
	QueueDepth   types.Int64  `tfsdk:"queue_depth"`
}

type systemStorageDriveSMARTDataModel struct {
	Enabled            types.Bool   `tfsdk:"enabled"`
	Passed             types.Bool   `tfsdk:"passed"`
	Error              types.String `tfsdk:"error"`
	PowerOnHours       types.Int64  `tfsdk:"power_on_hours"`
	TemperatureCelsius types.Int64  `tfsdk:"temperature_celsius"`
	DataUnitsRead      types.Int64  `tfsdk:"data_units_read"`
	DataUnitsWritten   types.Int64  `tfsdk:"data_units_written"`
	AvailableSpare     types.Int64  `tfsdk:"available_spare"`
	PercentageUsed     types.Int64  `tfsdk:"percentage_used"`
	RawReadErrorRate   types.Int64  `tfsdk:"raw_read_error_rate"`
	SeekErrorRate      types.Int64  `tfsdk:"seek_error_rate"`
	ReallocatedSectors types.Int64  `tfsdk:"reallocated_sectors"`
	MediaErrors        types.Int64  `tfsdk:"media_errors"`
	CRCErrors          types.Int64  `tfsdk:"crc_errors"`
	UnsafeShutdowns    types.Int64  `tfsdk:"unsafe_shutdowns"`
}

func NewSystemStorageDataSource() datasource.DataSource { return &systemStorageDataSource{} }

func (d *systemStorageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_storage"
}

func (d *systemStorageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads IncusOS physical drives, root partition usage, and ZFS storage pools from `GET /1.0/system/storage`.",
		Attributes: map[string]schema.Attribute{
			"id":             schema.StringAttribute{Computed: true},
			"scrub_schedule": schema.StringAttribute{Computed: true},
			"trim_schedule":  schema.StringAttribute{Computed: true},
			"device_rules": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"match": schema.SingleNestedAttribute{
							Computed: true,
							Attributes: map[string]schema.Attribute{
								"transport":  schema.StringAttribute{Computed: true},
								"vendor":     schema.StringAttribute{Computed: true},
								"model":      schema.StringAttribute{Computed: true},
								"wwn_prefix": schema.StringAttribute{Computed: true},
							},
						},
						"scheduler":      schema.StringAttribute{Computed: true},
						"write_cache":    schema.StringAttribute{Computed: true},
						"nr_requests":    schema.Int64Attribute{Computed: true},
						"max_sectors_kb": schema.Int64Attribute{Computed: true},
						"queue_depth":    schema.Int64Attribute{Computed: true},
					},
				},
			},
			"root_partition_size_in_bytes":      schema.Int64Attribute{Computed: true},
			"root_partition_available_in_bytes": schema.Int64Attribute{Computed: true},
			"pool_names":                        schema.ListAttribute{ElementType: types.StringType, Computed: true},
			"drives": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                schema.StringAttribute{Computed: true},
						"model_family":      schema.StringAttribute{Computed: true},
						"model_name":        schema.StringAttribute{Computed: true},
						"serial_number":     schema.StringAttribute{Computed: true},
						"bus":               schema.StringAttribute{Computed: true},
						"capacity_in_bytes": schema.Int64Attribute{Computed: true},
						"boot":              schema.BoolAttribute{Computed: true},
						"multipath":         schema.BoolAttribute{Computed: true},
						"removable":         schema.BoolAttribute{Computed: true},
						"remote":            schema.BoolAttribute{Computed: true},
						"transport":         schema.StringAttribute{Computed: true},
						"queue": schema.SingleNestedAttribute{
							MarkdownDescription: "Request queue settings reported for the drive.",
							Computed:            true,
							Attributes: map[string]schema.Attribute{
								"scheduler":      schema.StringAttribute{Computed: true},
								"write_cache":    schema.StringAttribute{Computed: true},
								"fua":            schema.BoolAttribute{Computed: true},
								"rotational":     schema.BoolAttribute{Computed: true},
								"rq_affinity":    schema.Int64Attribute{Computed: true},
								"nr_requests":    schema.Int64Attribute{Computed: true},
								"max_sectors_kb": schema.Int64Attribute{Computed: true},
								"queue_depth":    schema.Int64Attribute{Computed: true},
							},
						},
						"wwn": schema.StringAttribute{Computed: true},
						"smart": schema.SingleNestedAttribute{
							MarkdownDescription: "SMART health information reported for the drive.",
							Computed:            true,
							Attributes: map[string]schema.Attribute{
								"enabled":             schema.BoolAttribute{Computed: true},
								"passed":              schema.BoolAttribute{Computed: true},
								"error":               schema.StringAttribute{Computed: true},
								"power_on_hours":      schema.Int64Attribute{Computed: true},
								"temperature_celsius": schema.Int64Attribute{Computed: true},
								"data_units_read":     schema.Int64Attribute{Computed: true},
								"data_units_written":  schema.Int64Attribute{Computed: true},
								"available_spare":     schema.Int64Attribute{Computed: true},
								"percentage_used":     schema.Int64Attribute{Computed: true},
								"raw_read_error_rate": schema.Int64Attribute{Computed: true},
								"seek_error_rate":     schema.Int64Attribute{Computed: true},
								"reallocated_sectors": schema.Int64Attribute{Computed: true},
								"media_errors":        schema.Int64Attribute{Computed: true},
								"crc_errors":          schema.Int64Attribute{Computed: true},
								"unsafe_shutdowns":    schema.Int64Attribute{Computed: true},
							},
						},
						"member_pool": schema.StringAttribute{Computed: true},
						"encrypted":   schema.BoolAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *systemStorageDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *systemStorageDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	res, err := d.client.GetSystemStorage(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read system storage", err.Error())
		return
	}

	drives := make([]systemStorageDriveDataModel, 0, len(res.State.Drives))
	for _, dr := range res.State.Drives {
		var queue *systemStorageDriveQueueDataModel
		if dr.Queue != nil {
			queue = &systemStorageDriveQueueDataModel{
				Scheduler:    types.StringValue(dr.Queue.Scheduler),
				WriteCache:   types.StringValue(dr.Queue.WriteCache),
				FUA:          types.BoolValue(dr.Queue.FUA),
				Rotational:   types.BoolValue(dr.Queue.Rotational),
				RqAffinity:   types.Int64Value(int64(dr.Queue.RqAffinity)),
				NrRequests:   types.Int64Value(int64(dr.Queue.NrRequests)),
				MaxSectorsKB: types.Int64Value(int64(dr.Queue.MaxSectorsKB)),
				QueueDepth:   types.Int64Value(int64(dr.Queue.QueueDepth)),
			}
		}

		var smart *systemStorageDriveSMARTDataModel
		if dr.SMART != nil {
			smart = &systemStorageDriveSMARTDataModel{
				Enabled:            types.BoolValue(dr.SMART.Enabled),
				Passed:             types.BoolValue(dr.SMART.Passed),
				Error:              types.StringValue(dr.SMART.Error),
				PowerOnHours:       types.Int64Value(int64(dr.SMART.PowerOnHours)),
				TemperatureCelsius: types.Int64Value(int64(dr.SMART.TemperatureCelsius)),
				DataUnitsRead:      types.Int64Value(int64(dr.SMART.DataUnitsRead)),
				DataUnitsWritten:   types.Int64Value(int64(dr.SMART.DataUnitsWritten)),
				AvailableSpare:     types.Int64Value(int64(dr.SMART.AvailableSpare)),
				PercentageUsed:     types.Int64Value(int64(dr.SMART.PercentageUsed)),
				RawReadErrorRate:   types.Int64Value(int64(dr.SMART.RawReadErrorRate)),
				SeekErrorRate:      types.Int64Value(int64(dr.SMART.SeekErrorRate)),
				ReallocatedSectors: types.Int64Value(int64(dr.SMART.ReallocatedSectors)),
				MediaErrors:        types.Int64Value(int64(dr.SMART.MediaErrors)),
				CRCErrors:          types.Int64Value(int64(dr.SMART.CRCErrors)),
				UnsafeShutdowns:    types.Int64Value(int64(dr.SMART.UnsafeShutdowns)),
			}
		}

		drives = append(drives, systemStorageDriveDataModel{
			ID:              types.StringValue(dr.ID),
			ModelFamily:     types.StringValue(dr.ModelFamily),
			ModelName:       types.StringValue(dr.ModelName),
			SerialNumber:    types.StringValue(dr.SerialNumber),
			Bus:             types.StringValue(dr.Bus),
			CapacityInBytes: types.Int64Value(int64(dr.CapacityInBytes)),
			Boot:            types.BoolValue(dr.Boot),
			Multipath:       types.BoolValue(dr.Multipath),
			Removable:       types.BoolValue(dr.Removable),
			Remote:          types.BoolValue(dr.Remote),
			Transport:       types.StringValue(dr.Transport),
			Queue:           queue,
			WWN:             types.StringValue(dr.WWN),
			SMART:           smart,
			MemberPool:      types.StringValue(dr.MemberPool),
			Encrypted:       types.BoolValue(dr.Encrypted),
		})
	}

	deviceRules := deviceRulesFromAPI(res.Config.DeviceRules, []systemStorageDeviceRuleModel{})

	poolNames := make([]string, 0, len(res.Config.Pools))
	for _, p := range res.Config.Pools {
		poolNames = append(poolNames, p.Name)
	}

	state := systemStorageDataSourceModel{
		ID:                      types.StringValue("system-storage"),
		ScrubSchedule:           types.StringValue(res.Config.ScrubSchedule),
		TrimSchedule:            types.StringValue(res.Config.TrimSchedule),
		DeviceRules:             deviceRules,
		RootPartitionSizeBytes:  types.Int64Value(int64(res.State.RootPartition.SizeInBytes)),
		RootPartitionAvailBytes: types.Int64Value(int64(res.State.RootPartition.AvailableInBytes)),
		Drives:                  drives,
		PoolNames:               stringSliceToList(ctx, poolNames, false, &resp.Diagnostics),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ==================== data.incusos_system_security ====================

var _ datasource.DataSource = (*systemSecurityDataSource)(nil)

type systemSecurityDataSource struct{ client *client.Client }

type systemSecurityDataSourceModel struct {
	ID                              types.String                             `tfsdk:"id"`
	SecureBootEnabled               types.Bool                               `tfsdk:"secure_boot_enabled"`
	SecureBootPendingEnrollment     *systemSecuritySecureBootEnrollmentModel `tfsdk:"secure_boot_pending_enrollment"`
	SystemStateIsTrusted            types.Bool                               `tfsdk:"system_state_is_trusted"`
	SystemStateStatus               types.String                             `tfsdk:"system_state_status"`
	TPMStatus                       types.String                             `tfsdk:"tpm_status"`
	TPMPublicKey                    types.String                             `tfsdk:"tpm_public_key"`
	EncryptionRecoveryKeysRetrieved types.Bool                               `tfsdk:"encryption_recovery_keys_retrieved"`
	EncryptedVolumes                []systemSecurityEncryptedVolModel        `tfsdk:"encrypted_volumes"`
	SecureBootCertificates          []systemSecuritySecureBootCertModel      `tfsdk:"secure_boot_certificates"`
}

type systemSecurityEncryptedVolModel struct {
	Volume types.String `tfsdk:"volume"`
	State  types.String `tfsdk:"state"`
}

type systemSecuritySecureBootCertModel struct {
	Type        types.String `tfsdk:"type"`
	Fingerprint types.String `tfsdk:"fingerprint"`
	Subject     types.String `tfsdk:"subject"`
	Issuer      types.String `tfsdk:"issuer"`
}

type systemSecuritySecureBootEnrollmentModel struct {
	Type          types.String `tfsdk:"type"`
	Fingerprint   types.String `tfsdk:"fingerprint"`
	File          types.String `tfsdk:"file"`
	SignatureGUID types.String `tfsdk:"signature_guid"`
}

func NewSystemSecurityDataSource() datasource.DataSource { return &systemSecurityDataSource{} }

func (d *systemSecurityDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_security"
}

func (d *systemSecurityDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads IncusOS system security state (Secure Boot, TPM, encrypted volumes) from `GET /1.0/system/security`.",
		Attributes: map[string]schema.Attribute{
			"id":                      schema.StringAttribute{Computed: true},
			"secure_boot_enabled":     schema.BoolAttribute{Computed: true},
			"system_state_is_trusted": schema.BoolAttribute{Computed: true},
			"system_state_status":     schema.StringAttribute{Computed: true},
			"tpm_status": schema.StringAttribute{
				MarkdownDescription: "Current TPM status (`ok`, `pending reboot`, `pcr mismatch`, `swtpm`).",
				Computed:            true,
			},
			"tpm_public_key":                     schema.StringAttribute{Computed: true},
			"encryption_recovery_keys_retrieved": schema.BoolAttribute{Computed: true},
			"encrypted_volumes": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"volume": schema.StringAttribute{Computed: true},
						"state":  schema.StringAttribute{Computed: true},
					},
				},
			},
			"secure_boot_certificates": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type":        schema.StringAttribute{Computed: true},
						"fingerprint": schema.StringAttribute{Computed: true},
						"subject":     schema.StringAttribute{Computed: true},
						"issuer":      schema.StringAttribute{Computed: true},
					},
				},
			},
			"secure_boot_pending_enrollment": schema.SingleNestedAttribute{
				MarkdownDescription: "Secure Boot certificate waiting for manual enrollment in firmware setup when firmware dropped a runtime EFI variable update.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"type":           schema.StringAttribute{Computed: true},
					"fingerprint":    schema.StringAttribute{Computed: true},
					"file":           schema.StringAttribute{Computed: true},
					"signature_guid": schema.StringAttribute{Computed: true},
				},
			},
		},
	}
}

func (d *systemSecurityDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *systemSecurityDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	res, err := d.client.GetSystemSecurity(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read system security", err.Error())
		return
	}

	vols := make([]systemSecurityEncryptedVolModel, 0, len(res.State.EncryptedVolumes))
	for _, v := range res.State.EncryptedVolumes {
		vols = append(vols, systemSecurityEncryptedVolModel{
			Volume: types.StringValue(v.Volume),
			State:  types.StringValue(v.State),
		})
	}

	certs := make([]systemSecuritySecureBootCertModel, 0, len(res.State.SecureBootCertificates))
	for _, c := range res.State.SecureBootCertificates {
		certs = append(certs, systemSecuritySecureBootCertModel{
			Type:        types.StringValue(c.Type),
			Fingerprint: types.StringValue(c.Fingerprint),
			Subject:     types.StringValue(c.Subject),
			Issuer:      types.StringValue(c.Issuer),
		})
	}

	var pendingEnrollment *systemSecuritySecureBootEnrollmentModel
	if res.State.SecureBootPendingEnrollment != nil {
		pendingEnrollment = &systemSecuritySecureBootEnrollmentModel{
			Type:          types.StringValue(res.State.SecureBootPendingEnrollment.Type),
			Fingerprint:   types.StringValue(res.State.SecureBootPendingEnrollment.Fingerprint),
			File:          types.StringValue(res.State.SecureBootPendingEnrollment.File),
			SignatureGUID: types.StringValue(res.State.SecureBootPendingEnrollment.SignatureGUID),
		}
	}

	state := systemSecurityDataSourceModel{
		ID:                              types.StringValue("system-security"),
		SecureBootEnabled:               types.BoolValue(res.State.SecureBootEnabled),
		SecureBootPendingEnrollment:     pendingEnrollment,
		SystemStateIsTrusted:            types.BoolValue(res.State.SystemStateIsTrusted),
		SystemStateStatus:               types.StringValue(res.State.SystemStateStatus),
		TPMStatus:                       types.StringValue(string(res.State.TPMStatus)),
		TPMPublicKey:                    types.StringValue(res.State.TPMPublicKey),
		EncryptionRecoveryKeysRetrieved: types.BoolValue(res.State.EncryptionRecoveryKeysRetrieved),
		EncryptedVolumes:                vols,
		SecureBootCertificates:          certs,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ==================== data.incusos_system_network ====================

var _ datasource.DataSource = (*systemNetworkDataSource)(nil)

type systemNetworkDataSource struct{ client *client.Client }

type systemNetworkDataSourceModel struct {
	ID                     types.String                                  `tfsdk:"id"`
	ConfigurationInProcess types.Bool                                    `tfsdk:"configuration_in_process"`
	Interfaces             map[string]systemNetworkInterfaceStateDataObj `tfsdk:"interfaces"`
}

type systemNetworkLLDPStateDataObj struct {
	Capabilities types.List   `tfsdk:"capabilities"`
	ChassisID    types.String `tfsdk:"chassis_id"`
	Description  types.String `tfsdk:"description"`
	Name         types.String `tfsdk:"name"`
	PortID       types.String `tfsdk:"port_id"`
	Port         types.String `tfsdk:"port"`
	VLAN         types.Int64  `tfsdk:"vlan"`
}

type systemNetworkInterfaceMemberStateDataObj struct {
	Addresses types.List                      `tfsdk:"addresses"`
	Hwaddr    types.String                    `tfsdk:"hwaddr"`
	LLDP      []systemNetworkLLDPStateDataObj `tfsdk:"lldp"`
	MTU       types.Int64                     `tfsdk:"mtu"`
	Roles     types.List                      `tfsdk:"roles"`
	Speed     types.String                    `tfsdk:"speed"`
	State     types.String                    `tfsdk:"state"`
	Type      types.String                    `tfsdk:"type"`
}

type systemNetworkInterfaceStateDataObj struct {
	Addresses types.List                                          `tfsdk:"addresses"`
	Hwaddr    types.String                                        `tfsdk:"hwaddr"`
	LLDP      []systemNetworkLLDPStateDataObj                     `tfsdk:"lldp"`
	Members   map[string]systemNetworkInterfaceMemberStateDataObj `tfsdk:"members"`
	MTU       types.Int64                                         `tfsdk:"mtu"`
	Roles     types.List                                          `tfsdk:"roles"`
	Speed     types.String                                        `tfsdk:"speed"`
	State     types.String                                        `tfsdk:"state"`
	Type      types.String                                        `tfsdk:"type"`
}

func systemNetworkLLDPStateAttr() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Computed: true,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"capabilities": schema.ListAttribute{ElementType: types.StringType, Computed: true},
				"chassis_id":   schema.StringAttribute{Computed: true},
				"description":  schema.StringAttribute{Computed: true},
				"name":         schema.StringAttribute{Computed: true},
				"port_id":      schema.StringAttribute{Computed: true},
				"port":         schema.StringAttribute{Computed: true},
				"vlan":         schema.Int64Attribute{Computed: true},
			},
		},
	}
}

func lldpStateFromAPI(ctx context.Context, in []osapi.SystemNetworkLLDPState, diags *diag.Diagnostics) []systemNetworkLLDPStateDataObj {
	out := make([]systemNetworkLLDPStateDataObj, 0, len(in))
	for _, n := range in {
		out = append(out, systemNetworkLLDPStateDataObj{
			Capabilities: stringSliceToList(ctx, n.Capabilities, false, diags),
			ChassisID:    types.StringValue(n.ChassisID),
			Description:  types.StringValue(n.Description),
			Name:         types.StringValue(n.Name),
			PortID:       types.StringValue(n.PortID),
			Port:         types.StringValue(n.Port),
			VLAN:         types.Int64Value(int64(n.VLAN)),
		})
	}

	return out
}

func NewSystemNetworkDataSource() datasource.DataSource { return &systemNetworkDataSource{} }

func (d *systemNetworkDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_network"
}

func (d *systemNetworkDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads runtime host network interface state from `GET /1.0/system/network`.",
		Attributes: map[string]schema.Attribute{
			"id":                       schema.StringAttribute{Computed: true},
			"configuration_in_process": schema.BoolAttribute{Computed: true},
			"interfaces": schema.MapNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"addresses": schema.ListAttribute{ElementType: types.StringType, Computed: true},
						"hwaddr":    schema.StringAttribute{Computed: true},
						"lldp":      systemNetworkLLDPStateAttr(),
						"members": schema.MapNestedAttribute{
							Computed: true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"addresses": schema.ListAttribute{ElementType: types.StringType, Computed: true},
									"hwaddr":    schema.StringAttribute{Computed: true},
									"lldp":      systemNetworkLLDPStateAttr(),
									"mtu":       schema.Int64Attribute{Computed: true},
									"roles":     schema.ListAttribute{ElementType: types.StringType, Computed: true},
									"speed":     schema.StringAttribute{Computed: true},
									"state":     schema.StringAttribute{Computed: true},
									"type":      schema.StringAttribute{Computed: true},
								},
							},
						},
						"mtu":   schema.Int64Attribute{Computed: true},
						"roles": schema.ListAttribute{ElementType: types.StringType, Computed: true},
						"speed": schema.StringAttribute{Computed: true},
						"state": schema.StringAttribute{Computed: true},
						"type":  schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *systemNetworkDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *systemNetworkDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	res, err := d.client.GetSystemNetwork(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read system network", err.Error())
		return
	}

	ifaces := make(map[string]systemNetworkInterfaceStateDataObj, len(res.State.Interfaces))
	for name, st := range res.State.Interfaces {
		members := make(map[string]systemNetworkInterfaceMemberStateDataObj, len(st.Members))
		for memberName, mst := range st.Members {
			members[memberName] = systemNetworkInterfaceMemberStateDataObj{
				Addresses: stringSliceToList(ctx, mst.Addresses, false, &resp.Diagnostics),
				Hwaddr:    types.StringValue(mst.Hwaddr),
				LLDP:      lldpStateFromAPI(ctx, mst.LLDP, &resp.Diagnostics),
				MTU:       types.Int64Value(int64(mst.MTU)),
				Roles:     stringSliceToList(ctx, mst.Roles, false, &resp.Diagnostics),
				Speed:     types.StringValue(mst.Speed),
				State:     types.StringValue(mst.State),
				Type:      types.StringValue(mst.Type),
			}
		}

		ifaces[name] = systemNetworkInterfaceStateDataObj{
			Addresses: stringSliceToList(ctx, st.Addresses, false, &resp.Diagnostics),
			Hwaddr:    types.StringValue(st.Hwaddr),
			LLDP:      lldpStateFromAPI(ctx, st.LLDP, &resp.Diagnostics),
			Members:   members,
			MTU:       types.Int64Value(int64(st.MTU)),
			Roles:     stringSliceToList(ctx, st.Roles, false, &resp.Diagnostics),
			Speed:     types.StringValue(st.Speed),
			State:     types.StringValue(st.State),
			Type:      types.StringValue(st.Type),
		}
	}

	state := systemNetworkDataSourceModel{
		ID:                     types.StringValue("system-network"),
		ConfigurationInProcess: types.BoolValue(res.State.ConfigurationInProcess),
		Interfaces:             ifaces,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ==================== data.incusos_system_resources ====================

var _ datasource.DataSource = (*systemResourcesDataSource)(nil)

type systemResourcesDataSource struct{ client *client.Client }

type systemResourcesDataSourceModel struct {
	ID   types.String `tfsdk:"id"`
	JSON types.String `tfsdk:"json"`
}

func NewSystemResourcesDataSource() datasource.DataSource { return &systemResourcesDataSource{} }

func (d *systemResourcesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_resources"
}

func (d *systemResourcesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads low-level host hardware resources from `GET /1.0/system/resources` as JSON (can be parsed with Terraform's `jsondecode()`).",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true},
			"json": schema.StringAttribute{Computed: true},
		},
	}
}

func (d *systemResourcesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *systemResourcesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	raw, err := d.client.GetSystemResources(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read system resources", err.Error())
		return
	}

	state := systemResourcesDataSourceModel{
		ID:   types.StringValue("system-resources"),
		JSON: types.StringValue(string(raw)),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ==================== data.incusos_application ====================

var _ datasource.DataSource = (*applicationDataSource)(nil)

type applicationDataSource struct{ client *client.Client }

type applicationDataSourceModel struct {
	ID                 types.String               `tfsdk:"id"`
	Name               types.String               `tfsdk:"name"`
	IsPrimary          types.Bool                 `tfsdk:"is_primary"`
	Initialized        types.Bool                 `tfsdk:"initialized"`
	FriendlyVersion    types.String               `tfsdk:"friendly_version"`
	Version            types.String               `tfsdk:"version"`
	AvailableVersions  types.List                 `tfsdk:"available_versions"`
	LastRestored       types.String               `tfsdk:"last_restored"`
	PinCurrentVersions types.Bool                 `tfsdk:"pin_current_versions"`
	Incus              *applicationIncusDataModel `tfsdk:"incus"`
}

type applicationIncusDataModel struct {
	Logging  applicationIncusLoggingModel      `tfsdk:"logging"`
	LXCFS    applicationIncusLXCFSModel        `tfsdk:"lxcfs"`
	Services applicationIncusServicesDataModel `tfsdk:"services"`
}

type applicationIncusServicesDataModel struct {
	Ceph         applicationIncusCephDataModel         `tfsdk:"ceph"`
	OVN          applicationIncusOVNDataModel          `tfsdk:"ovn"`
	ReverseProxy applicationIncusReverseProxyDataModel `tfsdk:"reverse_proxy"`
	SSO          applicationIncusSSODataModel          `tfsdk:"sso"`
}

type applicationIncusCephDataModel struct {
	Deployed types.Bool                         `tfsdk:"deployed"`
	Version  types.String                       `tfsdk:"version"`
	FSID     types.String                       `tfsdk:"fsid"`
	OSDs     []applicationIncusCephOSDDataModel `tfsdk:"osds"`
}

type applicationIncusCephOSDDataModel struct {
	Host   types.String `tfsdk:"host"`
	Device types.String `tfsdk:"device"`
}

type applicationIncusOVNDataModel struct {
	Deployed types.Bool   `tfsdk:"deployed"`
	Version  types.String `tfsdk:"version"`
}

type applicationIncusReverseProxyDataModel struct {
	Deployed types.Bool   `tfsdk:"deployed"`
	Version  types.String `tfsdk:"version"`
	Domain   types.String `tfsdk:"domain"`
	URL      types.String `tfsdk:"url"`
}

type applicationIncusSSODataModel struct {
	Deployed types.Bool   `tfsdk:"deployed"`
	Version  types.String `tfsdk:"version"`
	URL      types.String `tfsdk:"url"`
}

func NewApplicationDataSource() datasource.DataSource { return &applicationDataSource{} }

func (d *applicationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (d *applicationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads state and configuration of an installed IncusOS application from `GET /1.0/applications/{name}`, including Incus-managed service status (Ceph, OVN, reverse proxy, and SSO) when `name` is `incus` or `incus-lts-7.0`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Application name (e.g., `incus`, `incus-lts-7.0`, `incus-ceph`, `incus-linstor`, `gpu-support`, `debug`).",
				Required:            true,
				Validators: []validator.String{
					stringNonEmptyValidator{},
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
			"last_restored": schema.StringAttribute{
				MarkdownDescription: "RFC3339 timestamp when the application was last restored from backup, or null if never restored.",
				Computed:            true,
			},
			"pin_current_versions": schema.BoolAttribute{
				MarkdownDescription: "When true, newer versions of this application are not downloaded.",
				Computed:            true,
			},
			"incus": schema.SingleNestedAttribute{
				MarkdownDescription: "Incus-specific application configuration and managed service state. Populated when `name` is `incus` or `incus-lts-7.0`, and `null` for other applications (including auxiliary applications such as `incus-ceph` and `incus-linstor`).",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"logging": schema.SingleNestedAttribute{
						MarkdownDescription: "Incus daemon logging options.",
						Computed:            true,
						Attributes: map[string]schema.Attribute{
							"debug": schema.BoolAttribute{
								MarkdownDescription: "Whether debug messages are logged in addition to informational messages.",
								Computed:            true,
							},
							"verbose": schema.BoolAttribute{
								MarkdownDescription: "Whether informational messages are logged rather than only warnings and errors.",
								Computed:            true,
							},
						},
					},
					"lxcfs": schema.SingleNestedAttribute{
						MarkdownDescription: "LXCFS behavior options for containers.",
						Computed:            true,
						Attributes: map[string]schema.Attribute{
							"cpu_shares": schema.BoolAttribute{
								MarkdownDescription: "Whether container CPU allowance is taken into account when reporting available CPUs.",
								Computed:            true,
							},
							"load_average": schema.BoolAttribute{
								MarkdownDescription: "Whether a per-container load average is reported rather than the host load average.",
								Computed:            true,
							},
						},
					},
					"services": schema.SingleNestedAttribute{
						MarkdownDescription: "State of services managed through the Incus application.",
						Computed:            true,
						Attributes: map[string]schema.Attribute{
							"ceph": schema.SingleNestedAttribute{
								MarkdownDescription: "State of the managed Ceph cluster.",
								Computed:            true,
								Attributes: map[string]schema.Attribute{
									"deployed": schema.BoolAttribute{
										MarkdownDescription: "Whether a managed Ceph cluster is deployed.",
										Computed:            true,
									},
									"version": schema.StringAttribute{
										MarkdownDescription: "Deployed Ceph version, or null when empty.",
										Computed:            true,
									},
									"fsid": schema.StringAttribute{
										MarkdownDescription: "Ceph cluster FSID, or null when empty. May be populated while cluster initialization is in progress; use `deployed` to check whether the Ceph cluster is deployed.",
										Computed:            true,
									},
									"osds": schema.ListNestedAttribute{
										MarkdownDescription: "List of OSDs in the managed Ceph cluster.",
										Computed:            true,
										NestedObject: schema.NestedAttributeObject{
											Attributes: map[string]schema.Attribute{
												"host": schema.StringAttribute{
													MarkdownDescription: "Host name where the OSD resides.",
													Computed:            true,
												},
												"device": schema.StringAttribute{
													MarkdownDescription: "Block device path used by the OSD.",
													Computed:            true,
												},
											},
										},
									},
								},
							},
							"ovn": schema.SingleNestedAttribute{
								MarkdownDescription: "State of the managed OVN control plane.",
								Computed:            true,
								Attributes: map[string]schema.Attribute{
									"deployed": schema.BoolAttribute{
										MarkdownDescription: "Whether a managed OVN control plane is deployed.",
										Computed:            true,
									},
									"version": schema.StringAttribute{
										MarkdownDescription: "Deployed OVN version, or null when empty.",
										Computed:            true,
									},
								},
							},
							"reverse_proxy": schema.SingleNestedAttribute{
								MarkdownDescription: "State of the managed reverse proxy.",
								Computed:            true,
								Attributes: map[string]schema.Attribute{
									"deployed": schema.BoolAttribute{
										MarkdownDescription: "Whether a managed reverse proxy is deployed.",
										Computed:            true,
									},
									"version": schema.StringAttribute{
										MarkdownDescription: "Deployed reverse proxy version, or null when empty.",
										Computed:            true,
									},
									"domain": schema.StringAttribute{
										MarkdownDescription: "Configured reverse proxy domain, or null when empty.",
										Computed:            true,
									},
									"url": schema.StringAttribute{
										MarkdownDescription: "URL where the reverse proxy homepage can be reached, or null when empty.",
										Computed:            true,
									},
								},
							},
							"sso": schema.SingleNestedAttribute{
								MarkdownDescription: "State of the managed single sign-on (SSO) service. The administrator email and initial password are excluded from Terraform state.",
								Computed:            true,
								Attributes: map[string]schema.Attribute{
									"deployed": schema.BoolAttribute{
										MarkdownDescription: "Whether SSO is deployed. False if the API omits SSO status.",
										Computed:            true,
									},
									"version": schema.StringAttribute{
										MarkdownDescription: "Deployed SSO version, or null when empty.",
										Computed:            true,
									},
									"url": schema.StringAttribute{
										MarkdownDescription: "SSO service URL, or null when empty.",
										Computed:            true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *applicationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func populateApplicationBaseState(ctx context.Context, state *applicationDataSourceModel, appState osapi.ApplicationState, appConfig osapi.ApplicationConfig, diags *diag.Diagnostics) {
	lastRestored := types.StringNull()
	if appState.LastRestored != nil && !appState.LastRestored.IsZero() {
		lastRestored = types.StringValue(appState.LastRestored.Format(time.RFC3339Nano))
	}

	state.IsPrimary = types.BoolValue(appState.IsPrimary)
	state.Initialized = types.BoolValue(appState.Initialized)
	state.FriendlyVersion = types.StringValue(appState.FriendlyVersion)
	state.Version = types.StringValue(appState.Version)
	state.AvailableVersions = stringSliceToList(ctx, appState.AvailableVersions, false, diags)
	state.LastRestored = lastRestored
	state.PinCurrentVersions = types.BoolValue(appConfig.PinCurrentVersions)
}

func (d *applicationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config applicationDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := config.Name.ValueString()
	state := applicationDataSourceModel{
		ID:   types.StringValue(name),
		Name: types.StringValue(name),
	}

	if isIncusApplication(name) {
		res, err := d.client.GetApplicationIncus(ctx, name)
		if err != nil {
			resp.Diagnostics.AddError("Failed to read application", err.Error())
			return
		}

		populateApplicationBaseState(ctx, &state, res.State.ApplicationState, res.Config.ApplicationConfig, &resp.Diagnostics)

		osds := make([]applicationIncusCephOSDDataModel, 0, len(res.State.Services.Ceph.OSDs))
		for _, osd := range res.State.Services.Ceph.OSDs {
			osds = append(osds, applicationIncusCephOSDDataModel{
				Host:   types.StringValue(osd.Host),
				Device: types.StringValue(osd.Device),
			})
		}

		state.Incus = &applicationIncusDataModel{
			Logging: applicationIncusLoggingModel{
				Debug:   types.BoolValue(res.Config.Logging.Debug),
				Verbose: types.BoolValue(res.Config.Logging.Verbose),
			},
			LXCFS: applicationIncusLXCFSModel{
				CPUShares:   types.BoolValue(res.Config.LXCFS.CPUShares),
				LoadAverage: types.BoolValue(res.Config.LXCFS.LoadAverage),
			},
			Services: applicationIncusServicesDataModel{
				Ceph: applicationIncusCephDataModel{
					Deployed: types.BoolValue(res.State.Services.Ceph.Deployed),
					Version:  stringValueOrNull(res.State.Services.Ceph.Version, true),
					FSID:     stringValueOrNull(res.State.Services.Ceph.FSID, true),
					OSDs:     osds,
				},
				OVN: applicationIncusOVNDataModel{
					Deployed: types.BoolValue(res.State.Services.OVN.Deployed),
					Version:  stringValueOrNull(res.State.Services.OVN.Version, true),
				},
				ReverseProxy: applicationIncusReverseProxyDataModel{
					Deployed: types.BoolValue(res.State.Services.ReverseProxy.Deployed),
					Version:  stringValueOrNull(res.State.Services.ReverseProxy.Version, true),
					Domain:   stringValueOrNull(res.State.Services.ReverseProxy.Domain, true),
					URL:      stringValueOrNull(res.State.Services.ReverseProxy.URL, true),
				},
				SSO: applicationIncusSSODataModel{
					Deployed: types.BoolValue(res.State.Services.SSO.Deployed),
					Version:  stringValueOrNull(res.State.Services.SSO.Version, true),
					URL:      stringValueOrNull(res.State.Services.SSO.URL, true),
				},
			},
		}
	} else {
		res, err := d.client.GetApplication(ctx, name)
		if err != nil {
			resp.Diagnostics.AddError("Failed to read application", err.Error())
			return
		}

		populateApplicationBaseState(ctx, &state, res.State, res.Config, &resp.Diagnostics)
		state.Incus = nil
	}

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ==================== data.incusos_applications ====================

var _ datasource.DataSource = (*applicationsDataSource)(nil)

type applicationsDataSource struct{ client *client.Client }

type applicationsDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	Applications types.List   `tfsdk:"applications"`
}

func NewApplicationsDataSource() datasource.DataSource { return &applicationsDataSource{} }

func (d *applicationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_applications"
}

func (d *applicationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists installed IncusOS applications from `GET /1.0/applications`.",
		Attributes: map[string]schema.Attribute{
			"id":           schema.StringAttribute{Computed: true},
			"applications": schema.ListAttribute{ElementType: types.StringType, Computed: true},
		},
	}
}

func (d *applicationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *applicationsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	apps, err := d.client.ListApplications(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to list applications", err.Error())
		return
	}

	state := applicationsDataSourceModel{
		ID:           types.StringValue("applications"),
		Applications: stringSliceToList(ctx, apps, false, &resp.Diagnostics),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ==================== data.incusos_services ====================

var _ datasource.DataSource = (*servicesDataSource)(nil)

type servicesDataSource struct{ client *client.Client }

type servicesDataSourceModel struct {
	ID       types.String `tfsdk:"id"`
	Services types.List   `tfsdk:"services"`
}

func NewServicesDataSource() datasource.DataSource { return &servicesDataSource{} }

func (d *servicesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_services"
}

func (d *servicesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists available IncusOS services from `GET /1.0/services`.",
		Attributes: map[string]schema.Attribute{
			"id":       schema.StringAttribute{Computed: true},
			"services": schema.ListAttribute{ElementType: types.StringType, Computed: true},
		},
	}
}

func (d *servicesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = extractClient(req.ProviderData, &resp.Diagnostics)
}

func (d *servicesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	svcs, err := d.client.ListServices(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to list services", err.Error())
		return
	}

	state := servicesDataSourceModel{
		ID:       types.StringValue("services"),
		Services: stringSliceToList(ctx, svcs, false, &resp.Diagnostics),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
