package tui

import (
	"reflect"
	"sort"
	"testing"

	"github.com/nexusriot/do-droplets-tui/internal/config"
	"github.com/nexusriot/do-droplets-tui/internal/inference"
	"github.com/nexusriot/do-droplets-tui/internal/spaces"
)

// The classic (non-Gradient) half of the Electron app's IPC bridge, and where
// each channel is covered here. internal/gradient/parity_test.go does the same
// for the 135 `gen:` channels; docs/PARITY.md is the human-readable version.
//
// Regenerate the left-hand column with:
//
//	node -e 'const p=require("fs").readFileSync("src/preload.js","utf8");
//	  console.log([...new Set([...p.matchAll(/invoke\(.([a-z]+:[a-zA-Z]+)./g)]
//	    .map(m=>m[1]))].filter(c=>!c.startsWith("gen:")).sort().join("\n"))'
//
// A method name is looked up on the `api` interface first, then on
// *inference.Client, *spaces.Client and config.Config.
var electronChannels = map[string]string{
	"account:get":     "GetAccount",
	"account:balance": "GetBalance",
	"actions:list":    "ListActions",

	"alerts:list":   "ListAlertPolicies",
	"alerts:create": "CreateAlertPolicy",
	"alerts:delete": "DeleteAlertPolicy",

	"certificates:list":   "ListCertificates",
	"certificates:create": "CreateCertificate",
	"certificates:delete": "DeleteCertificate",

	"config:get":           "Path",
	"config:save":          "Save",
	"config:setProfile":    "SetActiveProfile",
	"config:addProfile":    "AddProfile",
	"config:removeProfile": "RemoveProfile",

	"databases:list":        "ListDatabases",
	"databases:get":         "GetDatabase",
	"databases:create":      "CreateDatabase",
	"databases:delete":      "DeleteDatabase",
	"databases:resize":      "ResizeDatabase",
	"databases:firewall":    "GetDatabaseFirewall",
	"databases:setFirewall": "SetDatabaseFirewall",

	"domains:list":         "ListDomains",
	"domains:create":       "CreateDomain",
	"domains:delete":       "DeleteDomain",
	"domains:records":      "ListDomainRecords",
	"domains:createRecord": "CreateDomainRecord",
	"domains:deleteRecord": "DeleteDomainRecord",

	"droplets:list":   "ListDroplets",
	"droplets:get":    "GetDroplet",
	"droplets:create": "CreateDroplet",
	"droplets:delete": "DeleteDroplet",
	"droplets:action": "PowerOn",
	"droplets:metric": "GetDropletMetric",

	"firewalls:list":           "ListFirewalls",
	"firewalls:get":            "GetFirewall",
	"firewalls:create":         "CreateFirewall",
	"firewalls:delete":         "DeleteFirewall",
	"firewalls:addDroplets":    "AddFirewallDroplets",
	"firewalls:removeDroplets": "RemoveFirewallDroplets",
	"firewalls:addTags":        "AddFirewallTags",
	"firewalls:removeTags":     "RemoveFirewallTags",
	"firewalls:addRule":        "AddFirewallRules",
	"firewalls:removeRules":    "RemoveFirewallRulesRaw",

	"images:list":     "ListUserImages",
	"images:delete":   "DeleteImage",
	"images:rename":   "UpdateImage",
	"images:transfer": "TransferImage",
	"images:convert":  "ConvertImage",

	"inference:chat":            "Chat",
	"inference:stream":          "ChatStream",
	"inference:messages":        "Messages",
	"inference:messagesStream":  "MessagesStream",
	"inference:responses":       "Responses",
	"inference:responsesStream": "ResponsesStream",
	"inference:agentChat":       "AgentChat",
	"inference:agentStream":     "AgentChatStream",
	"inference:embeddings":      "Embed",
	"inference:images":          "GenerateImages",
	"inference:saveImages":      "SaveImages",
	"inference:asyncInvoke":     "AsyncInvoke",
	"inference:models":          "ListModels",

	"batch:submit":   "SubmitBatch",
	"batch:list":     "ListBatches",
	"batch:get":      "GetBatch",
	"batch:results":  "GetBatchResults",
	"batch:cancel":   "CancelBatch",
	"batch:download": "DownloadBatchFile",

	"loadbalancers:list":           "ListLoadBalancers",
	"loadbalancers:get":            "GetLoadBalancer",
	"loadbalancers:create":         "CreateLoadBalancer",
	"loadbalancers:delete":         "DeleteLoadBalancer",
	"loadbalancers:addDroplets":    "AddLoadBalancerDroplets",
	"loadbalancers:removeDroplets": "RemoveLoadBalancerDroplets",

	"meta:regions":   "ListRegions",
	"meta:sizes":     "ListSizes",
	"meta:rateLimit": "RateLimit",

	"projects:list":      "ListProjects",
	"projects:create":    "CreateProject",
	"projects:update":    "UpdateProject",
	"projects:delete":    "DeleteProject",
	"projects:resources": "ListProjectResources",
	"projects:assign":    "AssignProjectResources",

	"reservedips:list":     "ListReservedIPs",
	"reservedips:create":   "CreateReservedIP",
	"reservedips:delete":   "DeleteReservedIP",
	"reservedips:assign":   "AssignReservedIP",
	"reservedips:unassign": "UnassignReservedIP",

	"snapshots:list":   "ListAllSnapshots",
	"snapshots:delete": "DeleteSnapshot",

	"spaces:buckets":       "ListBuckets",
	"spaces:createBucket":  "CreateBucket",
	"spaces:deleteBucket":  "DeleteBucket",
	"spaces:objects":       "ListLevel",
	"spaces:createFolder":  "CreateFolder",
	"spaces:deleteObjects": "DeleteObjects",
	"spaces:upload":        "UploadFile",
	"spaces:download":      "DownloadFile",
	"spaces:keysList":      "ListSpacesKeys",
	"spaces:keysCreate":    "CreateSpacesKey",
	"spaces:keysDelete":    "DeleteSpacesKey",

	"sshkeys:list":   "ListSSHKeys",
	"sshkeys:create": "CreateSSHKey",
	"sshkeys:delete": "DeleteSSHKey",

	"tags:list":   "ListTags",
	"tags:create": "CreateTag",
	"tags:delete": "DeleteTag",
	"tags:tag":    "TagResources",
	"tags:untag":  "UntagResources",

	"volumes:list":      "ListVolumes",
	"volumes:create":    "CreateVolume",
	"volumes:delete":    "DeleteVolume",
	"volumes:attach":    "AttachVolume",
	"volumes:detach":    "DetachVolume",
	"volumes:resize":    "ResizeVolume",
	"volumes:snapshots": "ListVolumeSnapshots",
	"volumes:snapshot":  "CreateVolumeSnapshot",

	"vpcs:list":   "ListVPCs",
	"vpcs:create": "CreateVPC",
	"vpcs:delete": "DeleteVPC",
}

// Channels answered by the TUI itself rather than by a client method, and
// channels that are deliberately not mirrored. docs/PARITY.md explains why.
var electronChannelsHandledElsewhere = map[string]string{
	"droplets:bulk": "runBulkDropletAction, on the droplets tab",
	"ops:list":      "the session ops ring, on `l`",
	"export:save":   "`X` on any resource screen, writing CSV",
	"meta:version":  "the --version flag",

	"shell:clipboard":    "not mirrored: the terminal's own selection does this",
	"shell:openExternal": "not mirrored: URLs are printed",
	"shell:console":      "not mirrored: the DO web console is browser-only",
	"shell:ssh":          "not mirrored: you are already in a terminal",
	"shell:showInFolder": "not mirrored: paths are printed",
	"update:check":       "not mirrored: installed by go install / a package manager",
	"update:download":    "not mirrored: ditto",
	"update:install":     "not mirrored: ditto",
}

func TestEveryElectronChannelIsAccountedFor(t *testing.T) {
	lookups := []reflect.Type{
		reflect.TypeOf((*api)(nil)).Elem(),
		reflect.TypeOf(&inference.Client{}),
		reflect.TypeOf(&spaces.Client{}),
		reflect.TypeOf(config.Config{}),
		reflect.TypeOf(&config.Config{}),
	}

	var missing []string
	for channel, method := range electronChannels {
		found := false
		for _, typ := range lookups {
			if _, ok := typ.MethodByName(method); ok {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, channel+" -> "+method)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("%s is not implemented anywhere", m)
	}

	// A channel must be in exactly one of the two tables.
	for channel := range electronChannelsHandledElsewhere {
		if _, dup := electronChannels[channel]; dup {
			t.Errorf("%s is listed twice", channel)
		}
	}

	// The Electron bridge had 131 non-gen channels at the time of the port (266
	// in total, with the 135 `gen:` ones). A change in this count means the
	// tables need revisiting, not that the test should be relaxed.
	if total := len(electronChannels) + len(electronChannelsHandledElsewhere); total != 131 {
		t.Errorf("the two tables cover %d channels, expected 131", total)
	}
}
