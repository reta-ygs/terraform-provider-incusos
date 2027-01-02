package provider

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	osapi "github.com/lxc/incus-os/incus-osd/api"
	"golang.org/x/crypto/ssh"
)

func testAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"incusos": providerserver.NewProtocol6WithError(New("test")()),
	}
}

func TestAccDataSources(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_server" "this" {}
data "incusos_system_storage" "this" {}
data "incusos_system_security" "this" {}
data "incusos_system_network" "this" {}
data "incusos_system_resources" "this" {}
data "incusos_applications" "this" {}
data "incusos_services" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_server.this", "hostname", "incusos-node-1"),
					resource.TestCheckResourceAttr("data.incusos_server.this", "os_name", "IncusOS"),
					resource.TestCheckResourceAttr("data.incusos_server.this", "system_is_ready", "true"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.#", "2"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.boot", "true"),
					resource.TestCheckResourceAttr("data.incusos_system_security.this", "secure_boot_enabled", "true"),
					resource.TestCheckNoResourceAttr("data.incusos_system_security.this", "secure_boot_pending_enrollment.type"),
					resource.TestCheckResourceAttr("data.incusos_system_security.this", "tpm_status", "ok"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.state", "routable"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.#", "1"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.name", "sw-core-01"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.description", "Core Switch OS 1.0"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.chassis_id", "aa:bb:cc:dd:ee:ff"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.port_id", "Ethernet1/1"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.port", "uplink-node-01"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.vlan", "100"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.capabilities.#", "2"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.capabilities.0", "bridge"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.enp1s0.lldp.0.capabilities.1", "router"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.bond0.members.enp2s0.lldp.#", "1"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.bond0.members.enp2s0.lldp.0.name", "sw-leaf-01"),
					resource.TestCheckResourceAttr("data.incusos_system_network.this", "interfaces.bond0.members.enp2s0.lldp.0.vlan", "200"),
					resource.TestCheckResourceAttrSet("data.incusos_system_resources.this", "json"),
					resource.TestCheckResourceAttr("data.incusos_applications.this", "applications.0", "incus"),
					resource.TestCheckResourceAttr("data.incusos_services.this", "services.#", "10"),
				),
			},
		},
	})
}

func TestAccSystemResources(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  confirmation_timeout = "60s"
  auto_confirm         = true

  dns = {
    hostname    = "node-01"
    domain      = "example.internal"
    nameservers = ["1.1.1.1", "8.8.8.8"]
  }

  time = {
    timezone    = "Asia/Tokyo"
    ntp_servers = ["ntp.nict.jp"]
  }

  interfaces = [
    {
      name              = "enp1s0"
      hwaddr            = "00:11:22:33:44:55"
      addresses         = ["192.0.2.10/24"]
      roles             = ["management"]
      mtu               = 1500
      lldp_receive_only = true
      ethernet = {
        disable_energy_efficient = true
        disable_gro              = true
        disable_gso              = true
        disable_ipv4_tso         = true
        disable_ipv6_tso         = true
      }
    }
  ]

  bonds = [
    {
      name              = "bond0"
      mode              = "802.3ad"
      members           = ["00:11:22:33:44:66"]
      roles             = ["instances"]
      lldp_receive_only = true
    }
  ]
}

resource "incusos_system_kernel" "this" {
  blacklist_modules = ["nouveau"]
  network = {
    tcp_congestion_algorithm = "bbr"
    tcp_mtu_probing          = true
  }
  zfs = {
    arc_max_size = "8GiB"
  }
}

resource "incusos_system_logging" "this" {
  syslog = {
    address  = "192.0.2.50:514"
    protocol = "tcp"
  }
}

resource "incusos_system_power" "this" {
  cpu_scaling_governor              = "performance"
  cpu_energy_performance_preference = "balance_performance"
  screen_blank_timeout              = 10
}

resource "incusos_system_provider" "this" {
  name = "images"
}

resource "incusos_system_security" "this" {
  custom_ca_certs = ["-----BEGIN CERTIFICATE-----\nTEST\n-----END CERTIFICATE-----"]
}

resource "incusos_system_update" "this" {
  channel         = "stable"
  check_frequency = "6h"
  auto_reboot     = false
  maintenance_windows = [
    {
      start_day_of_week = "Sunday"
      start_hour        = 2
      start_minute      = 0
      end_day_of_week   = "Sunday"
      end_hour          = 4
      end_minute        = 0
    }
  ]
}

resource "incusos_system_fallback_listener" "this" {
  listen_address = ":8444"
  persistent     = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "dns.hostname", "node-01"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "time.timezone", "Asia/Tokyo"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.lldp_receive_only", "true"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "bonds.0.lldp_receive_only", "true"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.ethernet.disable_energy_efficient", "true"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.ethernet.disable_gro", "true"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.ethernet.disable_gso", "true"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.ethernet.disable_ipv4_tso", "true"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.ethernet.disable_ipv6_tso", "true"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.arc_max_size", "8GiB"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "clock_source", "tsc"),
					resource.TestCheckResourceAttr("incusos_system_logging.this", "syslog.address", "192.0.2.50:514"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_scaling_governor", "performance"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_scaling_driver", "amd-pstate-epp"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_frequency_boosting_state", "enabled"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "screen_blank_timeout", "10"),
					resource.TestCheckResourceAttr("incusos_system_provider.this", "registered", "true"),
					resource.TestCheckResourceAttr("incusos_system_security.this", "tpm_status", "ok"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "channel", "stable"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "skip_startup_check", "false"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "in_progress", "false"),
					resource.TestCheckNoResourceAttr("incusos_system_update.this", "os_status"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "application_status.%", "0"),
					resource.TestCheckResourceAttr("incusos_system_fallback_listener.this", "active", "true"),
				),
			},
			{
				ResourceName:      "incusos_system_update.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})

	if !mock.networkConfirmed {
		t.Fatalf("expected network changes to be auto-confirmed via POST /1.0/system/network/:confirm")
	}
}

func TestAccSystemPowerScreenBlanking(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  screen_blank_timeout = 10
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_power.this", "screen_blank_timeout", "10"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  screen_blank_timeout = 0
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_power.this", "screen_blank_timeout", "0"),
				),
			},
			{
				ResourceName:      "incusos_system_power.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("incusos_system_power.this", "screen_blank_timeout"),
				),
			},
		},
	})
}

func TestAccStoragePoolDeviceOrder(t *testing.T) {
	mock := newMockIncusOSServer(t)
	config := func(devices, cache, log, special string) string {
		return mock.providerBlock() + fmt.Sprintf(`
resource "incusos_system_storage_pool" "data" {
  name    = "data"
  type    = "zfs-raid0"
  devices = [for id in %s : "/dev/disk/by-id/data-${id}"]
  cache   = [for id in %s : "/dev/disk/by-id/cache-${id}"]
  log     = [for id in %s : "/dev/disk/by-id/log-${id}"]
  special = {
    type    = "zfs-raid0"
    devices = [for id in %s : "/dev/disk/by-id/special-${id}"]
  }
}
`, devices, cache, log, special)
	}

	const (
		initial  = `["b", "c"]`
		reversed = `["c", "b"]`
		inserted = `["b", "a", "c"]`
		appended = `["b", "c", "a"]`
		replaced = `["b", "d", "a"]`
		pool     = "incusos_system_storage_pool.data"
	)
	moved := regexp.MustCompile("existing device changed position")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(initial, initial, initial, initial)},
			{Config: config(reversed, initial, initial, initial), ExpectError: moved},
			{Config: config(initial, reversed, initial, initial), ExpectError: moved},
			{Config: config(initial, initial, reversed, initial), ExpectError: moved},
			{Config: config(initial, initial, initial, reversed), ExpectError: moved},
			{Config: config(inserted, initial, initial, initial), ExpectError: moved},
			{
				Config: config(appended, appended, appended, appended),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(pool, "devices.2", "/dev/disk/by-id/data-a"),
					resource.TestCheckResourceAttr(pool, "cache.2", "/dev/disk/by-id/cache-a"),
					resource.TestCheckResourceAttr(pool, "log.2", "/dev/disk/by-id/log-a"),
					resource.TestCheckResourceAttr(pool, "special.devices.2", "/dev/disk/by-id/special-a"),
				),
			},
			{
				Config: config(replaced, replaced, replaced, replaced),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(pool, "devices.1", "/dev/disk/by-id/data-d"),
					resource.TestCheckResourceAttr(pool, "cache.1", "/dev/disk/by-id/cache-d"),
					resource.TestCheckResourceAttr(pool, "log.1", "/dev/disk/by-id/log-d"),
					resource.TestCheckResourceAttr(pool, "special.devices.1", "/dev/disk/by-id/special-d"),
				),
			},
		},
	})
}

func TestAccStoragePoolAndVolume(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "schedules" {
  scrub_schedule = "0 3 * * 0"
  trim_schedule  = "0 4 * * 0"
}

resource "incusos_system_storage_pool" "data" {
  name    = "data"
  type    = "zfs-raid0"
  devices = ["/dev/disk/by-id/nvme-test-1"]
}

resource "incusos_system_storage_volume" "incus_vol" {
  pool           = incusos_system_storage_pool.data.name
  name           = "incus-default"
  use            = "incus"
  quota_in_bytes = 107374182400
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_storage.schedules", "scrub_schedule", "0 3 * * 0"),
					resource.TestCheckResourceAttr("incusos_system_storage_pool.data", "state", "ONLINE"),
					resource.TestCheckResourceAttr("incusos_system_storage_pool.data", "managed", "true"),
					resource.TestCheckResourceAttr("incusos_system_storage_volume.incus_vol", "id", "data/incus-default"),
					resource.TestCheckResourceAttr("incusos_system_storage_volume.incus_vol", "use", "incus"),
				),
			},
			{
				ResourceName:      "incusos_system_storage_pool.data",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "incusos_system_storage_volume.incus_vol",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccApplication(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_application" "gpu" {
  name                 = "gpu-support"
  pin_current_versions = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_application.gpu", "name", "gpu-support"),
					resource.TestCheckResourceAttr("incusos_application.gpu", "initialized", "true"),
					resource.TestCheckResourceAttr("incusos_application.gpu", "pin_current_versions", "false"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_application" "gpu" {
  name                 = "gpu-support"
  pin_current_versions = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_application.gpu", "pin_current_versions", "true"),
				),
			},
			{
				ResourceName:      "incusos_application.gpu",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccServices(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_service_tailscale" "this" {
  enabled       = true
  accept_routes = true
  auth_key      = "tskey-auth-example"
}

resource "incusos_service_ovn" "this" {
  enabled         = true
  database        = "ssl:192.0.2.20:6642"
  tunnel_address  = "192.0.2.10"
  tunnel_protocol = "geneve"
}

resource "incusos_service_ceph" "this" {
  enabled = true
  clusters = {
    ceph = {
      fsid     = "11111111-2222-3333-4444-555555555555"
      monitors = ["192.0.2.30:6789"]
      keyrings = {
        admin = "AQBtestkey=="
      }
    }
  }
}

resource "incusos_service_iscsi" "this" {
  enabled = true
  targets = [
    {
      target  = "iqn.2026-01.example.com:lun0"
      address = "192.0.2.40"
      port    = 3260
    }
  ]
}

resource "incusos_service_linstor" "this" {
  enabled        = true
  listen_address = "192.0.2.10"
}

resource "incusos_service_lvm" "this" {
  enabled   = true
  system_id = 1
}

resource "incusos_service_multipath" "this" {
  enabled              = true
  automatic_transports = ["iscsi"]
}

resource "incusos_service_netbird" "this" {
  enabled   = true
  setup_key = "nb-setup-key"
}

resource "incusos_service_nvme" "this" {
  enabled = true
  targets = [
    {
      transport = "tcp"
      address   = "192.0.2.41"
      port      = 4420
    }
  ]
}

resource "incusos_service_usbip" "this" {
  enabled = true
  targets = [
    {
      address = "192.0.2.42"
      bus_id  = "1-1"
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_service_tailscale.this", "backend_state", "Running"),
					resource.TestCheckResourceAttr("incusos_service_tailscale.this", "tailnet_name", "example.ts.net"),
					resource.TestCheckResourceAttr("incusos_service_ovn.this", "database", "ssl:192.0.2.20:6642"),
					resource.TestCheckResourceAttr("incusos_service_ceph.this", "clusters.ceph.fsid", "11111111-2222-3333-4444-555555555555"),
					resource.TestCheckResourceAttr("incusos_service_ceph.this", "osd_trim_on_boot", "false"),
					resource.TestCheckResourceAttr("incusos_service_iscsi.this", "initiator_name", "iqn.2026-01.org.incusos:node01"),
					resource.TestCheckResourceAttr("incusos_service_linstor.this", "listen_address", "192.0.2.10"),
					resource.TestCheckResourceAttr("incusos_service_lvm.this", "system_id", "1"),
					resource.TestCheckResourceAttr("incusos_service_lvm.this", "skip_discards", "false"),
					resource.TestCheckResourceAttr("incusos_service_multipath.this", "automatic_transports.0", "iscsi"),
					resource.TestCheckResourceAttr("incusos_service_netbird.this", "setup_key", "nb-setup-key"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "host_id", "host-uuid-1"),
					resource.TestCheckResourceAttr("incusos_service_usbip.this", "targets.0.bus_id", "1-1"),
				),
			},
		},
	})
}

func TestAccProviderIncusRemoteEnvVar(t *testing.T) {
	testIncusRemoteEnvVar(t, false)
}

func TestAccProviderHTTPSOverridesHTTPRemote(t *testing.T) {
	testIncusRemoteEnvVar(t, true)
}

func testIncusRemoteEnvVar(t *testing.T, overrideAddress bool) {
	t.Helper()

	mock := newMockIncusOSServer(t)

	confDir := t.TempDir()
	serverCertsDir := filepath.Join(confDir, "servercerts")
	if err := os.MkdirAll(serverCertsDir, 0o700); err != nil {
		t.Fatalf("creating servercerts dir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(confDir, "client.crt"), []byte(mock.clientCertPEM), 0o600); err != nil {
		t.Fatalf("writing client.crt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(confDir, "client.key"), []byte(mock.clientKeyPEM), 0o600); err != nil {
		t.Fatalf("writing client.key: %v", err)
	}
	if err := os.WriteFile(filepath.Join(serverCertsDir, "node-01.crt"), []byte(mock.serverCertPEM), 0o600); err != nil {
		t.Fatalf("writing server cert: %v", err)
	}

	remoteAddress := mock.server.URL
	if overrideAddress {
		remoteAddress = "http://127.0.0.1:8443"
		t.Setenv("INCUSOS_ADDRESS", mock.server.URL)
	}

	configYAML := "default-remote: local\nremotes:\n  node-01:\n    addr: " + remoteAddress + "\n    protocol: incus\n    public: false\n"
	if err := os.WriteFile(filepath.Join(confDir, "config.yml"), []byte(configYAML), 0o600); err != nil {
		t.Fatalf("writing config.yml: %v", err)
	}

	// Inject INCUS_CONF and INCUS_REMOTE just like the Incus CLI.
	t.Setenv("INCUS_CONF", confDir)
	t.Setenv("INCUS_REMOTE", "node-01")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
provider "incusos" {}

data "incusos_server" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_server.this", "hostname", "incusos-node-1"),
					resource.TestCheckResourceAttr("data.incusos_server.this", "os_name", "IncusOS"),
				),
			},
		},
	})
}

func TestAccProviderIncusRemoteKeepAliveSocket(t *testing.T) {
	confDir := t.TempDir()
	keepaliveDir := filepath.Join(confDir, "keepalive")
	if err := os.MkdirAll(keepaliveDir, 0o700); err != nil {
		t.Fatalf("creating keepalive dir: %v", err)
	}

	sockPath := filepath.Join(keepaliveDir, "node-01.socket")
	lc := &net.ListenConfig{}
	ln, err := lc.Listen(context.Background(), "unix", sockPath)
	if err != nil {
		t.Fatalf("listening on keepalive socket: %v", err)
	}
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/os/1.0" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"type":        "sync",
					"status":      "Success",
					"status_code": 200,
					"metadata": map[string]any{
						"environment": map[string]any{
							"hostname":        "keepalive-node-1",
							"os_name":         "IncusOS",
							"system_is_ready": true,
						},
					},
				})
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	// Write an intentionally encrypted/unparseable client.key to verify the active
	// keepalive socket is used directly without reading or prompting for client.key.
	if err := os.WriteFile(filepath.Join(confDir, "client.key"), []byte("-----BEGIN OPENSSH PRIVATE KEY-----\ninvalid\n-----END OPENSSH PRIVATE KEY-----\n"), 0o600); err != nil {
		t.Fatalf("writing client.key: %v", err)
	}

	configYAML := "default-remote: node-01\nremotes:\n  node-01:\n    addr: https://192.0.2.10:8443\n    protocol: incus\n    keepalive: 300\n    public: false\n"
	if err := os.WriteFile(filepath.Join(confDir, "config.yml"), []byte(configYAML), 0o600); err != nil {
		t.Fatalf("writing config.yml: %v", err)
	}

	origPrompt := promptPassphraseFunc
	t.Cleanup(func() { promptPassphraseFunc = origPrompt })
	promptPassphraseFunc = func(filename string) (string, error) {
		t.Fatalf("unexpected passphrase prompt for %s when keepalive socket is active", filename)
		return "", nil
	}

	t.Setenv("INCUS_CONF", confDir)
	t.Setenv("INCUS_REMOTE", "node-01")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
provider "incusos" {}

data "incusos_server" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_server.this", "hostname", "keepalive-node-1"),
					resource.TestCheckResourceAttr("data.incusos_server.this", "os_name", "IncusOS"),
				),
			},
		},
	})
}

func TestAccProviderIncusRemoteEncryptedOpenSSHKey(t *testing.T) {
	mock := newMockIncusOSServer(t)

	block, _ := pem.Decode([]byte(mock.clientKeyPEM))
	if block == nil {
		t.Fatal("failed to decode mock client key PEM")
	}
	ecKey, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		t.Fatalf("parsing EC private key: %v", err)
	}

	const passphrase = "test-secret-passphrase"
	encBlock, err := ssh.MarshalPrivateKeyWithPassphrase(ecKey, "", []byte(passphrase))
	if err != nil {
		t.Fatalf("marshaling encrypted OpenSSH key: %v", err)
	}
	encKeyPEM := pem.EncodeToMemory(encBlock)

	confDir := t.TempDir()
	serverCertsDir := filepath.Join(confDir, "servercerts")
	if err := os.MkdirAll(serverCertsDir, 0o700); err != nil {
		t.Fatalf("creating servercerts dir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(confDir, "client.crt"), []byte(mock.clientCertPEM), 0o600); err != nil {
		t.Fatalf("writing client.crt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(confDir, "client.key"), encKeyPEM, 0o600); err != nil {
		t.Fatalf("writing encrypted client.key: %v", err)
	}
	if err := os.WriteFile(filepath.Join(serverCertsDir, "node-01.crt"), []byte(mock.serverCertPEM), 0o600); err != nil {
		t.Fatalf("writing server cert: %v", err)
	}

	configYAML := "default-remote: node-01\nremotes:\n  node-01:\n    addr: " + mock.server.URL + "\n    protocol: incus\n    public: false\n"
	if err := os.WriteFile(filepath.Join(confDir, "config.yml"), []byte(configYAML), 0o600); err != nil {
		t.Fatalf("writing config.yml: %v", err)
	}

	promptCount := 0
	origPrompt := promptPassphraseFunc
	t.Cleanup(func() { promptPassphraseFunc = origPrompt })
	promptPassphraseFunc = func(_ string) (string, error) {
		promptCount++
		return passphrase, nil
	}

	t.Setenv("INCUS_CONF", confDir)
	t.Setenv("INCUS_REMOTE", "node-01")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
provider "incusos" {}

data "incusos_server" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_server.this", "hostname", "incusos-node-1"),
					resource.TestCheckResourceAttr("data.incusos_server.this", "os_name", "IncusOS"),
				),
			},
		},
	})

	if promptCount == 0 {
		t.Fatal("expected passphrase prompt to be called for encrypted OpenSSH client.key")
	}
}

func TestAccSystemNetworkDefaultProviderConfirmationTimeout(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  dns = {
    hostname = "node-01"
  }
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "dns.hostname", "node-01"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "auto_confirm", "true"),
					resource.TestCheckNoResourceAttr("incusos_system_network.this", "confirmation_timeout"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  confirmation_timeout = "45s"

  dns = {
    hostname = "node-02"
  }
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "dns.hostname", "node-02"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "confirmation_timeout", "45s"),
				),
			},
		},
	})

	if mock.lastNetworkConfirmationTimeout != "45s" {
		t.Fatalf("expected last confirmation_timeout to be 45s, got %q", mock.lastNetworkConfirmationTimeout)
	}
	if mock.networkConfirmCount != 2 {
		t.Fatalf("expected 2 network confirmations, got %d", mock.networkConfirmCount)
	}
	if mock.networkPending {
		t.Fatalf("expected network configuration not to remain pending")
	}
}

func TestAccSystemNetworkConfirmationRetry(t *testing.T) {
	mock := newMockIncusOSServer(t)
	mock.networkConfirmFailCount = 2

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  dns = {
    hostname = "node-retry"
  }
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
    }
  ]
}
`,
				Check: resource.TestCheckResourceAttr("incusos_system_network.this", "dns.hostname", "node-retry"),
			},
		},
	})

	if mock.networkConfirmCount != 1 {
		t.Fatalf("expected 1 successful confirmation after retries, got %d", mock.networkConfirmCount)
	}
	if mock.networkPending {
		t.Fatalf("expected network configuration not to remain pending")
	}
}

func TestAccSystemNetworkDisableConfirmationAndDefaultConfirmationTimeout(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				// First apply sets default_confirmation_timeout while provider confirmation is disabled (0).
				// IncusOS does NOT enter pending state on this first PUT because the prior running config had none.
				Config: mock.providerBlockWithExtra("  network_confirmation_timeout = \"0\"\n") + `
resource "incusos_system_network" "this" {
  default_confirmation_timeout = "30s"

  dns = {
    hostname = "node-01"
  }
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
    }
  ]
}
`,
				Check: resource.TestCheckResourceAttr("incusos_system_network.this", "default_confirmation_timeout", "30s"),
			},
			{
				// Second apply: prior running config now has default_confirmation_timeout = "30s",
				// so IncusOS enters pending state even though confirmation_timeout is omitted,
				// and the provider must still confirm it.
				Config: mock.providerBlockWithExtra("  network_confirmation_timeout = \"0\"\n") + `
resource "incusos_system_network" "this" {
  default_confirmation_timeout = "30s"

  dns = {
    hostname = "node-02"
  }
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
    }
  ]
}
`,
				Check: resource.TestCheckResourceAttr("incusos_system_network.this", "dns.hostname", "node-02"),
			},
		},
	})

	if mock.networkConfirmCount != 1 {
		t.Fatalf("expected exactly 1 confirmation (on second apply only), got %d", mock.networkConfirmCount)
	}
	if mock.networkPending {
		t.Fatalf("expected network configuration not to remain pending")
	}
}

func TestAccSystemNetworkAutoConfirmFalse(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  auto_confirm = false

  dns = {
    hostname = "node-manual"
  }
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
    }
  ]
}
`,
				Check: resource.TestCheckResourceAttr("incusos_system_network.this", "auto_confirm", "false"),
			},
		},
	})

	if mock.networkConfirmCount != 0 {
		t.Fatalf("expected 0 confirmations when auto_confirm=false, got %d", mock.networkConfirmCount)
	}
	if !mock.networkPending {
		t.Fatalf("expected network configuration to remain pending when auto_confirm=false")
	}
}

func TestAccSystemNetworkConfirmationTimeoutEnvVar(t *testing.T) {
	mock := newMockIncusOSServer(t)
	t.Setenv("INCUSOS_NETWORK_CONFIRMATION_TIMEOUT", "90s")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  dns = {
    hostname = "node-env"
  }
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
    }
  ]
}
`,
				Check: resource.TestCheckResourceAttr("incusos_system_network.this", "dns.hostname", "node-env"),
			},
		},
	})

	if mock.lastNetworkConfirmationTimeout != "1m30s" {
		t.Fatalf("expected confirmation_timeout 1m30s from env var, got %q", mock.lastNetworkConfirmationTimeout)
	}
	if mock.networkConfirmCount != 1 {
		t.Fatalf("expected 1 confirmation, got %d", mock.networkConfirmCount)
	}
}

func TestAccDataSourceSystemSecurityPendingEnrollment(t *testing.T) {
	mock := newMockIncusOSServer(t)
	mock.security.State.SecureBootPendingEnrollment = &osapi.SystemSecuritySecureBootEnrollment{
		Type:          "db",
		Fingerprint:   "11:22:33:44:55:66",
		File:          "db_20261125.der",
		SignatureGUID: "12345678-1234-1234-1234-1234567890ab",
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_system_security" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_system_security.this", "secure_boot_pending_enrollment.type", "db"),
					resource.TestCheckResourceAttr("data.incusos_system_security.this", "secure_boot_pending_enrollment.fingerprint", "11:22:33:44:55:66"),
					resource.TestCheckResourceAttr("data.incusos_system_security.this", "secure_boot_pending_enrollment.file", "db_20261125.der"),
					resource.TestCheckResourceAttr("data.incusos_system_security.this", "secure_boot_pending_enrollment.signature_guid", "12345678-1234-1234-1234-1234567890ab"),
				),
			},
		},
	})
}

func TestAccApplicationIncus(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_application" "incus" {
  name = "incus"

  incus = {
    logging = {
      verbose = true
    }
    lxcfs = {
      load_average = true
    }
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_application.incus", "name", "incus"),
					resource.TestCheckResourceAttr("incusos_application.incus", "is_primary", "true"),
					resource.TestCheckResourceAttr("incusos_application.incus", "incus.logging.verbose", "true"),
					resource.TestCheckNoResourceAttr("incusos_application.incus", "incus.logging.debug"),
					resource.TestCheckResourceAttr("incusos_application.incus", "incus.lxcfs.load_average", "true"),
					resource.TestCheckNoResourceAttr("incusos_application.incus", "incus.lxcfs.cpu_shares"),
				),
			},
			{
				ResourceName:      "incusos_application.incus",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_application" "incus" {
  name                 = "incus"
  pin_current_versions = true

  incus = {
    logging = {
      debug   = true
      verbose = false
    }
    lxcfs = {
      cpu_shares   = true
      load_average = false
    }
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_application.incus", "pin_current_versions", "true"),
					resource.TestCheckResourceAttr("incusos_application.incus", "incus.logging.debug", "true"),
					resource.TestCheckResourceAttr("incusos_application.incus", "incus.logging.verbose", "false"),
					resource.TestCheckResourceAttr("incusos_application.incus", "incus.lxcfs.cpu_shares", "true"),
					resource.TestCheckResourceAttr("incusos_application.incus", "incus.lxcfs.load_average", "false"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_application" "incus" {
  name = "incus"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_application.incus", "pin_current_versions", "false"),
					resource.TestCheckNoResourceAttr("incusos_application.incus", "incus.logging.debug"),
					resource.TestCheckNoResourceAttr("incusos_application.incus", "incus.lxcfs.cpu_shares"),
				),
			},
		},
	})
}

func TestAccApplicationIncusInvalidName(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_application" "gpu" {
  name = "gpu-support"

  incus = {
    logging = {
      debug = true
    }
  }
}
`,
				ExpectError: regexp.MustCompile(`Invalid Incus application configuration`),
			},
		},
	})
}

func TestAccSystemUpdateSkipStartupCheck(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_update" "this" {
  channel            = "stable"
  check_frequency    = "6h"
  skip_startup_check = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_update.this", "skip_startup_check", "true"),
				),
			},
			{
				ResourceName:      "incusos_system_update.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_update" "this" {
  channel            = "stable"
  check_frequency    = "6h"
  skip_startup_check = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_update.this", "skip_startup_check", "false"),
				),
			},
		},
	})
}

func TestAccSystemUpdateStatusFields(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_update" "this" {
  channel         = "stable"
  check_frequency = "6h"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_update.this", "in_progress", "false"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "needs_reboot", "false"),
					resource.TestCheckNoResourceAttr("incusos_system_update.this", "os_status"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "application_status.%", "0"),
				),
			},
			{
				ResourceName:      "incusos_system_update.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					mock.mu.Lock()
					mock.update.State.InProgress = true
					mock.update.State.NeedsReboot = true
					mock.update.State.OSStatus = osapi.SystemUpdateStatusNeedsReboot
					mock.update.State.ApplicationStatus = map[string]osapi.SystemUpdateStatus{
						"incus":       osapi.SystemUpdateStatusUpToDate,
						"gpu-support": osapi.SystemUpdateStatusUpdatePending,
					}
					mock.mu.Unlock()
				},
				Config: mock.providerBlock() + `
resource "incusos_system_update" "this" {
  channel         = "stable"
  check_frequency = "12h"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_update.this", "in_progress", "true"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "needs_reboot", "true"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "os_status", "needs_reboot"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "application_status.%", "2"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "application_status.incus", "up_to_date"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "application_status.gpu-support", "update_pending"),
				),
			},
			{
				ResourceName:      "incusos_system_update.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					mock.mu.Lock()
					mock.update.State.InProgress = false
					mock.update.State.NeedsReboot = false
					mock.update.State.OSStatus = ""
					mock.update.State.ApplicationStatus = nil
					mock.mu.Unlock()
				},
				Config: mock.providerBlock() + `
resource "incusos_system_update" "this" {
  channel         = "stable"
  check_frequency = "12h"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_update.this", "in_progress", "false"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "needs_reboot", "false"),
					resource.TestCheckNoResourceAttr("incusos_system_update.this", "os_status"),
					resource.TestCheckResourceAttr("incusos_system_update.this", "application_status.%", "0"),
				),
			},
		},
	})
}

func TestAccServiceLVMSkipDiscards(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_service_lvm" "this" {
  enabled       = true
  system_id     = 1
  skip_discards = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_service_lvm.this", "system_id", "1"),
					resource.TestCheckResourceAttr("incusos_service_lvm.this", "skip_discards", "true"),
				),
			},
			{
				ResourceName:      "incusos_service_lvm.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_service_lvm" "this" {
  enabled       = true
  system_id     = 1
  skip_discards = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_service_lvm.this", "skip_discards", "false"),
				),
			},
		},
	})
}

func TestAccSystemSecurityTPMPendingReboot(t *testing.T) {
	mock := newMockIncusOSServer(t)
	mock.security.State.TPMStatus = osapi.TPMStatusPendingReboot

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_system_security" "this" {}
resource "incusos_system_security" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_system_security.this", "tpm_status", "pending reboot"),
					resource.TestCheckResourceAttr("incusos_system_security.this", "tpm_status", "pending reboot"),
				),
			},
		},
	})
}

func TestAccSystemPowerFrequencyBoosting(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  cpu_frequency_boosting = "disabled"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_frequency_boosting", "disabled"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_frequency_boosting_state", "disabled"),
				),
			},
			{
				ResourceName:      "incusos_system_power.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  cpu_frequency_boosting = "enabled"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_frequency_boosting", "enabled"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_frequency_boosting_state", "enabled"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("incusos_system_power.this", "cpu_frequency_boosting"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_frequency_boosting_state", "enabled"),
				),
			},
		},
	})
}

func TestAccSystemPowerFrequencyBoostingInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  cpu_frequency_boosting = "turbo"
}
`,
				ExpectError: regexp.MustCompile(`must be one of \[enabled, disabled\]`),
			},
		},
	})
}

func TestAccSystemNetworkLargeMTU(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      roles     = ["management"]
      mtu       = 9216
    }
  ]

  bonds = [
    {
      name    = "bond0"
      mode    = "802.3ad"
      members = ["00:11:22:33:44:66"]
      roles   = ["instances"]
      mtu     = 16384
    }
  ]

  vlans = [
    {
      name   = "vlan100"
      id     = 100
      parent = "enp1s0"
      mtu    = 9216
    }
  ]

  wireguard = [
    {
      name      = "wg0"
      addresses = ["10.0.0.1/24"]
      mtu       = 9216
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.mtu", "9216"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "bonds.0.mtu", "16384"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "vlans.0.mtu", "9216"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "wireguard.0.mtu", "9216"),
				),
			},
		},
	})
}

func TestAccSystemNetworkMTUValidation(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      mtu       = 16385
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be between 0 and 16384`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
    }
  ]

  vlans = [
    {
      name   = "vlan100"
      id     = 100
      parent = "enp1s0"
      mtu    = 9000
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`VLAN MTU 9000 cannot exceed parent "enp1s0" MTU 1500`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      mtu       = 1280
    }
  ]

  vlans = [
    {
      name   = "vlan100"
      id     = 100
      parent = "enp1s0"
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`VLAN default MTU 1500 cannot exceed parent "enp1s0" MTU 1280`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      mtu       = 1280
    }
  ]

  vlans = [
    {
      name   = "vlan100"
      id     = 100
      parent = "enp1s0"
      mtu    = 0
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`VLAN default MTU 1500 cannot exceed parent "enp1s0" MTU 1280`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      mtu       = 1280
    }
  ]

  vlans = [
    {
      name   = "vlan100"
      id     = 100
      parent = "enp1s0"
      mtu    = 1280
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.mtu", "1280"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "vlans.0.mtu", "1280"),
				),
			},
		},
	})
}

func TestAccSystemNetworkLinkLocalAddresses(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "mgmt"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["dhcp4", "slaac"]
      roles     = ["management"]
    },
    {
      name      = "uplink0"
      hwaddr    = "00:11:22:33:44:66"
      addresses = ["link-local6"]
    }
  ]

  bonds = [
    {
      name      = "bond0"
      mode      = "802.3ad"
      members   = ["00:11:22:33:44:77"]
      addresses = ["link-local4", "link-local6"]
    }
  ]

  vlans = [
    {
      name      = "vlan200"
      id        = 200
      parent    = "uplink0"
      addresses = ["link-local6"]
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.1.addresses.0", "link-local6"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "bonds.0.addresses.0", "link-local4"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "bonds.0.addresses.1", "link-local6"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "vlans.0.addresses.0", "link-local6"),
				),
			},
		},
	})
}

func TestAccSystemNetworkWireguardLinkLocalInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "mgmt"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["dhcp4"]
      roles     = ["management"]
    }
  ]

  wireguard = [
    {
      name      = "wg0"
      addresses = ["link-local6"]
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`WireGuard interfaces do not support "link-local6"`),
			},
		},
	})
}

func TestAccSystemNetworkLoopbacks(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  dns = {
    dns_over_tls = true
  }

  interfaces = [
    {
      name      = "uplink0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["link-local6"]
    }
  ]

  loopbacks = [
    {
      name      = "loopback"
      addresses = ["10.255.0.11/32", "2001:db8:b00b::11/128"]
      dns = {
        nameservers    = ["2001:db8:53::1", "192.0.2.53"]
        search_domains = ["example.org"]
      }
    },
    {
      name      = "anycast"
      addresses = ["192.0.2.53/32"]
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.#", "2"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.0.name", "loopback"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.0.addresses.0", "10.255.0.11/32"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.0.addresses.1", "2001:db8:b00b::11/128"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.0.dns.nameservers.0", "2001:db8:53::1"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.0.dns.nameservers.1", "192.0.2.53"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.0.dns.search_domains.0", "example.org"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.1.name", "anycast"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.1.addresses.0", "192.0.2.53/32"),
					resource.TestCheckNoResourceAttr("incusos_system_network.this", "loopbacks.1.dns"),
				),
			},
			{
				ResourceName:      "incusos_system_network.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "uplink0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
    }
  ]

  loopbacks = [
    {
      name      = "loopback"
      addresses = ["10.255.0.12/32"]
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.#", "1"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "loopbacks.0.addresses.0", "10.255.0.12/32"),
					resource.TestCheckNoResourceAttr("incusos_system_network.this", "loopbacks.0.dns"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "uplink0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("incusos_system_network.this", "loopbacks.#"),
				),
			},
		},
	})
}

func TestAccSystemNetworkLoopbacksValidation(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "lo"
      addresses = ["10.255.0.1/32"]
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`name "lo" is reserved`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "uplink"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["dhcp4"]
    }
  ]

  loopbacks = [
    {
      name      = "uplink"
      addresses = ["10.255.0.1/32"]
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`Duplicate interface/bond/vlan/wireguard/loopback name "uplink"`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = []
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must specify at least one /32 or /128 address`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = ["10.255.0.0/24"]
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be a /32 \(IPv4\) or /128 \(IPv6\) host\s+prefix`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = ["127.0.0.2/32"]
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`is reserved`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = ["fe80::1/128"]
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`is reserved`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = ["2001:db8::1/128"]
    },
    {
      name      = "anycast"
      addresses = ["2001:DB8:0::1/128"]
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`duplicates another configured loopback\s+address`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = ["10.255.0.1/32"]
      dns = {
        nameservers = ["ns1.example.org"]
      }
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be a valid IP address`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = ["10.255.0.1/32"]
      dns = {
        search_domains = ["a b"]
      }
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be non-empty and contain no\s+whitespace`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  loopbacks = [
    {
      name      = "loopback"
      addresses = ["10.255.0.1/32"]
      dns = {
        search_domains = ["a\rb"]
      }
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be non-empty and contain no\s+whitespace`),
			},
		},
	})
}

func TestAccServiceCephOSDTrimOnBoot(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_service_ceph" "this" {
  enabled          = true
  osd_trim_on_boot = true
  clusters = {
    ceph = {
      fsid     = "11111111-2222-3333-4444-555555555555"
      monitors = ["192.0.2.30:6789"]
    }
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_service_ceph.this", "enabled", "true"),
					resource.TestCheckResourceAttr("incusos_service_ceph.this", "osd_trim_on_boot", "true"),
					resource.TestCheckResourceAttr("incusos_service_ceph.this", "clusters.ceph.fsid", "11111111-2222-3333-4444-555555555555"),
				),
			},
			{
				ResourceName:      "incusos_service_ceph.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_service_ceph" "this" {
  enabled          = true
  osd_trim_on_boot = false
  clusters = {
    ceph = {
      fsid     = "11111111-2222-3333-4444-555555555555"
      monitors = ["192.0.2.30:6789"]
    }
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_service_ceph.this", "osd_trim_on_boot", "false"),
				),
			},
		},
	})
}

func TestAccServiceNVMEIOPolicyAndSubsystems(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_service_nvme" "this" {
  enabled   = true
  io_policy = "round-robin"
  targets = [
    {
      transport = "tcp"
      address   = "192.0.2.41"
      port      = 4420
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "enabled", "true"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "io_policy", "round-robin"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.#", "1"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.name", "nvme-subsys0"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.nqn", "nqn.2026-01.org.incusos:subsys0"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.io_policy", "round-robin"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.controllers.#", "1"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.controllers.0.name", "nvme0"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.controllers.0.transport", "tcp"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.controllers.0.state", "live"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.controllers.0.namespaces.0", "nvme0n1"),
				),
			},
			{
				ResourceName:      "incusos_service_nvme.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_service_nvme" "this" {
  enabled = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("incusos_service_nvme.this", "io_policy"),
					resource.TestCheckResourceAttr("incusos_service_nvme.this", "subsystems.0.io_policy", "queue-depth"),
				),
			},
		},
	})
}

func TestAccServiceNVMEIOPolicyInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_service_nvme" "this" {
  enabled   = true
  io_policy = "invalid"
}
`,
				ExpectError: regexp.MustCompile(`must be one of \[numa,\s+round-robin,\s+queue-depth\]`),
			},
		},
	})
}

func TestAccSystemKernelPerformanceTuning(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  cpu = {
    interrupt_balancing = true
  }
  memory = {
    numa_balancing        = "disabled"
    transparent_hugepages = "always"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "cpu.interrupt_balancing", "true"),
					resource.TestCheckNoResourceAttr("incusos_system_kernel.this", "cpu.disable_thermal_protection"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.numa_balancing", "disabled"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.transparent_hugepages", "always"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory_numa_balancing", "disabled"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory_transparent_hugepages", "always"),
				),
			},
			{
				ResourceName:      "incusos_system_kernel.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSystemKernelPerformanceTuningInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    numa_balancing = "auto"
  }
}
`,
				ExpectError: regexp.MustCompile(`must be one of \[enabled,\s+disabled\]`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    transparent_hugepages = "sometimes"
  }
}
`,
				ExpectError: regexp.MustCompile(`must be one of \[always,\s+madvise,\s+never\]`),
			},
		},
	})
}

func TestAccSystemKernelZFSQueueLimitsAndGPUMemoryLimit(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "96GiB"
  }
  zfs = {
    arc_max_size                = "16GiB"
    vdev_async_read_max_active  = 4
    vdev_async_write_max_active = 12
    vdev_sync_read_max_active   = 16
    vdev_sync_write_max_active  = 20
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.gpu_memory_limit", "96GiB"),
					resource.TestCheckNoResourceAttr("incusos_system_kernel.this", "memory.numa_balancing"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.arc_max_size", "16GiB"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_read_max_active", "4"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_write_max_active", "12"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_read_max_active", "16"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_write_max_active", "20"),
				),
			},
			{
				ResourceName:      "incusos_system_kernel.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "0"
  }
  zfs = {
    arc_max_size                = "0"
    vdev_async_read_max_active  = 1
    vdev_async_write_max_active = 2
    vdev_sync_read_max_active   = 10
    vdev_sync_write_max_active  = 10
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.gpu_memory_limit", "0"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.arc_max_size", "0"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_read_max_active", "1"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_write_max_active", "2"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_read_max_active", "10"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_write_max_active", "10"),
				),
			},
			{
				ResourceName:      "incusos_system_kernel.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    arc_max_size = "8GiB"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("incusos_system_kernel.this", "memory"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.arc_max_size", "8GiB"),
					resource.TestCheckNoResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_read_max_active"),
					resource.TestCheckNoResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_write_max_active"),
					resource.TestCheckNoResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_read_max_active"),
					resource.TestCheckNoResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_write_max_active"),
				),
			},
		},
	})
}

func TestAccSystemKernelZFSQueueLimitsAndGPUMemoryLimitInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "invalid"
  }
}
`,
				ExpectError: regexp.MustCompile(`non-negative byte size`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "-1GiB"
  }
}
`,
				ExpectError: regexp.MustCompile(`non-negative byte size`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    arc_max_size = "not-a-size"
  }
}
`,
				ExpectError: regexp.MustCompile(`non-negative byte size`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_async_read_max_active = 0
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 1 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_async_write_max_active = 1
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 2 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_sync_read_max_active = 9
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 10 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_sync_write_max_active = 9
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 10 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_sync_write_max_active = -5
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 10 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_async_read_max_active = 4294967300
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 1 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_async_write_max_active = 2147483648
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 2 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_sync_read_max_active = 4294967296
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 10 and 2147483647`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_sync_write_max_active = 2147483648
  }
}
`,
				ExpectError: regexp.MustCompile(`must be between 10 and 2147483647`),
			},
		},
	})

	mock.mu.Lock()
	putCount := mock.kernelPutCount
	mock.mu.Unlock()
	if putCount != 0 {
		t.Fatalf("expected invalid kernel configs to be rejected before PUT, got %d PUT calls", putCount)
	}
}

func TestSystemKernelZFSQueueLimitsToAPI32BitSafe(t *testing.T) {
	model := systemKernelModel{
		BlacklistModules: types.ListNull(types.StringType),
		ZFS: &systemKernelZFS{
			ARCMaxSize:              types.StringValue("8GiB"),
			VdevAsyncReadMaxActive:  types.Int64Value(math.MaxInt32),
			VdevAsyncWriteMaxActive: types.Int64Value(math.MaxInt32),
			VdevSyncReadMaxActive:   types.Int64Value(math.MaxInt32),
			VdevSyncWriteMaxActive:  types.Int64Value(math.MaxInt32),
		},
	}

	var diags diag.Diagnostics
	payload := model.toAPI(context.Background(), &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if payload.Config.ZFS == nil {
		t.Fatal("expected ZFS config in payload")
	}
	if payload.Config.ZFS.VdevAsyncReadMaxActive != math.MaxInt32 ||
		payload.Config.ZFS.VdevAsyncWriteMaxActive != math.MaxInt32 ||
		payload.Config.ZFS.VdevSyncReadMaxActive != math.MaxInt32 ||
		payload.Config.ZFS.VdevSyncWriteMaxActive != math.MaxInt32 {
		t.Fatalf("expected all ZFS queue depth limits to preserve %d, got %+v", math.MaxInt32, *payload.Config.ZFS)
	}
}

func TestAccSystemKernelZFSQueueLimitsUpperBound(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  zfs = {
    vdev_async_read_max_active  = 2147483647
    vdev_async_write_max_active = 2147483647
    vdev_sync_read_max_active   = 2147483647
    vdev_sync_write_max_active  = 2147483647
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_read_max_active", "2147483647"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_async_write_max_active", "2147483647"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_read_max_active", "2147483647"),
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.vdev_sync_write_max_active", "2147483647"),
				),
			},
			{
				ResourceName:      "incusos_system_kernel.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSystemKernelGPUMemoryLimitPageAndRAMSemantics(t *testing.T) {
	mock := newMockIncusOSServer(t)
	mock.mu.Lock()
	mock.kernelPageSize = 4096
	mock.kernelTotalRAM = 128 * 1024 * 1024 * 1024 // 128GiB
	mock.mu.Unlock()

	checkMockGPUPages := func(wantPages int64, wantRemoved bool) resource.TestCheckFunc {
		return func(_ *terraform.State) error {
			mock.mu.Lock()
			defer mock.mu.Unlock()
			if mock.kernelGPUMemoryPages != wantPages {
				return fmt.Errorf("expected mock GPU memory pages %d, got %d", wantPages, mock.kernelGPUMemoryPages)
			}
			if mock.kernelGPUMemoryConfRemoved != wantRemoved {
				return fmt.Errorf("expected mock GPU memory conf removed=%v, got %v", wantRemoved, mock.kernelGPUMemoryConfRemoved)
			}
			return nil
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				// Sub-page value ("1B") truncates to 0 pages and removes the modprobe override (kernel default).
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "1B"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.gpu_memory_limit", "1B"),
					checkMockGPUPages(0, true),
				),
			},
			{
				// Exact single host page ("4KiB") produces 1 page and writes the modprobe override.
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "4KiB"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.gpu_memory_limit", "4KiB"),
					checkMockGPUPages(1, false),
				),
			},
			{
				// "0" resets to 0 pages and removes the modprobe override.
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "0"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.gpu_memory_limit", "0"),
					checkMockGPUPages(0, true),
				),
			},
			{
				// Empty string resets to 0 pages and removes the modprobe override.
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = ""
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.gpu_memory_limit", ""),
					checkMockGPUPages(0, true),
				),
			},
			{
				// Value exceeding host physical RAM is rejected by the server.
				Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    gpu_memory_limit = "256GiB"
  }
}
`,
				ExpectError: regexp.MustCompile(`GPU memory limit cannot exceed the\s+system memory`),
			},
		},
	})
}

func TestAccSystemKernelLegacyServerCompatibility(t *testing.T) {
	t.Run("existing attributes succeed and update with unsupported new attribute fails with diagnostic", func(t *testing.T) {
		mock := newMockIncusOSServer(t)
		mock.mu.Lock()
		mock.legacyKernelAPI = true
		mock.mu.Unlock()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
			Steps: []resource.TestStep{
				{
					Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    numa_balancing = "disabled"
  }
  zfs = {
    arc_max_size = "8GiB"
  }
}
`,
					Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr("incusos_system_kernel.this", "memory.numa_balancing", "disabled"),
						resource.TestCheckResourceAttr("incusos_system_kernel.this", "zfs.arc_max_size", "8GiB"),
					),
				},
				{
					Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    numa_balancing = "disabled"
  }
  zfs = {
    arc_max_size               = "16GiB"
    vdev_async_read_max_active = 4
  }
}
`,
					ExpectError: regexp.MustCompile(`Unsupported System Kernel Attribute[\s\S]*zfs\.vdev_async_read_max_active`),
				},
			},
		})
	})

	t.Run("create with mixed existing and unsupported new attributes returns diagnostics", func(t *testing.T) {
		mock := newMockIncusOSServer(t)
		mock.mu.Lock()
		mock.legacyKernelAPI = true
		mock.mu.Unlock()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
			Steps: []resource.TestStep{
				{
					Config: mock.providerBlock() + `
resource "incusos_system_kernel" "this" {
  memory = {
    numa_balancing   = "disabled"
    gpu_memory_limit = "96GiB"
  }
  zfs = {
    arc_max_size               = "8GiB"
    vdev_sync_write_max_active = 16
  }
}
`,
					ExpectError: regexp.MustCompile(`Unsupported System Kernel Attribute[\s\S]*memory\.gpu_memory_limit`),
				},
			},
		})
	})
}

func TestAccSystemNetworkEthernetCoalesce(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      ethernet = {
        rx_coalesce = "0"
        tx_coalesce = "adaptive"
      }
    }
  ]
  bonds = [
    {
      name    = "bond0"
      mode    = "802.3ad"
      members = ["00:11:22:33:44:66"]
      ethernet = {
        rx_coalesce = "50"
        tx_coalesce = "100"
      }
    }
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.ethernet.rx_coalesce", "0"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "interfaces.0.ethernet.tx_coalesce", "adaptive"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "bonds.0.ethernet.rx_coalesce", "50"),
					resource.TestCheckResourceAttr("incusos_system_network.this", "bonds.0.ethernet.tx_coalesce", "100"),
				),
			},
		},
	})
}

func TestAccSystemNetworkEthernetCoalesceInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      ethernet = {
        rx_coalesce = "-5"
      }
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be a non-negative number of\s+microseconds or "adaptive"`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_network" "this" {
  interfaces = [
    {
      name      = "enp1s0"
      hwaddr    = "00:11:22:33:44:55"
      addresses = ["192.0.2.10/24"]
      ethernet = {
        tx_coalesce = "auto"
      }
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be a non-negative number of\s+microseconds or "adaptive"`),
			},
		},
	})
}

func TestAccSystemPowerIdleAndHaltPolling(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  cpu_max_idle_state = "C1"
  cpu_halt_polling   = "500"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_max_idle_state", "C1"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_max_idle_state_state", "C1"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_available_idle_states.#", "3"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_available_idle_states.0", "POLL"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_available_idle_states.1", "C1"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_available_idle_states.2", "C6"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_halt_polling", "500"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_halt_polling_state", "500"),
				),
			},
			{
				ResourceName:      "incusos_system_power.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  cpu_halt_polling = "0"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("incusos_system_power.this", "cpu_max_idle_state"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_halt_polling", "0"),
					resource.TestCheckResourceAttr("incusos_system_power.this", "cpu_halt_polling_state", "0"),
				),
			},
		},
	})
}

func TestAccSystemPowerHaltPollingInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  cpu_halt_polling = "10001"
}
`,
				ExpectError: regexp.MustCompile(`must be an integer between 0 and 10000`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_power" "this" {
  cpu_halt_polling = "-1"
}
`,
				ExpectError: regexp.MustCompile(`must be an integer between 0 and 10000`),
			},
		},
	})
}

func TestAccSystemStorageDeviceRulesAndDriveState(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  scrub_schedule = "0 4 * * 0"
  trim_schedule  = "0 4 * * 6"
  device_rules = [
    {
      match = {
        transport = "fc"
        vendor    = "DellEMC"
        model     = "PowerStore*"
      }
      write_cache = "write through"
      queue_depth = 64
    },
    {
      match = {
        wwn_prefix = "0x5000c500"
      }
      scheduler      = "mq-deadline"
      nr_requests    = 256
      max_sectors_kb = 512
    }
  ]
}

data "incusos_system_storage" "this" {
  depends_on = [incusos_system_storage.this]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.#", "2"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.0.match.transport", "fc"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.0.match.vendor", "DellEMC"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.0.match.model", "PowerStore*"),
					resource.TestCheckNoResourceAttr("incusos_system_storage.this", "device_rules.0.match.wwn_prefix"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.0.write_cache", "write through"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.0.queue_depth", "64"),
					resource.TestCheckNoResourceAttr("incusos_system_storage.this", "device_rules.0.scheduler"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.1.match.wwn_prefix", "0x5000c500"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.1.scheduler", "mq-deadline"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.1.nr_requests", "256"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.1.max_sectors_kb", "512"),

					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "device_rules.#", "2"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "device_rules.0.match.transport", "fc"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.transport", "nvme"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.scheduler", "none"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.write_cache", "write back"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.fua", "true"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.rotational", "false"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.rq_affinity", "2"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.nr_requests", "1023"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.max_sectors_kb", "1280"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.queue.queue_depth", "64"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.smart.enabled", "true"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.smart.passed", "true"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.smart.media_errors", "0"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.smart.crc_errors", "1"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.0.smart.unsafe_shutdowns", "3"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "drives.1.transport", "nvme-tcp"),
					resource.TestCheckNoResourceAttr("data.incusos_system_storage.this", "drives.1.queue.scheduler"),
					resource.TestCheckNoResourceAttr("data.incusos_system_storage.this", "drives.1.smart.enabled"),
				),
			},
			{
				ResourceName:      "incusos_system_storage.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSystemStorageDeviceRulesInvalid(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  device_rules = [
    {
      match       = {}
      write_cache = "write through"
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must set at least one match field`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  device_rules = [
    {
      match = {
        transport = "ide"
      }
      scheduler = "none"
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be one of \[fc,\s+iscsi,\s+nvme`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  device_rules = [
    {
      match = {
        vendor = "[unterminated"
      }
      scheduler = "none"
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`invalid shell pattern`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  device_rules = [
    {
      match = {
        transport = "nvme"
      }
      scheduler = "cfq"
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be one of \[none,\s+mq-deadline,\s+kyber,\s+bfq\]`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  device_rules = [
    {
      match = {
        transport = "nvme"
      }
      write_cache = "invalid"
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be one of \[write\s+back,\s+write\s+through\]`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  device_rules = [
    {
      match = {
        wwn_prefix = "0x"
      }
      write_cache = "write through"
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`non-empty WWN\s+prefix`),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  device_rules = [
    {
      match = {
        transport = "nvme"
      }
      queue_depth = -1
    }
  ]
}
`,
				ExpectError: regexp.MustCompile(`must be at least 0`),
			},
		},
	})
}

func TestAccSystemStorageDeviceRulesOmittedPreservesExisting(t *testing.T) {
	mock := newMockIncusOSServer(t)
	mock.mu.Lock()
	mock.storage.Config.DeviceRules = []osapi.SystemStorageDeviceRule{
		{
			Match: osapi.SystemStorageDeviceRuleMatch{
				Transport: "fc",
			},
			QueueDepth: 64,
		},
	}
	mock.mu.Unlock()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  scrub_schedule = "0 3 * * 0"
  trim_schedule  = "0 4 * * 0"
}

data "incusos_system_storage" "this" {
  depends_on = [incusos_system_storage.this]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_storage.this", "scrub_schedule", "0 3 * * 0"),
					resource.TestCheckNoResourceAttr("incusos_system_storage.this", "device_rules.#"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "device_rules.#", "1"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "device_rules.0.match.transport", "fc"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "device_rules.0.queue_depth", "64"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  scrub_schedule = "0 5 * * 0"
  trim_schedule  = "0 4 * * 0"
}

data "incusos_system_storage" "this" {
  depends_on = [incusos_system_storage.this]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_storage.this", "scrub_schedule", "0 5 * * 0"),
					resource.TestCheckNoResourceAttr("incusos_system_storage.this", "device_rules.#"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "device_rules.#", "1"),
				),
			},
			{
				Config: mock.providerBlock() + `
resource "incusos_system_storage" "this" {
  scrub_schedule = "0 5 * * 0"
  trim_schedule  = "0 4 * * 0"
  device_rules   = []
}

data "incusos_system_storage" "this" {
  depends_on = [incusos_system_storage.this]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.#", "0"),
					resource.TestCheckResourceAttr("data.incusos_system_storage.this", "device_rules.#", "0"),
				),
			},
		},
	})
}

func TestAccSystemStorageDeviceRulesCopyFromDataSource(t *testing.T) {
	mock := newMockIncusOSServer(t)
	mock.mu.Lock()
	mock.storage.Config.DeviceRules = []osapi.SystemStorageDeviceRule{
		{
			Match: osapi.SystemStorageDeviceRuleMatch{
				Transport: "fc",
			},
			QueueDepth: 64,
		},
	}
	mock.mu.Unlock()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_system_storage" "source" {}

resource "incusos_system_storage" "this" {
  scrub_schedule = "0 4 * * 0"
  trim_schedule  = "0 4 * * 6"
  device_rules   = data.incusos_system_storage.source.device_rules
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.#", "1"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.0.match.transport", "fc"),
					resource.TestCheckResourceAttr("incusos_system_storage.this", "device_rules.0.queue_depth", "64"),
					resource.TestCheckNoResourceAttr("incusos_system_storage.this", "device_rules.0.scheduler"),
					resource.TestCheckNoResourceAttr("incusos_system_storage.this", "device_rules.0.write_cache"),
				),
			},
		},
	})
}

func TestAccApplicationDataSourceNonIncus(t *testing.T) {
	mock := newMockIncusOSServer(t)
	restoredAt := time.Date(2026, 12, 18, 12, 30, 0, 0, time.UTC)

	gpuRaw, err := json.Marshal(osapi.Application{
		Config: osapi.ApplicationConfig{
			PinCurrentVersions: true,
		},
		State: osapi.ApplicationState{
			IsPrimary:         false,
			Initialized:       true,
			FriendlyVersion:   "570.124.04",
			Version:           "202612180000",
			AvailableVersions: []string{"202612100000", "202612180000"},
			LastRestored:      &restoredAt,
		},
	})
	if err != nil {
		t.Fatalf("marshal gpu-support: %v", err)
	}

	debugRaw, err := json.Marshal(osapi.Application{
		State: osapi.ApplicationState{
			IsPrimary:       false,
			Initialized:     true,
			FriendlyVersion: "1.0.0",
			Version:         "202612180000",
		},
	})
	if err != nil {
		t.Fatalf("marshal debug: %v", err)
	}

	incusCephRaw, err := json.Marshal(osapi.Application{
		Config: osapi.ApplicationConfig{
			PinCurrentVersions: true,
		},
		State: osapi.ApplicationState{
			IsPrimary:         false,
			Initialized:       true,
			FriendlyVersion:   "19.2.1 [202612180000]",
			Version:           "202612180000",
			AvailableVersions: []string{"202612180000"},
		},
	})
	if err != nil {
		t.Fatalf("marshal incus-ceph: %v", err)
	}

	incusLinstorRaw, err := json.Marshal(osapi.Application{
		State: osapi.ApplicationState{
			IsPrimary:         false,
			Initialized:       true,
			FriendlyVersion:   "1.30.0 [202612180000]",
			Version:           "202612180000",
			AvailableVersions: []string{"202612180000"},
		},
	})
	if err != nil {
		t.Fatalf("marshal incus-linstor: %v", err)
	}

	mock.mu.Lock()
	mock.applications["gpu-support"] = gpuRaw
	mock.applications["debug"] = debugRaw
	mock.applications["incus-ceph"] = incusCephRaw
	mock.applications["incus-linstor"] = incusLinstorRaw
	mock.mu.Unlock()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_application" "gpu" {
  name = "gpu-support"
}

data "incusos_application" "debug" {
  name = "debug"
}

data "incusos_application" "incus_ceph" {
  name = "incus-ceph"
}

data "incusos_application" "incus_linstor" {
  name = "incus-linstor"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "id", "gpu-support"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "name", "gpu-support"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "is_primary", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "initialized", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "friendly_version", "570.124.04"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "version", "202612180000"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "available_versions.#", "2"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "available_versions.0", "202612100000"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "available_versions.1", "202612180000"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "last_restored", "2026-12-18T12:30:00Z"),
					resource.TestCheckResourceAttr("data.incusos_application.gpu", "pin_current_versions", "true"),
					resource.TestCheckNoResourceAttr("data.incusos_application.gpu", "incus"),
					resource.TestCheckNoResourceAttr("data.incusos_application.gpu", "incus.logging.debug"),
					resource.TestCheckNoResourceAttr("data.incusos_application.gpu", "incus.services.ovn.deployed"),
					resource.TestCheckNoResourceAttr("data.incusos_application.gpu", "incus.services.reverse_proxy.deployed"),

					resource.TestCheckResourceAttr("data.incusos_application.debug", "id", "debug"),
					resource.TestCheckResourceAttr("data.incusos_application.debug", "name", "debug"),
					resource.TestCheckResourceAttr("data.incusos_application.debug", "available_versions.#", "0"),
					resource.TestCheckResourceAttr("data.incusos_application.debug", "pin_current_versions", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.debug", "last_restored"),
					resource.TestCheckNoResourceAttr("data.incusos_application.debug", "incus"),

					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "id", "incus-ceph"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "name", "incus-ceph"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "is_primary", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "initialized", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "friendly_version", "19.2.1 [202612180000]"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "version", "202612180000"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "available_versions.#", "1"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_ceph", "pin_current_versions", "true"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_ceph", "incus"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_ceph", "incus.services.ceph.deployed"),

					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "id", "incus-linstor"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "name", "incus-linstor"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "is_primary", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "initialized", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "friendly_version", "1.30.0 [202612180000]"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "version", "202612180000"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "available_versions.#", "1"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_linstor", "pin_current_versions", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_linstor", "incus"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_linstor", "incus.services.ovn.deployed"),
				),
			},
		},
	})
}

func TestAccApplicationDataSourceIncusDeployed(t *testing.T) {
	mock := newMockIncusOSServer(t)

	incusRaw, err := json.Marshal(osapi.ApplicationIncus{
		Config: osapi.ApplicationIncusConfig{
			ApplicationConfig: osapi.ApplicationConfig{
				PinCurrentVersions: true,
			},
			Logging: osapi.ApplicationIncusConfigLogging{
				Debug:   true,
				Verbose: true,
			},
			LXCFS: osapi.ApplicationIncusConfigLXCFS{
				CPUShares:   true,
				LoadAverage: true,
			},
		},
		State: osapi.ApplicationIncusState{
			ApplicationState: osapi.ApplicationState{
				IsPrimary:         true,
				Initialized:       true,
				FriendlyVersion:   "7.8.0 [202612190000]",
				Version:           "202612190000",
				AvailableVersions: []string{"202612010000", "202612190000"},
			},
			Services: osapi.ApplicationIncusStateServices{
				Ceph: osapi.ApplicationIncusStateServicesCeph{
					Deployed: true,
					Version:  "19.2.1",
					FSID:     "11111111-2222-3333-4444-555555555555",
					OSDs: []osapi.ApplicationIncusStateServicesCephOSD{
						{Host: "node-01", Device: "/dev/disk/by-id/nvme-osd-0"},
						{Host: "node-02", Device: "/dev/disk/by-id/nvme-osd-1"},
					},
				},
				OVN: osapi.ApplicationIncusStateServicesOVN{
					Deployed: true,
					Version:  "25.03.0",
				},
				ReverseProxy: osapi.ApplicationIncusStateServicesReverseProxy{
					Deployed: true,
					Version:  "3.3.4",
					Domain:   "incus.example.com",
					URL:      "https://incus.example.com",
				},
				SSO: osapi.ApplicationIncusStateServicesSSO{
					Deployed:             true,
					Version:              "1.2.3",
					URL:                  "https://sso.example.com",
					AdminEmail:           "admin@example.invalid",
					AdminInitialPassword: "test-only",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal incus: %v", err)
	}

	incusLTSRaw, err := json.Marshal(osapi.ApplicationIncus{
		Config: osapi.ApplicationIncusConfig{
			Logging: osapi.ApplicationIncusConfigLogging{
				Verbose: true,
			},
		},
		State: osapi.ApplicationIncusState{
			ApplicationState: osapi.ApplicationState{
				IsPrimary:         true,
				Initialized:       true,
				FriendlyVersion:   "7.0.5 [202612190000]",
				Version:           "202612190000",
				AvailableVersions: []string{"202612190000"},
			},
			Services: osapi.ApplicationIncusStateServices{
				OVN: osapi.ApplicationIncusStateServicesOVN{
					Deployed: true,
					Version:  "25.03.0",
				},
				ReverseProxy: osapi.ApplicationIncusStateServicesReverseProxy{
					Deployed: true,
					Version:  "3.3.4",
					URL:      "https://192-0-2-10.nip.io",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal incus-lts-7.0: %v", err)
	}

	mock.mu.Lock()
	mock.applications["incus"] = incusRaw
	mock.applications["incus-lts-7.0"] = incusLTSRaw
	mock.mu.Unlock()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_application" "incus" {
  name = "incus"
}

data "incusos_application" "incus_lts" {
  name = "incus-lts-7.0"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_application.incus", "id", "incus"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "name", "incus"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "is_primary", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "initialized", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "friendly_version", "7.8.0 [202612190000]"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "version", "202612190000"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "available_versions.#", "2"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "pin_current_versions", "true"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "last_restored"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.logging.debug", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.logging.verbose", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.lxcfs.cpu_shares", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.lxcfs.load_average", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.deployed", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.version", "19.2.1"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.fsid", "11111111-2222-3333-4444-555555555555"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.osds.#", "2"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.osds.0.host", "node-01"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.osds.0.device", "/dev/disk/by-id/nvme-osd-0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.osds.1.host", "node-02"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.osds.1.device", "/dev/disk/by-id/nvme-osd-1"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ovn.deployed", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ovn.version", "25.03.0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.deployed", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.version", "3.3.4"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.domain", "incus.example.com"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.url", "https://incus.example.com"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.sso.deployed", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.sso.version", "1.2.3"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.sso.url", "https://sso.example.com"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.sso.admin_email"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.sso.admin_initial_password"),

					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "id", "incus-lts-7.0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.logging.debug", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.logging.verbose", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.services.ceph.deployed", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_lts", "incus.services.ceph.version"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_lts", "incus.services.ceph.fsid"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.services.ceph.osds.#", "0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.services.ovn.deployed", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.services.ovn.version", "25.03.0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.services.reverse_proxy.deployed", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.services.reverse_proxy.version", "3.3.4"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_lts", "incus.services.reverse_proxy.domain"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_lts", "incus.services.reverse_proxy.url", "https://192-0-2-10.nip.io"),
				),
			},
		},
	})
}

func TestAccApplicationDataSourceLegacySSO(t *testing.T) {
	mock := newMockIncusOSServer(t)

	// Use raw JSON because marshaling the current API type always includes sso.
	mock.mu.Lock()
	mock.applications["incus-lts-7.0"] = json.RawMessage(`{"state":{"services":{"ovn":{"deployed":true}}}}`)
	mock.mu.Unlock()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_application" "legacy" {
  name = "incus-lts-7.0"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_application.legacy", "incus.services.ovn.deployed", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.legacy", "incus.services.sso.deployed", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.legacy", "incus.services.sso.version"),
					resource.TestCheckNoResourceAttr("data.incusos_application.legacy", "incus.services.sso.url"),
				),
			},
		},
	})
}

func TestAccApplicationDataSourceIncusUndeployed(t *testing.T) {
	mock := newMockIncusOSServer(t)

	// Upstream Ceph status can report a non-empty FSID with deployed=false while
	// cluster initialization is in progress before the first control container exists.
	initializingRaw, err := json.Marshal(osapi.ApplicationIncus{
		State: osapi.ApplicationIncusState{
			ApplicationState: osapi.ApplicationState{
				IsPrimary:         true,
				Initialized:       true,
				FriendlyVersion:   "7.0.5 [202612190000]",
				Version:           "202612190000",
				AvailableVersions: []string{"202612190000"},
			},
			Services: osapi.ApplicationIncusStateServices{
				Ceph: osapi.ApplicationIncusStateServicesCeph{
					Deployed: false,
					FSID:     "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal incus-lts-7.0: %v", err)
	}

	mock.mu.Lock()
	mock.applications["incus-lts-7.0"] = initializingRaw
	mock.mu.Unlock()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_application" "incus" {
  name = "incus"
}

data "incusos_application" "incus_initializing" {
  name = "incus-lts-7.0"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incusos_application.incus", "id", "incus"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "name", "incus"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "is_primary", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "initialized", "true"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "pin_current_versions", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "last_restored"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.logging.debug", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.logging.verbose", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.lxcfs.cpu_shares", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.lxcfs.load_average", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.deployed", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.ceph.version"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.ceph.fsid"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ceph.osds.#", "0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.ovn.deployed", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.ovn.version"),
					resource.TestCheckResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.deployed", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.version"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.domain"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus", "incus.services.reverse_proxy.url"),

					resource.TestCheckResourceAttr("data.incusos_application.incus_initializing", "id", "incus-lts-7.0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_initializing", "incus.services.ceph.deployed", "false"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_initializing", "incus.services.ceph.fsid", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_initializing", "incus.services.ceph.version"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_initializing", "incus.services.ceph.osds.#", "0"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_initializing", "incus.services.ovn.deployed", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_initializing", "incus.services.ovn.version"),
					resource.TestCheckResourceAttr("data.incusos_application.incus_initializing", "incus.services.reverse_proxy.deployed", "false"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_initializing", "incus.services.reverse_proxy.version"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_initializing", "incus.services.reverse_proxy.domain"),
					resource.TestCheckNoResourceAttr("data.incusos_application.incus_initializing", "incus.services.reverse_proxy.url"),
				),
			},
		},
	})
}

func TestAccApplicationDataSourceErrors(t *testing.T) {
	mock := newMockIncusOSServer(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: mock.providerBlock() + `
data "incusos_application" "missing" {
  name = "nonexistent"
}
`,
				ExpectError: regexp.MustCompile(`application not found`),
			},
			{
				Config: mock.providerBlock() + `
data "incusos_application" "empty" {
  name = "   "
}
`,
				ExpectError: regexp.MustCompile(`must not be empty or whitespace`),
			},
		},
	})
}

func TestResolveIncusRemoteRejectsHTTP(t *testing.T) {
	dir := t.TempDir()
	const config = `remotes:
  node-01:
    addr: http://127.0.0.1:8443
    protocol: incus
`
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := resolveIncusRemote(t.Context(), dir, "node-01", "", false, false, false, false)
	if err == nil || !strings.Contains(err.Error(), "requires an HTTPS remote") {
		t.Fatalf("expected HTTPS requirement error, got %v", err)
	}
}
