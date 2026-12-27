# Changelog

## 0.7.0

New resources:
- `hiok_disk`, `hiok_network_interface` — both can move between machines without being made anew.
- `hiok_network_security_group`, `hiok_network_security_association`, `hiok_private_endpoint`.
- `hiok_mesh_network`, `hiok_vpn_connection`, `hiok_ovs_bridge`, `hiok_vxlan_tunnel`.
- `hiok_ai_suite`, `hiok_ai_key`, `hiok_ai_connection`, `hiok_ai_guardrail`, `hiok_ai_deployment`.
- `hiok_marketplace_deployment`, `hiok_resource_lock`, `hiok_cost_alert`.

Managed databases: `backup_retention_days`, `backup_every_hours` and `restore_from_backup_id` on
`hiok_postgres_database` and `hiok_mysql_database`.

More options on `hiok_servicebus_queue`, `hiok_event_stream`, `hiok_event_subscription`,
`hiok_kubernetes_cluster`, `hiok_storage_queue`, `hiok_storage_table` and `hiok_vm_snapshot`.

Changed:
- Destroying a `hiok_virtual_machine` now removes its operating system disk and the network interface made with it;
  they used to stay behind and cost money. `keep_os_disk_on_destroy = true` keeps the disk.
- `hiok_public_ip` takes `vm_name`, the way every customer gets an address. It only worked for administrators.

Removed:
- `hiok_sqlserver_database`: HIOK no longer offers managed SQL Server.

Fixed:
- Caches, registries, MySQL servers and stream jobs that somebody deleted elsewhere are noticed and made again.
- `hiok_storage_container` and `hiok_id_member` no longer send fields the update does not take.

## 0.6.0

Private DNS:
- `hiok_private_dns_zone` — a zone (e.g. corp.internal) whose names resolve only inside
  the virtual networks it is linked to.
- `hiok_private_dns_record` — A, AAAA, CNAME, TXT, MX and SRV records.
- `hiok_private_dns_link` — links a zone to a virtual network in any region; with
  `auto_registration` every machine on the network is reachable as `<machine>.<zone>`.

## 0.5.0

HIOK ID as code:
- `hiok_service_principal` — role, allowed IP ranges, on/off; client ID and secret
  (the secret only from creation) for pipelines.
- `hiok_app_registration` — "Sign in with HIOK" (OpenID Connect) for your own apps.
- `hiok_id_group` — a role for everyone in it; `hiok_id_group_member` adds a person or
  a service principal.
- `hiok_id_member` — invite someone by email with a role.

## 0.4.1

- `hiok_integration`: `jira_issue_type` no longer defaults to "Task" on Slack and
  webhook integrations, which showed as a change on the first plan after an import.

## 0.4.0

- New resource `hiok_integration`: Slack channels, Jira projects and webhooks that
  receive alerts firing and recovering and Container Jobs failing. Each kind's secret
  (Slack webhook URL, Jira API token, webhook signing secret) is write-only: sent on
  create and when it changes, never read back, so an import keeps the one the API holds.

## 0.3.0

- Service principals: `client_id` and `client_secret` (or `HIOK_CLIENT_ID` /
  `HIOK_CLIENT_SECRET`) sign the provider in without anyone's password — the
  credential for CI/CD. The one-hour token is renewed automatically.

## 0.2.0

The whole platform as code: 60 resources and 12 data sources, verified end to end
against the HIOK test deployment (apply, empty re-plan, in-place update, import, destroy).

### Breaking
- `hiok_storage_account`: the id is now the account's GUID (it was the name), which is
  what every child resource and the API take. Existing state is upgraded automatically;
  `account_id` stays and equals `id`. Import accepts the name or the GUID.

### New resources
- Storage: `hiok_storage_container` (blob containers and file shares, with WebDAV/SFTP
  `connection_info`), `hiok_storage_queue`, `hiok_storage_table`, `hiok_storage_lifecycle_rule`.
- Compute: `hiok_container_job` (cron or on demand, Key Vault secrets, storage mounts),
  `hiok_container_app`, `hiok_container_app_environment`, `hiok_container_registry`,
  `hiok_kubernetes_cluster`, `hiok_docker_stack`, `hiok_swarm_service`, `hiok_vm_snapshot`.
- Networking: `hiok_public_ip`, `hiok_vpn_gateway`, `hiok_vpn_client`, `hiok_bastion`,
  `hiok_vnet_peering`, `hiok_vm_network_rule`.
- Data: `hiok_postgres_database`, `hiok_mysql_database`, `hiok_sqlserver_database`,
  `hiok_mongo_cluster`, `hiok_yugabyte_cluster`, `hiok_cache`, `hiok_analytics_cluster`.
- Messaging and streaming: Service Bus namespaces, queues, topics, subscriptions and rules;
  Event Mesh namespaces, streams and consumer groups; stream jobs and destinations.
- Security and governance: `hiok_key_vault`, `hiok_key_vault_item`, `hiok_identity`,
  role assignments, `hiok_resource_group`, alert rules, scheduled tasks, diagnostic settings.
- API Management APIs, operations, products and subscriptions; communication services;
  IoT devices and DPS enrollments; hybrid resources.

See the docs folder for the full list and every argument.

### New data sources
`hiok_storage_account_keys`, `hiok_key_vault_secret`, `hiok_container_registry_credentials`,
`hiok_roles`, `hiok_resource_groups`, `hiok_ip_pools`.

### Improvements
- `hiok_container`: `entrypoint`, `labels`, `ports`, `volumes`, `restart_policy`, `networks`,
  `network_mode`, `memory_bytes`, `cpus`, `user`, `working_dir`, `stop_signal`, `domainname`, `tty`.
- `hiok_virtual_machine`: `auth_type`, `mac_address`, static `subnet_ip`/`subnet_mask`/`gateway`,
  OVS bridge options. `hiok_virtual_network`: `forward_mode`, `bridge_name`.
- Options the API fills in when left out no longer show as changes on the next plan.
- A resource is dropped from state only when the API says it is gone (404), never on a
  transient error.
- `hiok_storage_account`: `replica_regions`, `consistency_mode`, `write_acknowledgement`,
  `max_staleness_ms`, `quota_bytes`, `description`, resource group and subscription placement.

## 0.1.0

Not released separately; included in 0.2.0.

First version, verified end to end against the HIOK test deployment.

### Resources
- `hiok_virtual_machine`: create, import, destroy; `power_state` (start/stop in place); locally generated SSH keys (`private_key_openssh`); `private_ip`, `public_ip`, `hostname`, `ssh_command`; `disk_size_gb`, password authentication.
- `hiok_virtual_network`: create with a named subnet, change the subnet in place, import, destroy.
- `hiok_container`: create, import, destroy; `dns_hostname`.
- `hiok_storage_account`: create, import, destroy; `tier`, `redundancy`, `display_name` change in place.

### Data sources
`hiok_regions` (with `available_ids`), `hiok_vm_images`, `hiok_virtual_machine`, `hiok_virtual_network`, `hiok_container`, `hiok_storage_account`.

### Behaviour
- Creates wait until the API lists the resource; destroys wait until it is gone.
- Unknown or unavailable regions are rejected immediately with the list of valid regions.
- API errors are reported with the platform's own message.
- Temporary API outages are retried and waited out.
- Importing never forces a replacement.
