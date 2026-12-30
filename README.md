# Terraform Provider for netcup

[![Release](https://img.shields.io/github/v/release/hornc-greedy/terraform-provider-netcup?sort=semver)](https://github.com/hornc-greedy/terraform-provider-netcup/releases)
[![Terraform Registry](https://img.shields.io/badge/Terraform%20Registry-844FBA?logo=terraform&logoColor=white)](https://registry.terraform.io/providers/hornc-greedy/netcup/latest)
[![Tests](https://github.com/hornc-greedy/terraform-provider-netcup/actions/workflows/test.yml/badge.svg)](https://github.com/hornc-greedy/terraform-provider-netcup/actions/workflows/test.yml)
[![License: MPL-2.0](https://img.shields.io/github/license/hornc-greedy/terraform-provider-netcup)](LICENSE)
[![Mentioned in Awesome Terraform](https://awesome.re/mentioned-badge-flat.svg)](https://github.com/shuaibiyy/awesome-tf)

A [Terraform](https://www.terraform.io) provider for [netcup](https://www.netcup.com/),
built on the [Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework).
It manages DNS records and zones, VPS and root servers, reverse DNS (rDNS),
firewalls, snapshots, VLANs and failover IPs.

DNS works for domains on the classic CCP DNS and for domains on CloudDNS, also
side by side in one configuration. The provider is also listed in the
[OpenTofu Registry](https://search.opentofu.org/provider/hornc-greedy/netcup/latest).

It covers all three netcup APIs:

- **CCP API** (DomainWebservice, JSON) for CCP DNS: records and zones
- **netcup API** (bearer API key) for CloudDNS: records, revisions and ACME
  challenges
- **SCP REST API** (OAuth 2.0) for servers and the objects around them, see
  [Objects](#objects)

## Highlights

- **CCP DNS and CloudDNS:** domains on both are supported, and the
  [migration guide](docs/guides/migrate-to-clouddns.md) moves a domain to
  CloudDNS without recreating its records.
- **The whole SCP REST API:** every operation that manages something maps to a
  resource, data source, ephemeral resource or action, see the
  [API coverage guide](docs/guides/api-coverage.md).
- **Actions and secrets:** one-off operations such as reinstalling or reverting
  a snapshot are Terraform actions. Passwords are write-only attributes, and the
  rescue password and download links come from ephemeral resources, so secrets
  stay out of state.
- **Uploads:** `netcup_user_image` and `netcup_user_iso` upload files in parts
  and replace them when `source_hash` changes.
- **Tested:** real Terraform runs against a mock that checks SCP and netcup API
  requests and responses against netcup's OpenAPI specifications, and v1.2.0
  passed live tests on a netcup VPS. Where netcup behaves differently than
  documented, the provider follows netcup, for example it shuts a server down
  to activate the rescue system.

## Guides

- [Getting started](docs/guides/getting-started.md): manage a server you already
  have, with its DNS records, reverse DNS and firewall
- [SCP authentication](docs/guides/scp-authentication.md): get, keep and revoke
  the refresh token for the SCP REST API
- [Moving a domain to CloudDNS](docs/guides/migrate-to-clouddns.md): move from
  the classic CCP DNS without recreating the records
- [API coverage](docs/guides/api-coverage.md): every API operation with its
  Terraform object
- [How the provider is built and tested](https://c-horn.de/posts/a-terraform-provider-for-netcup/):
  blog post about the three netcup APIs and the tests against a mock

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.0
  - ephemeral resources need 1.10, write-only attributes 1.11, actions 1.14
- [Go](https://go.dev/doc/install) >= 1.27 (to build the provider)

## Using the Provider

```hcl
terraform {
  required_providers {
    netcup = {
      source  = "hornc-greedy/netcup"
      version = "~> 1.3"
    }
  }
}

provider "netcup" {
  # CCP API, only needed for the netcup_dns_* objects.
  customer_number = var.netcup_customer_number
  api_key         = var.netcup_api_key
  api_password    = var.netcup_api_password

  # SCP REST API, only needed for servers and the other SCP objects.
  scp_refresh_token = var.netcup_scp_refresh_token

  # netcup API, only needed for the netcup_clouddns_* objects.
  clouddns_api_key = var.netcup_clouddns_api_key
}

# A domain on CCP DNS.
resource "netcup_dns_record" "www" {
  domain      = "example.com"
  hostname    = "www"
  type        = "A"
  destination = "203.0.113.10"
}

# A domain on CloudDNS.
data "netcup_clouddns_domain" "example" {
  fqdn = "example.net"
}

resource "netcup_clouddns_record" "www" {
  domain_id = data.netcup_clouddns_domain.example.id
  name      = "www"
  type      = "A"
  rdata     = "203.0.113.10"
  ttl       = 300
}

resource "netcup_reverse_dns" "mail" {
  ip       = "203.0.113.10"
  hostname = "mail.example.com"
}
```

Declare these variables with `sensitive = true` and, with Terraform 1.10 or
newer, `ephemeral = true`, which keeps them out of plan files. The APIs use
**independent credentials**, so configure only what you need. The credentials
can also come from the environment: `NETCUP_CUSTOMER_NUMBER`, `NETCUP_API_KEY`
and `NETCUP_API_PASSWORD` for the CCP API, `NETCUP_SCP_REFRESH_TOKEN` for the SCP
REST API and `NETCUP_CLOUDDNS_API_KEY` for the netcup API.

Every resource supports `terraform import` and, with Terraform 1.5 or newer,
`import` blocks. The
[documentation on the Terraform Registry](https://registry.terraform.io/providers/hornc-greedy/netcup/latest/docs)
lists every object, and for each resource its import ID.

### Authentication

Create the CCP API key and API password in the CCP under **Master Data > API**.
The API password is not your login password. The API key of the netcup API for
CloudDNS is created on the same page.

The SCP REST API needs an offline refresh token, see the
[SCP authentication guide](docs/guides/scp-authentication.md).

### Objects

| Category | Resources | Data sources | Ephemeral | Actions |
|---|---|---|---|---|
| CCP DNS | `netcup_dns_record`, `netcup_dns_zone` | `netcup_dns_records` |  |  |
| CloudDNS | `netcup_clouddns_record`, `netcup_clouddns_acme_challenge` | `netcup_clouddns_record`, `netcup_clouddns_domain`, `netcup_clouddns_domains`, `netcup_clouddns_records`, `netcup_clouddns_revision`, `netcup_clouddns_revisions`, `netcup_clouddns_record_types`, `netcup_clouddns_acme_challenges` |  |  |
| Servers | `netcup_server_settings` | `netcup_servers`, `netcup_server`, `netcup_server_guest_agent`, `netcup_server_guest_agent_status` |  | `netcup_server_state` |
| Disks | `netcup_server_disk_driver` | `netcup_server_disks`, `netcup_server_disk`, `netcup_server_disk_supported_drivers` |  | `netcup_server_disk_format`, `netcup_server_storage_optimization` |
| Images, ISO and rescue | `netcup_server_iso`, `netcup_server_rescue_system` | `netcup_server_iso`, `netcup_server_image_flavours`, `netcup_server_iso_images` | `netcup_server_rescue_system`, `netcup_server_gpu_driver` | `netcup_server_image_setup`, `netcup_server_user_image_setup` |
| Interfaces and reverse DNS | `netcup_server_interface`, `netcup_reverse_dns` | `netcup_server_interface`, `netcup_reverse_dns`, `netcup_server_interfaces` |  |  |
| Metrics and logs |  | `netcup_server_metrics_cpu`, `netcup_server_metrics_disk`, `netcup_server_metrics_network`, `netcup_server_metrics_network_packet`, `netcup_server_logs` |  |  |
| Snapshots | `netcup_server_snapshot` | `netcup_server_snapshot`, `netcup_server_snapshots`, `netcup_server_snapshot_dryrun` | `netcup_server_snapshot_download` | `netcup_server_snapshot_revert`, `netcup_server_snapshot_export` |
| Firewall | `netcup_firewall_policy`, `netcup_server_firewall` | `netcup_server_firewall`, `netcup_firewall_policies` |  | `netcup_server_firewall_reapply`, `netcup_server_firewall_restore_copied_policies` |
| Failover IPs | `netcup_failover_ip_route` | `netcup_failover_ips` |  |  |
| VLANs | `netcup_user_vlan` | `netcup_user_vlan`, `netcup_vlan`, `netcup_user_vlans` |  |  |
| User and SSH keys | `netcup_user`, `netcup_ssh_key` | `netcup_user`, `netcup_user_logs`, `netcup_ssh_keys` |  |  |
| Uploads | `netcup_user_image`, `netcup_user_iso` | `netcup_user_images`, `netcup_user_isos` | `netcup_user_image_download`, `netcup_user_iso_download` |  |
| Tasks and maintenance |  | `netcup_task`, `netcup_tasks`, `netcup_maintenance` (deprecated, removed in 2.0.0) |  | `netcup_task_cancel` |

The [API coverage guide](docs/guides/api-coverage.md) maps every API operation to
its object and names how it was tested.

### Actions

One-off operations are [Terraform actions](https://developer.hashicorp.com/terraform/language/invoke-actions)
and need Terraform 1.14 or newer. OpenTofu does not support actions, see
[opentofu#3309](https://github.com/opentofu/opentofu/issues/3309). They run with
`terraform apply -invoke=action.<type>.<name>` or through `action_trigger`.

| Action | Effect |
|---|---|
| `netcup_server_image_setup`, `netcup_server_user_image_setup` | installs an image, **all data on the disk is lost** |
| `netcup_server_disk_format` | formats a disk of a stopped server, **all data on it is lost** |
| `netcup_server_snapshot_revert` | reverts to a snapshot, **later changes are lost** |
| `netcup_server_snapshot_export` | exports an offline snapshot, netcup includes one export per server |
| `netcup_server_storage_optimization` | optimizes the storage |
| `netcup_server_state` | changes the power state once, e.g. a restart |
| `netcup_server_firewall_reapply` | applies the firewall of an interface again |
| `netcup_server_firewall_restore_copied_policies` | restores the copied policies of an interface |
| `netcup_task_cancel` | asks netcup to cancel a task |

## Notes and limitations

- **TTL** is a zone setting at netcup (`updateDnsZone`), managed with
  `netcup_dns_zone` rather than per record.
- netcup may normalize values such as trailing dots of `CNAME` and `MX` targets
  or `TXT` quoting. If a diff persists, write the value exactly as netcup stores
  it.
- **Reverse DNS** runs over the SCP REST API, not a DNS API, and the IP must
  belong to one of your servers.
- **Domain registration and contacts** need reseller-only CCP functions and are
  not implemented.
- A domain has either the **DNS** tab in the CCP and uses the `netcup_dns_*`
  objects, or the **CloudDNS** tab and uses the `netcup_clouddns_*` objects.
- The CCP API can report a domain on CloudDNS as an empty zone. See the
  [migration guide](docs/guides/migrate-to-clouddns.md) before applying a plan
  that creates its records again.
- These assumptions of the `netcup_clouddns_*` objects are not in the
  specification:
  - netcup marks the served revision with the state `active`.
  - A changeset with `strict` applies `delete` before `create`, so a TTL change
    can send the same record in both lists.
  - If netcup stores `rdata` in another form, apply fails with a message naming
    it.
  - netcup finds the record to delete by name, type and `rdata`. For an imported
    record without a TTL the provider sends a TTL of 1.

## Developing the Provider

[CONTRIBUTING.md](CONTRIBUTING.md) explains how to report bugs and open pull
requests. Report vulnerabilities privately, see [SECURITY.md](SECURITY.md).

Building needs [Go](https://go.dev/doc/install), linting
[golangci-lint](https://golangci-lint.run/) v2 (CI uses v2.15.0) with the config
in `.golangci.yml`.

```shell
make build      # compile
make test       # unit tests
make lint       # golangci-lint
make generate   # regenerate docs/
```

The docs under `docs/` are published to the Terraform Registry. They are
generated from the schema descriptions and `examples/` with
[tfplugindocs](https://github.com/hashicorp/terraform-plugin-docs), so run
`make generate` after changing a schema or an example.

### Tests

Acceptance tests run against a mock of the netcup APIs in `internal/mockapi`. It
keeps state, checks SCP and netcup API requests and responses against the OpenAPI
specifications in `internal/mockapi/spec`, checks CCP requests against the CCP
function list and needs no credentials.

```shell
make testmock
```

A mock proves that the provider follows the specification, not that netcup does.
Live tests against the real API therefore exist as well and create **real**
resources.

```shell
make testlive
```

**Never point these tests at a production server.** Use a netcup account of its
own if you can, because its token cannot reach your other servers. Every test
with the token, except the server list, fails unless the nickname of every server
of the account starts with `netcup-provider-live-test`. Set these nicknames
yourself.

The tests ignore your normal `NETCUP_*` credentials and only read `NETCUP_TEST_*`
variables. Each test is skipped unless all of its variables are set.

| Variables | Tests | Effect |
|---|---|---|
| `NETCUP_TEST_SCP_REFRESH_TOKEN` | SSH keys, firewall policies | they are created and deleted |
| the token | server list | none, it only reads |
| the token | account data sources | none, they only read |
| the token and `NETCUP_TEST_SERVER_ID` | server data sources | none, they only read |
| the token and `NETCUP_TEST_SERVER_ID` | server | an offline snapshot of `vda` restarts the server, policies are assigned to the first interface and removed again, nickname and autostart are set |
| the token and `NETCUP_TEST_SERVER_ID` | rescue system, ISO, disk driver, vsock, root password | the server restarts into the rescue system and back, an ISO is attached and detached, the disk driver changes and changes back, the server is shut down, its vsock device is attached and detached, it gets a random root password nobody learns and starts again |
| the token | user, uploaded images and ISOs | language, time zone and `show_nickname` of the user change and its API IP login restrictions are cleared, small files are uploaded, replaced and deleted, a download link is fetched |
| the token and `NETCUP_TEST_SERVER_ID` | actions | the server is shut down and started, its firewall is applied again and its copied firewall policies are restored, netcup is asked to cancel a finished task, which it ignores, the storage is optimized, an offline snapshot is taken and reverted, the disk is formatted and Debian is installed, **all data of the server is lost** |
| the token, the server, `NETCUP_TEST_SNAPSHOT_EXPORT=1` | snapshot export | uses the one export netcup includes per server, further ones cost money |
| the token, the server, `NETCUP_TEST_USER_IMAGE` | user image setup | the image file is uploaded and installed on the server |
| the token, the server, `NETCUP_TEST_RDNS_DOMAIN` and `NETCUP_TEST_RDNS_IPV4` or `NETCUP_TEST_RDNS_IPV6` | reverse DNS | the PTR of each given IP, which must belong to the server, is set, changed and deleted |
| the token, the server, `NETCUP_TEST_FAILOVER_IP_ID` | failover route | the unrouted IPv4 failover IP stays routed to the server |
| `NETCUP_TEST_CLOUDDNS_API_KEY` | CloudDNS data sources | none, they only read |
| `NETCUP_TEST_CLOUDDNS_API_KEY`, `NETCUP_TEST_CLOUDDNS_DOMAIN` | CloudDNS records, ACME challenges | a record is created, its TTL changed and it is deleted, a challenge is created and deleted |
| `NETCUP_TEST_CUSTOMER_NUMBER`, `NETCUP_TEST_API_KEY`, `NETCUP_TEST_API_PASSWORD`, `NETCUP_TEST_DOMAIN` | CCP DNS | a record is created, changed and deleted, the zone TTL is set to 3600, then to 86400 and stays there |

v1.2.0 passed these tests against a netcup VPS in an account of its own, also
with `NETCUP_TEST_SNAPSHOT_EXPORT=1` and a user image. v1.4.0 passed them again,
without the snapshot export and reverse DNS for IPv6. These objects ran against
the mock alone:

- the failover route, `netcup_vlan`, `netcup_user_vlan`, `netcup_server_interface`
  and the GPU driver, which need a failover IP, a VLAN or a GPU server
- the `netcup_clouddns_*` objects other than `netcup_clouddns_domains` and
  `netcup_clouddns_record_types`, which need a domain on CloudDNS

### Trying a local build

To try a local build against the real API, run `go install .` and point
Terraform at your `GOBIN`, by default `~/go/bin`, with a `dev_overrides` block in
`~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "hornc-greedy/netcup" = "<GOBIN>"
  }
  direct {}
}
```

## License

[MPL-2.0](LICENSE)
