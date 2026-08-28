package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/digitalocean/godo"

	"github.com/nexusriot/do-droplets-tui/internal/do"
)

// fakeAPI satisfies the api seam so a Model can be driven without a network.
// Every method records its name and returns a zero value; the tests that care
// about a specific call override the field for it.
type fakeAPI struct {
	calls    []string
	err      error
	droplets []do.DropletRow
}

func (f *fakeAPI) note(name string) error {
	f.calls = append(f.calls, name)
	return f.err
}

func (f *fakeAPI) called(name string) bool {
	for _, c := range f.calls {
		if c == name {
			return true
		}
	}
	return false
}

func (f *fakeAPI) ListDroplets(context.Context) ([]do.DropletRow, error) {
	return f.droplets, f.note("ListDroplets")
}
func (f *fakeAPI) GetDroplet(context.Context, int) (*godo.Droplet, error) {
	return &godo.Droplet{}, f.note("GetDroplet")
}
func (f *fakeAPI) PowerOn(context.Context, int) error       { return f.note("PowerOn") }
func (f *fakeAPI) PowerOff(context.Context, int) error      { return f.note("PowerOff") }
func (f *fakeAPI) Shutdown(context.Context, int) error      { return f.note("Shutdown") }
func (f *fakeAPI) Reboot(context.Context, int) error        { return f.note("Reboot") }
func (f *fakeAPI) DeleteDroplet(context.Context, int) error { return f.note("DeleteDroplet") }
func (f *fakeAPI) CreateDroplet(context.Context, do.CreateDropletReq) (*godo.Droplet, error) {
	return &godo.Droplet{}, f.note("CreateDroplet")
}
func (f *fakeAPI) ListSSHKeys(context.Context) ([]do.SSHKeyRow, error) {
	return nil, f.note("ListSSHKeys")
}
func (f *fakeAPI) ListVolumes(context.Context) ([]do.VolumeRow, error) {
	return nil, f.note("ListVolumes")
}
func (f *fakeAPI) CreateVolume(context.Context, do.CreateVolumeReq) (*godo.Volume, error) {
	return &godo.Volume{}, f.note("CreateVolume")
}
func (f *fakeAPI) DeleteVolume(context.Context, string) error { return f.note("DeleteVolume") }
func (f *fakeAPI) GetVolume(context.Context, string) (*godo.Volume, error) {
	return &godo.Volume{}, f.note("GetVolume")
}
func (f *fakeAPI) AttachVolume(context.Context, string, int) error { return f.note("AttachVolume") }
func (f *fakeAPI) DetachVolume(context.Context, string, int) error { return f.note("DetachVolume") }
func (f *fakeAPI) ResizeVolume(context.Context, string, string, int64) error {
	return f.note("ResizeVolume")
}
func (f *fakeAPI) ListVolumeSnapshots(context.Context, string) ([]do.SnapshotRow, error) {
	return nil, f.note("ListVolumeSnapshots")
}
func (f *fakeAPI) CreateVolumeSnapshot(context.Context, string, string) (*godo.Snapshot, error) {
	return &godo.Snapshot{}, f.note("CreateVolumeSnapshot")
}
func (f *fakeAPI) DeleteSnapshot(context.Context, string) error { return f.note("DeleteSnapshot") }
func (f *fakeAPI) ListAllSnapshots(context.Context) ([]do.SnapshotRow, error) {
	return nil, f.note("ListAllSnapshots")
}
func (f *fakeAPI) ListReservedIPs(context.Context) ([]do.ReservedIPRow, error) {
	return nil, f.note("ListReservedIPs")
}
func (f *fakeAPI) CreateReservedIP(context.Context, do.CreateReservedIPReq) (*godo.ReservedIP, error) {
	return &godo.ReservedIP{}, f.note("CreateReservedIP")
}
func (f *fakeAPI) DeleteReservedIP(context.Context, string) error { return f.note("DeleteReservedIP") }
func (f *fakeAPI) AssignReservedIP(context.Context, string, int) error {
	return f.note("AssignReservedIP")
}
func (f *fakeAPI) UnassignReservedIP(context.Context, string) error {
	return f.note("UnassignReservedIP")
}
func (f *fakeAPI) ListFirewalls(context.Context) ([]do.FirewallRow, error) {
	return nil, f.note("ListFirewalls")
}
func (f *fakeAPI) GetFirewall(context.Context, string) (*do.FirewallDetails, error) {
	return &do.FirewallDetails{}, f.note("GetFirewall")
}
func (f *fakeAPI) DeleteFirewall(context.Context, string) error { return f.note("DeleteFirewall") }
func (f *fakeAPI) ListDomains(context.Context) ([]do.DomainRow, error) {
	return nil, f.note("ListDomains")
}
func (f *fakeAPI) CreateDomain(context.Context, do.CreateDomainReq) (*godo.Domain, error) {
	return &godo.Domain{}, f.note("CreateDomain")
}
func (f *fakeAPI) DeleteDomain(context.Context, string) error { return f.note("DeleteDomain") }
func (f *fakeAPI) ListDomainRecords(context.Context, string) ([]do.DomainRecordRow, error) {
	return nil, f.note("ListDomainRecords")
}
func (f *fakeAPI) CreateDomainRecord(context.Context, do.CreateRecordReq) (*godo.DomainRecord, error) {
	return &godo.DomainRecord{}, f.note("CreateDomainRecord")
}
func (f *fakeAPI) DeleteDomainRecord(context.Context, string, int) error {
	return f.note("DeleteDomainRecord")
}
func (f *fakeAPI) PowerCycle(context.Context, int) error    { return f.note("PowerCycle") }
func (f *fakeAPI) PasswordReset(context.Context, int) error { return f.note("PasswordReset") }
func (f *fakeAPI) EnableIPv6(context.Context, int) error    { return f.note("EnableIPv6") }
func (f *fakeAPI) EnablePrivateNetworking(context.Context, int) error {
	return f.note("EnablePrivateNetworking")
}
func (f *fakeAPI) EnableBackups(context.Context, int) error  { return f.note("EnableBackups") }
func (f *fakeAPI) DisableBackups(context.Context, int) error { return f.note("DisableBackups") }
func (f *fakeAPI) SnapshotDroplet(context.Context, int, string) error {
	return f.note("SnapshotDroplet")
}
func (f *fakeAPI) ResizeDroplet(context.Context, int, string, bool) error {
	return f.note("ResizeDroplet")
}
func (f *fakeAPI) RenameDroplet(context.Context, int, string) error { return f.note("RenameDroplet") }
func (f *fakeAPI) RebuildDroplet(context.Context, int, string) error {
	return f.note("RebuildDroplet")
}
func (f *fakeAPI) CreateFirewall(context.Context, do.CreateFirewallReq) (*godo.Firewall, error) {
	return &godo.Firewall{}, f.note("CreateFirewall")
}
func (f *fakeAPI) AddFirewallDroplets(context.Context, string, ...int) error {
	return f.note("AddFirewallDroplets")
}
func (f *fakeAPI) RemoveFirewallDroplets(context.Context, string, ...int) error {
	return f.note("RemoveFirewallDroplets")
}
func (f *fakeAPI) AddFirewallTags(context.Context, string, ...string) error {
	return f.note("AddFirewallTags")
}
func (f *fakeAPI) RemoveFirewallTags(context.Context, string, ...string) error {
	return f.note("RemoveFirewallTags")
}
func (f *fakeAPI) AddFirewallRules(context.Context, string, []do.FirewallRuleSpec, []do.FirewallRuleSpec) error {
	return f.note("AddFirewallRules")
}
func (f *fakeAPI) RemoveFirewallRules(context.Context, string, []do.FirewallRuleSpec, []do.FirewallRuleSpec) error {
	return f.note("RemoveFirewallRules")
}
func (f *fakeAPI) GetAccount(context.Context) (*do.AccountInfo, error) {
	return &do.AccountInfo{}, f.note("GetAccount")
}
func (f *fakeAPI) GetBalance(context.Context) (*do.BalanceInfo, error) {
	return &do.BalanceInfo{}, f.note("GetBalance")
}
func (f *fakeAPI) ListVPCs(context.Context) ([]do.VPCRow, error) { return nil, f.note("ListVPCs") }
func (f *fakeAPI) CreateVPC(context.Context, do.CreateVPCReq) (*godo.VPC, error) {
	return &godo.VPC{}, f.note("CreateVPC")
}
func (f *fakeAPI) DeleteVPC(context.Context, string) error { return f.note("DeleteVPC") }
func (f *fakeAPI) ListUserImages(context.Context) ([]do.ImageRow, error) {
	return nil, f.note("ListUserImages")
}
func (f *fakeAPI) ListDistributionImages(context.Context) ([]do.ImageRow, error) {
	return nil, f.note("ListDistributionImages")
}
func (f *fakeAPI) ListApplicationImages(context.Context) ([]do.ImageRow, error) {
	return nil, f.note("ListApplicationImages")
}
func (f *fakeAPI) ListImagesByTag(context.Context, string) ([]do.ImageRow, error) {
	return nil, f.note("ListImagesByTag")
}
func (f *fakeAPI) UpdateImage(context.Context, int, string) error   { return f.note("UpdateImage") }
func (f *fakeAPI) TransferImage(context.Context, int, string) error { return f.note("TransferImage") }
func (f *fakeAPI) ConvertImage(context.Context, int) error          { return f.note("ConvertImage") }
func (f *fakeAPI) DeleteImage(context.Context, int) error           { return f.note("DeleteImage") }
func (f *fakeAPI) ListAlertPolicies(context.Context) ([]do.AlertPolicyRow, error) {
	return nil, f.note("ListAlertPolicies")
}
func (f *fakeAPI) CreateAlertPolicy(context.Context, do.CreateAlertPolicyReq) (*godo.AlertPolicy, error) {
	return &godo.AlertPolicy{}, f.note("CreateAlertPolicy")
}
func (f *fakeAPI) DeleteAlertPolicy(context.Context, string) error {
	return f.note("DeleteAlertPolicy")
}
func (f *fakeAPI) GetDropletCPULastHour(context.Context, int) ([]do.MetricSample, error) {
	return nil, f.note("GetDropletCPULastHour")
}
func (f *fakeAPI) GetDropletMetric(context.Context, string, int, time.Time, time.Time, do.MetricOptions) ([]do.MetricSeries, error) {
	return nil, f.note("GetDropletMetric")
}
func (f *fakeAPI) ListRegions(context.Context) ([]do.RegionRow, error) {
	return nil, f.note("ListRegions")
}
func (f *fakeAPI) ListSizes(context.Context) ([]do.SizeRow, error) { return nil, f.note("ListSizes") }
func (f *fakeAPI) RateLimit() do.RateLimitInfo                     { return do.RateLimitInfo{} }
func (f *fakeAPI) ListActions(context.Context) ([]do.ActionRow, error) {
	return nil, f.note("ListActions")
}
func (f *fakeAPI) GetAction(context.Context, int) (*do.ActionRow, error) {
	return &do.ActionRow{}, f.note("GetAction")
}
func (f *fakeAPI) CreateSSHKey(context.Context, string, string) (*godo.Key, error) {
	return &godo.Key{}, f.note("CreateSSHKey")
}
func (f *fakeAPI) DeleteSSHKey(context.Context, int) error { return f.note("DeleteSSHKey") }
func (f *fakeAPI) ListDropletsByTag(context.Context, string) ([]do.DropletRow, error) {
	return nil, f.note("ListDropletsByTag")
}
func (f *fakeAPI) RemoveFirewallRulesRaw(context.Context, string, []godo.InboundRule, []godo.OutboundRule) error {
	return f.note("RemoveFirewallRulesRaw")
}
func (f *fakeAPI) ListLoadBalancers(context.Context) ([]do.LoadBalancerRow, error) {
	return nil, f.note("ListLoadBalancers")
}
func (f *fakeAPI) GetLoadBalancer(context.Context, string) (*do.LoadBalancerDetails, error) {
	return &do.LoadBalancerDetails{}, f.note("GetLoadBalancer")
}
func (f *fakeAPI) CreateLoadBalancer(context.Context, do.CreateLoadBalancerReq) (*godo.LoadBalancer, error) {
	return &godo.LoadBalancer{}, f.note("CreateLoadBalancer")
}
func (f *fakeAPI) DeleteLoadBalancer(context.Context, string) error {
	return f.note("DeleteLoadBalancer")
}
func (f *fakeAPI) AddLoadBalancerDroplets(context.Context, string, ...int) error {
	return f.note("AddLoadBalancerDroplets")
}
func (f *fakeAPI) RemoveLoadBalancerDroplets(context.Context, string, ...int) error {
	return f.note("RemoveLoadBalancerDroplets")
}
func (f *fakeAPI) AddLoadBalancerForwardingRules(context.Context, string, ...godo.ForwardingRule) error {
	return f.note("AddLoadBalancerForwardingRules")
}
func (f *fakeAPI) RemoveLoadBalancerForwardingRules(context.Context, string, ...godo.ForwardingRule) error {
	return f.note("RemoveLoadBalancerForwardingRules")
}
func (f *fakeAPI) ListCertificates(context.Context) ([]do.CertificateRow, error) {
	return nil, f.note("ListCertificates")
}
func (f *fakeAPI) CreateCertificate(context.Context, do.CreateCertificateReq) (*godo.Certificate, error) {
	return &godo.Certificate{}, f.note("CreateCertificate")
}
func (f *fakeAPI) DeleteCertificate(context.Context, string) error {
	return f.note("DeleteCertificate")
}
func (f *fakeAPI) ListTags(context.Context) ([]do.TagRow, error) { return nil, f.note("ListTags") }
func (f *fakeAPI) CreateTag(context.Context, string) (*godo.Tag, error) {
	return &godo.Tag{}, f.note("CreateTag")
}
func (f *fakeAPI) DeleteTag(context.Context, string) error { return f.note("DeleteTag") }
func (f *fakeAPI) TagResources(context.Context, string, []do.TagResource) error {
	return f.note("TagResources")
}
func (f *fakeAPI) UntagResources(context.Context, string, []do.TagResource) error {
	return f.note("UntagResources")
}
func (f *fakeAPI) TagDroplets(context.Context, string, []int) error { return f.note("TagDroplets") }
func (f *fakeAPI) UntagDroplets(context.Context, string, []int) error {
	return f.note("UntagDroplets")
}
func (f *fakeAPI) ListProjects(context.Context) ([]do.ProjectRow, error) {
	return nil, f.note("ListProjects")
}
func (f *fakeAPI) GetProject(context.Context, string) (*do.ProjectRow, error) {
	return &do.ProjectRow{}, f.note("GetProject")
}
func (f *fakeAPI) CreateProject(context.Context, do.CreateProjectReq) (*godo.Project, error) {
	return &godo.Project{}, f.note("CreateProject")
}
func (f *fakeAPI) UpdateProject(context.Context, string, do.UpdateProjectReq) (*godo.Project, error) {
	return &godo.Project{}, f.note("UpdateProject")
}
func (f *fakeAPI) DeleteProject(context.Context, string) error { return f.note("DeleteProject") }
func (f *fakeAPI) ListProjectResources(context.Context, string) ([]do.ProjectResourceRow, error) {
	return nil, f.note("ListProjectResources")
}
func (f *fakeAPI) AssignProjectResources(context.Context, string, []string) error {
	return f.note("AssignProjectResources")
}
func (f *fakeAPI) ListDatabases(context.Context) ([]do.DatabaseRow, error) {
	return nil, f.note("ListDatabases")
}
func (f *fakeAPI) GetDatabase(context.Context, string) (*godo.Database, error) {
	return &godo.Database{}, f.note("GetDatabase")
}
func (f *fakeAPI) CreateDatabase(context.Context, do.CreateDatabaseReq) (*godo.Database, error) {
	return &godo.Database{}, f.note("CreateDatabase")
}
func (f *fakeAPI) DeleteDatabase(context.Context, string) error { return f.note("DeleteDatabase") }
func (f *fakeAPI) ResizeDatabase(context.Context, string, string, int) error {
	return f.note("ResizeDatabase")
}
func (f *fakeAPI) GetDatabaseFirewall(context.Context, string) ([]do.DatabaseFirewallRuleRow, error) {
	return nil, f.note("GetDatabaseFirewall")
}
func (f *fakeAPI) SetDatabaseFirewall(context.Context, string, []do.DatabaseFirewallRuleRow) error {
	return f.note("SetDatabaseFirewall")
}
func (f *fakeAPI) ListSpacesKeys(context.Context) ([]do.SpacesKeyRow, error) {
	return nil, f.note("ListSpacesKeys")
}
func (f *fakeAPI) CreateSpacesKey(context.Context, string, []do.SpacesKeyGrant) (*do.SpacesKeyRow, error) {
	return &do.SpacesKeyRow{}, f.note("CreateSpacesKey")
}
func (f *fakeAPI) DeleteSpacesKey(context.Context, string) error { return f.note("DeleteSpacesKey") }

// compile-time check that the fake still satisfies the seam.
var _ api = (*fakeAPI)(nil)

func newTestModel(t *testing.T) Model {
	t.Helper()
	m := NewModel(&fakeAPI{}, Options{DefaultRegion: "fra1"}, nil, nil, nil)
	m.width, m.height = 120, 40
	return m
}

// allStates is every screen the View switch handles.
func allStates() []state {
	return []state{
		stateDroplets, stateVolumes, stateOpsLog, stateDetails, stateCreateDroplet,
		statePickSSHKeys, stateCreateVolume, stateVolumeDetails, stateAttachVolume,
		stateResizeVolume, stateSnapshotName, stateSnapshots,
		stateReservedIPs, stateCreateReservedIP, stateAssignReservedIP,
		stateFirewalls, stateFirewallDetails, stateDomains, stateCreateDomain,
		stateDomainRecords, stateCreateRecord, stateAI, stateAccount,
		stateVPCs, stateCreateVPC, stateImages, stateAlerts,
		stateDropletSnapName, stateDropletResize, stateDropletRename, stateDropletRebuild,
		stateCreateFirewall, stateFirewallAddDroplets, stateFirewallRemoveDroplets,
		stateFirewallAddRule, stateImageTagFilter, stateImageRename, stateImageTransfer,
		stateCreateAlert, stateDropletMetrics,
		stateBrowse, stateBrowseForm, stateBrowseFilter, stateBrowseDetail,
		stateConfirm,
	}
}

// Every screen must render without panicking on an empty model — a nil map or
// slice deref here is a crash for the user, not a blank pane.
func TestViewRendersEveryState(t *testing.T) {
	for _, st := range allStates() {
		m := newTestModel(t)
		m.st = st
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("View panicked in state %d: %v", st, r)
				}
			}()
			if out := m.View(); out == "" {
				t.Errorf("state %d rendered nothing", st)
			}
		}()
	}
}

// The same, with a pane pushed, so the browser's own three screens render
// against real pane metadata rather than an empty stack.
func TestViewRendersBrowserWithAPaneOpen(t *testing.T) {
	for id := range paneRegistry {
		m := newTestModel(t)
		m.paneStack = []paneFrame{{paneID: id, sortBy: -1}}
		m.paneStack[0] = applyView(m.paneStack[0])
		m.st = stateBrowse
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("View panicked with pane %q open: %v", id, r)
				}
			}()
			if !strings.Contains(m.View(), "Keys:") {
				t.Errorf("pane %q rendered no key legend", id)
			}
		}()
	}
}

// No key press may panic, whatever screen is up.
func TestUpdateSurvivesEveryKeyInEveryState(t *testing.T) {
	keys := []tea.KeyMsg{
		{Type: tea.KeyEnter}, {Type: tea.KeyEsc}, {Type: tea.KeyTab}, {Type: tea.KeyUp},
		{Type: tea.KeyDown}, {Type: tea.KeyRunes, Runes: []rune{'r'}},
		{Type: tea.KeyRunes, Runes: []rune{'d'}}, {Type: tea.KeyRunes, Runes: []rune{'c'}},
		{Type: tea.KeyRunes, Runes: []rune{'f'}}, {Type: tea.KeyRunes, Runes: []rune{'s'}},
		{Type: tea.KeyRunes, Runes: []rune{'X'}}, {Type: tea.KeyRunes, Runes: []rune{'B'}},
		{Type: tea.KeyRunes, Runes: []rune{'y'}}, {Type: tea.KeyRunes, Runes: []rune{'g'}},
	}
	for _, st := range allStates() {
		for _, k := range keys {
			m := newTestModel(t)
			m.st = st
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("Update panicked on %v in state %d: %v", k, st, r)
					}
				}()
				m.Update(k)
			}()
		}
	}
}

func TestResourceMenuOpensFromTheDropletsTab(t *testing.T) {
	m := newTestModel(t)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	got := updated.(Model)
	if got.st != stateBrowse {
		t.Fatalf("state = %d, want stateBrowse", got.st)
	}
	if len(got.paneStack) != 1 || got.paneStack[0].paneID != paneMenu {
		t.Errorf("pane stack = %+v", got.paneStack)
	}
}

func TestEscapePopsThePaneStack(t *testing.T) {
	m := newTestModel(t)
	m, _ = m.openPane(paneMenu, paneItem{}, nil)
	m, _ = m.openPane("tags", paneItem{}, nil)
	if len(m.paneStack) != 2 {
		t.Fatalf("stack = %+v", m.paneStack)
	}
	m, _ = m.updateBrowse(tea.KeyMsg{Type: tea.KeyEsc}, nil)
	if len(m.paneStack) != 1 {
		t.Fatalf("esc should pop one level, stack = %+v", m.paneStack)
	}
	m, _ = m.updateBrowse(tea.KeyMsg{Type: tea.KeyEsc}, nil)
	if m.st != stateDroplets || len(m.paneStack) != 0 {
		t.Errorf("esc at the root should leave the browser, state = %d stack = %+v", m.st, m.paneStack)
	}
}

func TestPaneWithoutItsClientReportsInsteadOfFailing(t *testing.T) {
	m := newTestModel(t) // no spaces, inference or gradient client
	for _, id := range []string{paneSpacesBuckets, "agents", "batches"} {
		mm, _ := m.openPane(id, paneItem{}, nil)
		if mm.errText == "" {
			t.Errorf("pane %q with no client should explain itself", id)
		}
		if len(mm.paneStack) != 0 {
			t.Errorf("pane %q should not be pushed when its client is missing", id)
		}
	}
}

func TestBulkDropletActionFansOutAndReportsFailures(t *testing.T) {
	f := &fakeAPI{}
	in := formValues{"Droplet IDs": "1,2,3", "Action": "power_on"}
	status, err := runBulkDropletAction(context.Background(), paneCtx{api: f}, paneItem{}, in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(status, "3 droplet(s)") {
		t.Errorf("status = %q", status)
	}
	powerOns := 0
	for _, c := range f.calls {
		if c == "PowerOn" {
			powerOns++
		}
	}
	if powerOns != 3 {
		t.Errorf("PowerOn called %d times, want 3", powerOns)
	}

	// A failure has to name which droplets failed rather than aborting silently.
	failing := &fakeAPI{err: fmt.Errorf("nope")}
	_, err = runBulkDropletAction(context.Background(), paneCtx{api: failing}, paneItem{}, in)
	if err == nil || !strings.Contains(err.Error(), "3 of 3 failed") {
		t.Errorf("err = %v", err)
	}
}

func TestBulkDropletActionValidates(t *testing.T) {
	f := &fakeAPI{}
	ctx := context.Background()
	if _, err := runBulkDropletAction(ctx, paneCtx{api: f}, paneItem{}, formValues{"Action": "power_on"}); err == nil {
		t.Error("an empty id list should be refused")
	}
	if _, err := runBulkDropletAction(ctx, paneCtx{api: f}, paneItem{},
		formValues{"Droplet IDs": "1", "Action": "self_destruct"}); err == nil {
		t.Error("an unknown action should be refused")
	}
	if _, err := runBulkDropletAction(ctx, paneCtx{api: f}, paneItem{},
		formValues{"Droplet IDs": "1", "Action": "tag"}); err == nil {
		t.Error("tagging with no tag name should be refused")
	}
}

func TestBulkDropletActionsAreAllReachable(t *testing.T) {
	f := &fakeAPI{}
	for _, action := range bulkDropletActions {
		if err := applyDropletAction(context.Background(), f, action, 1, "arg"); err != nil {
			t.Errorf("%s: %v", action, err)
		}
	}
}
