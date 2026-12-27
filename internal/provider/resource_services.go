package provider

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/HIOK-Official/terraform-provider-hiok/internal/client"
)

// Disks, network interfaces, security groups, mesh networks, the AI Suite and the
// Marketplace. Most are plain REST (serviceSpecs); the few that need more than one
// call are finished by hand below.
func serviceSpecs() map[string]restSpec {
	region := restField{Attr: "region", JSON: "region", ReadJSON: "regionId", Kind: fString, Optional: true, Computed: true,
		ForceNew: true, Description: "Default: the provider's first region."}
	regionID := region
	regionID.JSON = "regionId"
	inSubscription := func(rest ...restField) []restField {
		return append(rest,
			str("subscription_id", "subscriptionId", "Subscription it is billed to.").forceNew(),
			str("resource_group_id", "resourceGroupId", "Resource group it is placed in.").forceNew())
	}
	once := func(attr, key, desc string) restField {
		return restField{Attr: attr, JSON: key, Kind: fString, Computed: true, Sensitive: true, Description: desc}
	}
	suite := parent("suite_id", "The AI Suite's id.")
	return map[string]restSpec{
		"hiok_disk": {
			Description: "A data disk. Set vm_name to attach it to a virtual machine; changing vm_name moves it " +
				"and keeps what is on it.",
			CreatePath: "/api/vm-disks", ListPath: "/api/vm-disks", DeletePath: "/api/vm-disks/{id}", DefaultRegion: true,
			UpdateMethod: "PUT", UpdatePath: "/api/vm-disks/{id}/size",
			Fields: []restField{
				reqStr("name", "name", "").noUpdate(),
				num("size_gb", "sizeGb", "Its size. It can grow, never shrink.").required(),
				str("disk_type", "diskType", "dynamic (default: takes room as it fills) or fixed.").noUpdate(),
				region.noUpdate(),
				{Attr: "vm_name", JSON: "vmName", Kind: fString, Optional: true, NullClears: true,
					Description: "The virtual machine it is attached to."},
				boolean("prepare", "prepare", false, "Format and mount it inside the machine when it is attached.").writeOnly(),
				str("mount_point", "mountPoint", "Where it is mounted, with prepare."),
				str("subscription_id", "subscriptionId", "Subscription it is billed to.").noUpdate(),
				str("resource_group_id", "resourceGroupId", "Resource group it is placed in.").noUpdate(),
			},
		},
		"hiok_network_interface": {
			Description: "A network card on a virtual network, with its own address. Set vm_name to plug it into a " +
				"virtual machine; changing vm_name moves it. hiok_network_security_association gives it firewall rules.",
			CreatePath: "/api/network-interfaces", ReadPath: "/api/network-interfaces/{id}",
			DeletePath: "/api/network-interfaces/{id}", DefaultRegion: true,
			UpdateMethod: "PATCH", UpdatePath: "/api/network-interfaces/{id}",
			Fields: []restField{
				reqStr("name", "name", "").noUpdate(),
				region.noUpdate(),
				{Attr: "virtual_network", JSON: "virtualNetwork", ReadJSON: "virtualNetworkName", Kind: fString, Required: true, NoUpdate: true, Description: "The network's name."},
				str("subnet_id", "subnetId", "").noUpdate(),
				str("private_ip", "privateIp", "A fixed address; left out, the network gives one."),
				{Attr: "vm_name", JSON: "attachToVm", ReadJSON: "vmName", Kind: fString, Optional: true, NullClears: true,
					Description: "The virtual machine it is plugged into."},
				str("subscription_id", "subscriptionId", "").noUpdate(),
				str("resource_group_id", "resourceGroupId", "").noUpdate(),
				computed("mac_address", "macAddress", fString, ""),
			},
		},
		"hiok_network_security_group": {
			Description: "Firewall rules for subnets and network interfaces. Attach it with " +
				"hiok_network_security_association. Its region must be one where you have a virtual network.",
			CreatePath: "/api/network-security-groups", ListPath: "/api/network-security-groups",
			DeletePath: "/api/network-security-groups/{id}", DefaultRegion: true,
			UpdateMethod: "PUT", UpdatePath: "/api/network-security-groups/{id}/rules",
			Fields: []restField{
				reqStr("name", "name", "").noUpdate(),
				region.noUpdate(),
				{Attr: "rules", JSON: "rules", Kind: fJSON, Optional: true, UpdateOnly: true, Description: "jsonencode([{name = \"web\", direction = \"inbound\", priority = 100, protocol = \"tcp\", " +
					"source = \"*\", destination = \"*\", portRange = \"443\", action = \"allow\"}]). Lower priorities are read first."},
			},
		},
		"hiok_private_endpoint": {
			Description: "Gives a resource an address inside one of your virtual networks, so it is reached without the internet.",
			CreatePath:  "/api/network-access/{resource_type}/{resource_id}/private-endpoints",
			ListPath:    "/api/network-access/{resource_type}/{resource_id}/private-endpoints",
			DeletePath:  "/api/network-access/{resource_type}/{resource_id}/private-endpoints/{id}",
			Fields: []restField{
				parent("resource_type", "Kind of the resource, e.g. postgresdatabase or keyvault."),
				parent("resource_id", "Id of the resource."),
				reqStr("name", "name", "Small letters, digits and dashes."),
				str("vnet_id", "vNetId", "Id of the virtual network, or give vnet_name."),
				str("vnet_name", "vNetName", ""),
				str("subnet_name", "subnetName", ""),
				{Attr: "target_port", JSON: "targetPort", Kind: fInt, Optional: true, Computed: true, Description: "Default: the port the service answers on."},
				computed("ip_address", "ipAddress", fString, ""),
				computed("fqdn", "fqdn", fString, "Its name inside the network."),
				computed("status", "status", fString, ""),
			},
		},
		"hiok_resource_lock": {
			Description: "Protects a resource, and what belongs to it, from being deleted or changed by mistake. Name everything that belongs " +
				"to it in depends_on, so that a destroy takes the lock away first.",
			CreatePath: "/api/resource-governance/{resource_type}/{resource_id}/locks",
			ListPath:   "/api/resource-governance/{resource_type}/{resource_id}/locks",
			DeletePath: "/api/resource-governance/{resource_type}/{resource_id}/locks/{id}",
			Fields: []restField{
				parent("resource_type", "Kind of the resource, e.g. virtualmachine."),
				parent("resource_id", "Id of the resource."),
				reqStr("name", "name", ""),
				str("level", "level", "CanNotDelete (default) or ReadOnly.").withDefault("CanNotDelete"),
				str("notes", "notes", "Why it is locked."),
			},
		},
		"hiok_cost_alert": {
			Description: "Tells you when the cost of a subscription, a resource group or a resource passes parts of a budget.",
			CreatePath:  "/api/CostTracking/alerts", ListPath: "/api/CostTracking/alerts", DeletePath: "/api/CostTracking/alerts/{id}",
			Fields: []restField{
				reqStr("scope_type", "scopeType", "subscription, resourcegroup or resource."),
				reqStr("scope_id", "scopeId", ""),
				str("alert_type", "alertType", "").withDefault("budget"),
				flt("threshold_amount_usd", "thresholdAmountUsd", "The budget in US dollars.").required(),
				str("budget_period", "budgetPeriod", "daily, weekly or monthly (default).").withDefault("monthly"),
				{Attr: "notify_at_percentages", JSON: "notifyAtPercentages", Kind: fIntList, Optional: true, Description: "For example [50, 80, 100]."},
			},
		},
		"hiok_ovs_bridge": {
			Description: "A bare software switch. A virtual network brings its own; this is for tunnels and appliances.",
			CreatePath:  "/api/OVS/bridges", ReadPath: "/api/OVS/bridges/{name}", DeletePath: "/api/OVS/bridges/{name}",
			IDFormat: "{name}", DefaultRegion: true,
			Fields: []restField{
				reqStr("name", "name", ""), region,
				str("datapath_type", "datapathType", "").writeOnly(),
				str("description", "description", "").writeOnly(),
				str("resource_group_id", "resourceGroupId", "").writeOnly(),
			},
		},
		"hiok_vxlan_tunnel": {
			Description: "A VXLAN tunnel between one of your bridges and another host. It is not encrypted: run it inside a VPN.",
			CreatePath:  "/api/VXLAN/tunnels", ReadPath: "/api/VXLAN/tunnels/{name}", DeletePath: "/api/VXLAN/tunnels/{name}",
			IDFormat: "{name}", DefaultRegion: true,
			Fields: []restField{
				reqStr("name", "name", ""), region,
				num("vni", "vni", "The network number, the same on both sides.").required(),
				reqStr("bridge_name", "bridgeName", "The bridge it is plugged into."),
				str("local_ip", "localIP", ""),
				reqStr("remote_ip", "remoteIP", ""),
				num("destination_port", "destinationPort", "UDP port, the same on both sides. Default 4790: 4789 is taken in our regions."),
				str("description", "description", "").writeOnly(),
				str("resource_group_id", "resourceGroupId", "").writeOnly(),
			},
		},
		"hiok_vpn_connection": {
			Description: "A site-to-site connection between a VPN gateway and a gateway elsewhere (WireGuard).",
			CreatePath:  "/api/VPNGateway/connections/s2s", ReadPath: "/api/VPNGateway/connections/s2s/{id}/status",
			DeletePath: "/api/VPNGateway/connections/s2s/{id}",
			Fields: []restField{
				reqStr("name", "name", ""),
				{Attr: "gateway_id", JSON: "localGatewayId", ReadJSON: "vpnGatewayId", Kind: fString, Required: true, Description: "Your hiok_vpn_gateway."},
				reqStr("remote_gateway_ip", "remoteGatewayIP", ""),
				reqStr("remote_public_key", "remotePublicKey", "The other gateway's WireGuard key."),
				strList("remote_address_space", "remoteAddressSpace", "Networks behind the other gateway.").required().writeOnly(),
				str("pre_shared_key", "preSharedKey", "").sensitive(),
				computed("status", "status", fString, ""),
			},
		},
		"hiok_mesh_network": {
			Description: "A mesh network: laptops, phones and servers that reach each other directly and encrypted, " +
				"wherever they are. Its creator may always join.",
			CreatePath: "/api/mesh", ReadPath: "/api/mesh/{id}", DeletePath: "/api/mesh/{id}", DefaultRegion: true,
			UpdateMethod: "PUT", UpdatePath: "/api/mesh/{id}/settings",
			Fields: []restField{
				reqStr("name", "name", "").noUpdate(),
				str("description", "description", "").noUpdate(),
				regionID.noUpdate(),
				{Attr: "people", JSON: "people", Kind: fStringList, Optional: true, WriteOnly: true, Description: "Email addresses of those who may join."},
				reqStr("subscription_id", "subscriptionId", "Subscription it is billed to.").noUpdate(),
				str("resource_group_id", "resourceGroupId", "").noUpdate(),
				computed("address", "address", fString, "What devices sign in to."),
				computed("status", "status", fString, ""),
			},
		},
		"hiok_ai_suite": {
			Description: "An AI Suite: the place for your model keys, connections, guardrails and deployments.",
			CreatePath:  "/api/ai/suites", ReadPath: "/api/ai/suites/{id}", DeletePath: "/api/ai/suites/{id}", DefaultRegion: true,
			UpdateMethod: "PUT", UpdatePath: "/api/ai/suites/{id}",
			Fields: []restField{
				reqStr("name", "name", ""), str("description", "description", ""), regionID,
				reqStr("subscription_id", "subscriptionId", "Subscription it is billed to.").forceNew(),
				str("resource_group_id", "resourceGroupId", "").forceNew(),
			},
		},
		"hiok_ai_key": {
			Description: "A key for the AI Suite's API, with its own limits.",
			CreatePath:  "/api/ai/keys?suiteId={suite_id}", ListPath: "/api/ai/keys?suiteId={suite_id}",
			UpdateMethod: "PUT", UpdatePath: "/api/ai/keys/{id}?suiteId={suite_id}", DeletePath: "/api/ai/keys/{id}?suiteId={suite_id}",
			Fields: []restField{
				suite, reqStr("name", "name", ""),
				num("monthly_token_limit", "monthlyTokenLimit", ""), num("rpm_limit", "rpmLimit", "Requests a minute."),
				str("allowed_models", "allowedModels", "Models it may use, separated by commas. Left out: all."),
				str("guardrail_id", "guardrailId", ""), num("expires_in_days", "expiresInDays", "").writeOnly().noUpdate(),
				once("secret", "secret", "The key itself. Shown once, at creation."),
			},
		},
		"hiok_ai_connection": {
			Description: "Your own account at a model provider, used through the AI Suite.",
			CreatePath:  "/api/ai/connections?suiteId={suite_id}", ListPath: "/api/ai/connections?suiteId={suite_id}",
			UpdateMethod: "PUT", UpdatePath: "/api/ai/connections/{id}?suiteId={suite_id}", DeletePath: "/api/ai/connections/{id}?suiteId={suite_id}",
			Fields: []restField{
				suite, reqStr("name", "name", ""), reqStr("provider_name", "provider", "For example openai."),
				str("base_url", "baseUrl", ""), str("api_key", "apiKey", "").sensitive(),
				strList("models", "models", "").writeOnly(), jsonField("options", "options", "").writeOnly(),
				computed("status", "status", fString, ""),
			},
		},
		"hiok_ai_guardrail": {
			Description: "What a prompt and an answer are checked for: personal data, secrets, injection, denied words.",
			CreatePath:  "/api/ai/guardrails?suiteId={suite_id}", ListPath: "/api/ai/guardrails?suiteId={suite_id}", ListField: "policies",
			UpdateMethod: "PUT", UpdatePath: "/api/ai/guardrails/{id}?suiteId={suite_id}", DeletePath: "/api/ai/guardrails/{id}?suiteId={suite_id}",
			Fields: []restField{suite, reqStr("name", "name", ""),
				jsonField("config", "config", `jsonencode({pii = {mode = "redact"}, secrets = {mode = "block"}}).`).required()},
		},
		"hiok_ai_deployment": {
			Description: "An open model running on its own processors, answering at the AI Suite's address.",
			CreatePath:  "/api/ai/deployments?suiteId={suite_id}", ListPath: "/api/ai/deployments?suiteId={suite_id}",
			UpdateMethod: "PUT", UpdatePath: "/api/ai/deployments/{id}?suiteId={suite_id}", DeletePath: "/api/ai/deployments/{id}?suiteId={suite_id}",
			Fields: []restField{
				suite, reqStr("name", "name", ""), str("source", "source", "").writeOnly(),
				reqStr("model", "modelRef", "The model, e.g. its name on Hugging Face.").writeOnly(),
				str("gguf_file", "ggufFile", "").writeOnly(), str("engine", "engine", "").writeOnly(),
				num("replicas", "replicas", "").withDefault(1).writeOnly(),
				flt("v_cpu", "vCpu", "").required().writeOnly(), flt("ram_gb", "ramGb", "").required().writeOnly(),
				num("context_length", "contextLength", "").writeOnly(), str("args", "args", "Further options of the engine.").writeOnly(),
				strMap("env", "env", "").writeOnly(), str("served_name", "servedName", "").writeOnly(),
				str("routing", "routing", "").writeOnly(), boolean("embedding", "embedding", false, "An embedding model.").writeOnly(),
				regionID.writeOnly(), computed("status", "status", fString, ""),
			},
		},
		"hiok_marketplace_deployment": {
			Description: "Something from the Marketplace, installed for you. Destroying it removes it with its data.",
			CreatePath:  "/api/Marketplace/deploy", ListPath: "/api/Marketplace/deployments", DeletePath: "/api/Marketplace/deployments/{id}",
			DefaultRegion: true,
			Fields: inSubscription(
				reqStr("offer", "offerSlug", "The offer's short name, as in its Marketplace address."),
				str("plan", "planSlug", "").writeOnly(), reqStr("name", "name", ""), regionID,
				jsonField("parameters", "parameters", "Answers to the offer's questions: jsonencode({...}).").writeOnly(),
				str("vnet_name", "vNetName", "").writeOnly(), boolean("public_access", "publicAccess", true, "").writeOnly(),
				computed("endpoint", "endpoint", fString, "Where it answers."), computed("status", "status", fString, ""),
				computed("resource_id", "resourceId", fString, "The resource it runs as.")),
		},
	}
}

func serviceResources() map[string]*schema.Resource {
	out := map[string]*schema.Resource{}
	specs := serviceSpecs()
	for name := range specs {
		spec := specs[name]
		out[name] = spec.resource()
	}
	disk, nic := specs["hiok_disk"], specs["hiok_network_interface"]
	attachable(out["hiok_disk"], &disk, "/api/vm-disks", []string{"size_gb"}, false, func(d *schema.ResourceData) map[string]any {
		body := map[string]any{"vmName": d.Get("vm_name"), "prepare": d.Get("prepare")}
		if v, ok := d.GetOk("mount_point"); ok {
			body["mountPoint"] = v
		}
		return body
	})
	attachable(out["hiok_network_interface"], &nic, "/api/network-interfaces", []string{"private_ip"}, true,
		func(d *schema.ResourceData) map[string]any { return map[string]any{"vmName": d.Get("vm_name")} })

	group := specs["hiok_network_security_group"]
	out["hiok_network_security_group"].CreateContext = func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		rules, wanted := d.GetOk("rules")
		if diags := group.create(ctx, d, meta); diags.HasError() || !wanted {
			return diags
		}
		_ = d.Set("rules", rules)
		return group.update(ctx, d, meta)
	}
	mesh := specs["hiok_mesh_network"]
	out["hiok_mesh_network"].CreateContext = func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		if diags := mesh.create(ctx, d, meta); diags.HasError() {
			return diags
		}
		return meshReady(ctx, &mesh, d, meta)
	}
	out["hiok_mesh_network"].UpdateContext = func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		// The settings are replaced as a whole, so what is not managed here goes back as it is.
		path := "/api/mesh/" + url.PathEscape(d.Id()) + "/settings"
		c := meta.(*client.Client)
		var now struct {
			People  []string `json:"people"`
			OwnOnly bool     `json:"ownOnly"`
			Names   []string `json:"names"`
		}
		if err := c.Do(context.Background(), "GET", path, nil, &now); err != nil {
			return diag.FromErr(err)
		}
		body := map[string]any{"people": stringList(d, "people"), "ownOnly": now.OwnOnly, "names": now.Names}
		if err := c.Do(context.Background(), "PUT", path, body, nil); err != nil {
			return diag.FromErr(err)
		}
		return mesh.read(ctx, d, meta)
	}
	out["hiok_network_security_association"] = securityAssociation()
	return out
}

// meshReady waits until the network answers: a key or a setting made before that is refused.
func meshReady(ctx context.Context, s *restSpec, d *schema.ResourceData, meta any) diag.Diagnostics {
	for end := time.Now().Add(5 * time.Minute); ; {
		if diags := s.read(ctx, d, meta); diags.HasError() {
			return diags
		}
		switch d.Get("status") {
		case "Running":
			return nil
		case "Failed", "":
			return diag.Errorf("the mesh network did not start")
		}
		if time.Now().After(end) {
			return diag.Errorf("the mesh network did not start within five minutes")
		}
		select {
		case <-ctx.Done():
			return diag.FromErr(ctx.Err())
		case <-time.After(pollInterval):
		}
	}
}

// attachable moves a disk or a network card between machines without making it anew:
// it is taken out of the old machine, changed, and put into the new one. With unplug, a
// change of its own fields needs it out of the machine as well.
func attachable(r *schema.Resource, s *restSpec, base string, own []string, unplug bool, attach func(*schema.ResourceData) map[string]any) {
	do := func(d *schema.ResourceData, meta any, what string, body any) error {
		return meta.(*client.Client).Do(context.Background(), "POST", base+"/"+url.PathEscape(d.Id())+"/"+what, body, nil)
	}
	r.UpdateContext = func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		before, after := d.GetChange("vm_name")
		move := before != after || (unplug && d.HasChanges(own...))
		if move && before != "" {
			if err := do(d, meta, "detach", nil); err != nil {
				return diag.FromErr(err)
			}
		}
		if d.HasChanges(own...) {
			body := map[string]any{}
			for _, f := range s.Fields {
				for _, attr := range own {
					if f.Attr == attr {
						body[f.JSON] = d.Get(attr)
					}
				}
			}
			if err := meta.(*client.Client).Do(context.Background(), s.UpdateMethod, s.render(s.UpdatePath, d), body, nil); err != nil {
				return diag.FromErr(err)
			}
		}
		if move && after != "" {
			if err := do(d, meta, "attach", attach(d)); err != nil {
				return diag.FromErr(err)
			}
		}
		return s.read(ctx, d, meta)
	}
	r.DeleteContext = func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		if d.Get("vm_name") != "" {
			if err := do(d, meta, "detach", nil); err != nil && !client.IsNotFound(err) {
				return diag.FromErr(err)
			}
		}
		return s.delete(ctx, d, meta)
	}
}

func securityAssociation() *schema.Resource {
	path := func(d *schema.ResourceData) string {
		return fmt.Sprintf("/api/network-security-groups/associations/%s/%s", url.PathEscape(d.Get("target_kind").(string)), url.PathEscape(d.Get("target_id").(string)))
	}
	put := func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		if err := meta.(*client.Client).Do(ctx, "PUT", path(d), map[string]any{"groupId": d.Get("security_group_id")}, nil); err != nil {
			return diag.FromErr(err)
		}
		d.SetId(d.Get("target_kind").(string) + "/" + d.Get("target_id").(string))
		return nil
	}
	parts := &restSpec{IDFormat: "{target_kind}/{target_id}"}
	return &schema.Resource{
		Description:   "Puts a subnet or a network interface behind a network security group.",
		CreateContext: put, UpdateContext: put,
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			var now struct {
				Data struct {
					GroupID string `json:"groupId"`
				} `json:"data"`
			}
			err := meta.(*client.Client).Do(ctx, "GET", path(d), nil, &now)
			if err != nil && !client.IsNotFound(err) {
				return diag.FromErr(err)
			}
			if now.Data.GroupID == "" {
				d.SetId("")
				return nil
			}
			return diag.FromErr(d.Set("security_group_id", now.Data.GroupID))
		},
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			err := meta.(*client.Client).Do(ctx, "PUT", path(d), map[string]any{"groupId": nil}, nil)
			if err != nil && !client.IsNotFound(err) {
				return diag.FromErr(err)
			}
			return nil
		},
		Importer: &schema.ResourceImporter{StateContext: parts.importState},
		Schema: map[string]*schema.Schema{
			"security_group_id": {Type: schema.TypeString, Required: true},
			"target_kind":       {Type: schema.TypeString, Required: true, ForceNew: true, Description: "subnet or networkinterface."},
			"target_id":         {Type: schema.TypeString, Required: true, ForceNew: true},
		},
	}
}
