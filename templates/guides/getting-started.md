---
page_title: "Getting started with the netcup Terraform provider"
subcategory: ""
description: |-
  How to manage an existing netcup server with its firewall, reverse DNS and DNS records.
---

# Getting started

This guide takes a server you already have at netcup and manages its settings,
its firewall, its reverse DNS and the DNS records that point to it. The provider
cannot order servers or domains.

## Credentials

The server needs an SCP refresh token, see
[SCP authentication](scp-authentication.md). The DNS records need the
credentials of the service that has the domain. The CCP shows which one it is, a
domain has either the **DNS** tab or the **CloudDNS** tab. The credentials for
both are created in the CCP under **Master Data > API**.

Pass the credentials through the environment, so they stay out of the
configuration:

```shell
export NETCUP_SCP_REFRESH_TOKEN='...'

# For a domain with the DNS tab.
export NETCUP_CUSTOMER_NUMBER='...'
export NETCUP_API_KEY='...'
export NETCUP_API_PASSWORD='...'

# For a domain with the CloudDNS tab.
export NETCUP_CLOUDDNS_API_KEY='...'
```

## Find the server

```terraform
terraform {
  required_providers {
    netcup = {
      source  = "hornc-greedy/netcup"
      version = "~> 1.4"
    }
  }
}

provider "netcup" {}

data "netcup_servers" "all" {}

output "servers" {
  value = { for s in data.netcup_servers.all.servers : s.id => s.name }
}
```

`terraform init` and `terraform apply` list the ids of your servers. This only
reads.

## Manage the server

Replace the id, the domain and the hostname:

```terraform
locals {
  server_id = 12345
  domain    = "example.com"
  hostname  = "web.example.com"

  ipv4 = data.netcup_server.web.ipv4_addresses[0].ip
  # The first address of the IPv6 network. Use the one your server has.
  ipv6 = cidrhost("${data.netcup_server.web.ipv6_addresses[0].network_prefix}/${data.netcup_server.web.ipv6_addresses[0].network_prefix_length}", 1)
}

data "netcup_server" "web" {
  id = local.server_id
}

resource "netcup_server_settings" "web" {
  server_id = local.server_id
  nickname  = "web"
  autostart = true
}

resource "netcup_reverse_dns" "ipv4" {
  ip       = local.ipv4
  hostname = local.hostname
}

resource "netcup_reverse_dns" "ipv6" {
  ip       = local.ipv6
  hostname = local.hostname
}
```

For a domain with the **DNS** tab, add:

```terraform
resource "netcup_dns_record" "ipv4" {
  domain      = local.domain
  hostname    = "web"
  type        = "A"
  destination = local.ipv4
}

resource "netcup_dns_record" "ipv6" {
  domain      = local.domain
  hostname    = "web"
  type        = "AAAA"
  destination = local.ipv6
}
```

For a domain with the **CloudDNS** tab, add this instead:

```terraform
data "netcup_clouddns_domain" "web" {
  fqdn = local.domain
}

resource "netcup_clouddns_record" "ipv4" {
  domain_id = data.netcup_clouddns_domain.web.id
  name      = "web"
  type      = "A"
  rdata     = local.ipv4
  ttl       = 300
}

resource "netcup_clouddns_record" "ipv6" {
  domain_id = data.netcup_clouddns_domain.web.id
  name      = "web"
  type      = "AAAA"
  rdata     = local.ipv6
  ttl       = 300
}
```

Records that already exist need an
[import](https://developer.hashicorp.com/terraform/language/import) first. The
page of each resource has its import id.

## Add a firewall

~> **Warning:** `netcup_server_firewall` replaces the policies of the interface
and removes its copied policies, unless `keep_copied_policies` is `true`. A
policy without a rule for SSH can lock you out of the server.

```terraform
resource "netcup_firewall_policy" "web" {
  name = "web"

  rule {
    action            = "ACCEPT"
    protocol          = "TCP"
    direction         = "INGRESS"
    destination_ports = "22"
    description       = "SSH"
  }

  rule {
    action            = "ACCEPT"
    protocol          = "TCP"
    direction         = "INGRESS"
    destination_ports = "443"
    description       = "HTTPS"
  }
}

resource "netcup_server_firewall" "web" {
  server_id = local.server_id
  # The public interface, the only one outside a VLAN.
  mac        = one([for i in data.netcup_server.web.server_live_info.interfaces : i.mac if !i.vlan_interface])
  policy_ids = [netcup_firewall_policy.web.id]
}
```

A rule without `sources` applies to every IPv4 and IPv6 address. The
[`netcup_server_firewall`](../data-sources/server_firewall.md) data source
shows with `ingress_implicit_rule` and `egress_implicit_rule` what happens to
traffic no rule matches.

## Install SSH keys

`netcup_ssh_key` stores a key in the SCP account. netcup installs it only
together with an image, through `ssh_key_ids` of the
[`netcup_server_image_setup`](../actions/server_image_setup.md) action. That
action deletes all data on the disk, so it does not add a key to a server in use.
