package do

import (
	"reflect"
	"testing"

	"github.com/digitalocean/godo"
)

func TestParseForwardingRules(t *testing.T) {
	rules, err := ParseForwardingRules("80:http->8080:http, 443:https->8080:http")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []godo.ForwardingRule{
		{EntryProtocol: "http", EntryPort: 80, TargetProtocol: "http", TargetPort: 8080},
		{EntryProtocol: "https", EntryPort: 443, TargetProtocol: "http", TargetPort: 8080},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Errorf("rules = %+v, want %+v", rules, want)
	}
}

func TestParseForwardingRules_ShortForm(t *testing.T) {
	// Both sides default to http.
	rules, err := ParseForwardingRules("80->8080")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rules) != 1 || rules[0].EntryProtocol != "http" || rules[0].TargetProtocol != "http" {
		t.Fatalf("rules = %+v", rules)
	}

	// An https entry terminates at http on the backend, matching the console.
	rules, err = ParseForwardingRules("443:https->8080")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rules[0].TargetProtocol != "http" {
		t.Errorf("target protocol = %q, want http", rules[0].TargetProtocol)
	}
}

func TestParseForwardingRules_Errors(t *testing.T) {
	for _, spec := range []string{"", "80", "80->", "->8080", "abc->8080", "0->8080", "80->70000"} {
		if _, err := ParseForwardingRules(spec); err == nil {
			t.Errorf("ParseForwardingRules(%q) should have failed", spec)
		}
	}
}

func TestDescribeForwardingRule(t *testing.T) {
	got := DescribeForwardingRule(godo.ForwardingRule{
		EntryProtocol: "https", EntryPort: 443,
		TargetProtocol: "http", TargetPort: 8080,
		CertificateID:  "abcdef0123456789",
		TlsPassthrough: true,
	})
	want := "https:443 -> http:8080 cert:abcdef01... (tls passthrough)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseDatabaseFirewallCSV(t *testing.T) {
	got := ParseDatabaseFirewallCSV("ip_addr:1.2.3.4, tag:web , 10.0.0.1,, droplet:123")
	want := []DatabaseFirewallRuleRow{
		{Type: "ip_addr", Value: "1.2.3.4"},
		{Type: "tag", Value: "web"},
		// A bare value with no kind prefix is an address.
		{Type: "ip_addr", Value: "10.0.0.1"},
		{Type: "droplet", Value: "123"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseSpacesGrants(t *testing.T) {
	got := ParseSpacesGrants("backups:readwrite, logs:read , fullaccess")
	want := []SpacesKeyGrant{
		{Bucket: "backups", Permission: "readwrite"},
		{Bucket: "logs", Permission: "read"},
		// A bare permission grants across every bucket.
		{Bucket: "", Permission: "fullaccess"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSpacesKeyToRow(t *testing.T) {
	row := spacesKeyToRow(spacesKeyJSON{
		Name:      "backups",
		AccessKey: "AK",
		SecretKey: "SK",
		Grants: []SpacesKeyGrant{
			{Bucket: "one", Permission: "read"},
			{Bucket: "", Permission: "fullaccess"},
		},
	})
	if row.Grants != "one:read,*:fullaccess" {
		t.Errorf("Grants = %q", row.Grants)
	}
	if row.SecretKey != "SK" {
		t.Errorf("the secret must survive a create response, got %q", row.SecretKey)
	}
}

func TestAPIPath(t *testing.T) {
	cases := map[string]string{
		"/gen-ai/agents":                        "v2/gen-ai/agents",
		"gen-ai/agents":                         "v2/gen-ai/agents",
		"/v2/gen-ai/agents":                     "v2/gen-ai/agents",
		"https://api.digitalocean.com/v2/x?p=2": "https://api.digitalocean.com/v2/x?p=2",
	}
	for in, want := range cases {
		if got := apiPath(in); got != want {
			t.Errorf("apiPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidMetricKind(t *testing.T) {
	for _, kind := range MetricKinds {
		if !ValidMetricKind(kind) {
			t.Errorf("%q should be a valid metric kind", kind)
		}
	}
	if ValidMetricKind("disk_io") {
		t.Error("disk_io is not served by the droplet metrics API")
	}
}

func TestTagToRow(t *testing.T) {
	row := tagToRow(godo.Tag{
		Name: "prod",
		Resources: &godo.TaggedResources{
			Count:    5,
			Droplets: &godo.TaggedDropletsResources{Count: 3},
			Volumes:  &godo.TaggedVolumesResources{Count: 2},
		},
	})
	if row.Total != 5 || row.Droplets != 3 || row.Volumes != 2 {
		t.Errorf("row = %+v", row)
	}
	// A tag with no resources block must not panic.
	if got := tagToRow(godo.Tag{Name: "empty"}); got.Total != 0 {
		t.Errorf("empty tag = %+v", got)
	}
}

func TestDropletResources(t *testing.T) {
	// Droplet ids go over the wire as strings even though they are numeric.
	got := dropletResources([]int{7, 8})
	want := []TagResource{{ID: "7", Type: "droplet"}, {ID: "8", Type: "droplet"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
