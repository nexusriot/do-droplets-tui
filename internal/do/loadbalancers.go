package do

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/digitalocean/godo"
)

type LoadBalancerRow struct {
	ID           string
	Name         string
	IP           string
	Status       string
	Region       string
	SizeUnit     int
	DropletCount int
	RuleCount    int
	Tag          string
	Created      string
}

type LoadBalancerDetails struct {
	Row                 LoadBalancerRow
	ForwardingRules     []string
	HealthCheck         string
	StickySessions      string
	Droplets            []int
	Tag                 string
	VPCUUID             string
	RedirectHTTPToHTTPS bool
	ProxyProtocol       bool
	BackendKeepalive    bool
	RawRules            []godo.ForwardingRule
}

type CreateLoadBalancerReq struct {
	Name                string
	Region              string
	ForwardingRules     []godo.ForwardingRule
	DropletIDs          []int
	Tag                 string
	SizeUnit            int
	VPCUUID             string
	RedirectHTTPToHTTPS bool
	ProxyProtocol       bool
	BackendKeepalive    bool
	HealthCheck         *godo.HealthCheck
}

func (c *Client) ListLoadBalancers(ctx context.Context) ([]LoadBalancerRow, error) {
	var out []LoadBalancerRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		lbs, resp, err := c.godo.LoadBalancers.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, lb := range lbs {
			out = append(out, loadBalancerToRow(lb))
		}
		return resp, nil
	})
	return out, err
}

func (c *Client) GetLoadBalancer(ctx context.Context, id string) (*LoadBalancerDetails, error) {
	lb, _, err := c.godo.LoadBalancers.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	d := &LoadBalancerDetails{
		Row:                 loadBalancerToRow(*lb),
		Droplets:            lb.DropletIDs,
		Tag:                 lb.Tag,
		VPCUUID:             lb.VPCUUID,
		RedirectHTTPToHTTPS: lb.RedirectHttpToHttps,
		ProxyProtocol:       lb.EnableProxyProtocol,
		BackendKeepalive:    lb.EnableBackendKeepalive,
		RawRules:            lb.ForwardingRules,
	}
	for _, r := range lb.ForwardingRules {
		d.ForwardingRules = append(d.ForwardingRules, DescribeForwardingRule(r))
	}
	if hc := lb.HealthCheck; hc != nil {
		d.HealthCheck = fmt.Sprintf("%s:%d%s every %ds, timeout %ds, up %d / down %d",
			hc.Protocol, hc.Port, hc.Path, hc.CheckIntervalSeconds,
			hc.ResponseTimeoutSeconds, hc.HealthyThreshold, hc.UnhealthyThreshold)
	}
	if ss := lb.StickySessions; ss != nil && ss.Type != "" {
		d.StickySessions = ss.Type
		if ss.CookieName != "" {
			d.StickySessions += fmt.Sprintf(" (%s, %ds)", ss.CookieName, ss.CookieTtlSeconds)
		}
	}
	return d, nil
}

func (c *Client) CreateLoadBalancer(ctx context.Context, r CreateLoadBalancerReq) (*godo.LoadBalancer, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return nil, errEmpty("load balancer name")
	}
	if len(r.ForwardingRules) == 0 {
		return nil, errString("at least one forwarding rule is required")
	}
	req := &godo.LoadBalancerRequest{
		Name:                   name,
		Region:                 strings.TrimSpace(r.Region),
		ForwardingRules:        r.ForwardingRules,
		RedirectHttpToHttps:    r.RedirectHTTPToHTTPS,
		EnableProxyProtocol:    r.ProxyProtocol,
		EnableBackendKeepalive: r.BackendKeepalive,
		HealthCheck:            r.HealthCheck,
	}
	if r.SizeUnit > 0 {
		req.SizeUnit = uint32(r.SizeUnit)
	}
	// droplet_ids and tag are mutually exclusive; the tag wins if both arrive.
	if tag := strings.TrimSpace(r.Tag); tag != "" {
		req.Tag = tag
	} else if len(r.DropletIDs) > 0 {
		req.DropletIDs = r.DropletIDs
	}
	if v := strings.TrimSpace(r.VPCUUID); v != "" {
		req.VPCUUID = v
	}
	lb, _, err := c.godo.LoadBalancers.Create(ctx, req)
	return lb, err
}

func (c *Client) DeleteLoadBalancer(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errEmpty("load balancer id")
	}
	_, err := c.godo.LoadBalancers.Delete(ctx, id)
	return err
}

func (c *Client) AddLoadBalancerDroplets(ctx context.Context, id string, dropletIDs ...int) error {
	_, err := c.godo.LoadBalancers.AddDroplets(ctx, strings.TrimSpace(id), dropletIDs...)
	return err
}

func (c *Client) RemoveLoadBalancerDroplets(ctx context.Context, id string, dropletIDs ...int) error {
	_, err := c.godo.LoadBalancers.RemoveDroplets(ctx, strings.TrimSpace(id), dropletIDs...)
	return err
}

func (c *Client) AddLoadBalancerForwardingRules(ctx context.Context, id string, rules ...godo.ForwardingRule) error {
	_, err := c.godo.LoadBalancers.AddForwardingRules(ctx, strings.TrimSpace(id), rules...)
	return err
}

func (c *Client) RemoveLoadBalancerForwardingRules(ctx context.Context, id string, rules ...godo.ForwardingRule) error {
	_, err := c.godo.LoadBalancers.RemoveForwardingRules(ctx, strings.TrimSpace(id), rules...)
	return err
}

func loadBalancerToRow(lb godo.LoadBalancer) LoadBalancerRow {
	row := LoadBalancerRow{
		ID:           lb.ID,
		Name:         lb.Name,
		IP:           lb.IP,
		Status:       lb.Status,
		SizeUnit:     int(lb.SizeUnit),
		DropletCount: len(lb.DropletIDs),
		RuleCount:    len(lb.ForwardingRules),
		Tag:          lb.Tag,
		Created:      lb.Created,
	}
	if lb.Region != nil {
		row.Region = lb.Region.Slug
	}
	return row
}

// DescribeForwardingRule renders one rule the way the load-balancer detail
// view shows it.
func DescribeForwardingRule(r godo.ForwardingRule) string {
	s := fmt.Sprintf("%s:%d -> %s:%d", r.EntryProtocol, r.EntryPort, r.TargetProtocol, r.TargetPort)
	if r.CertificateID != "" {
		id := r.CertificateID
		if len(id) > 8 {
			id = id[:8] + "..."
		}
		s += " cert:" + id
	}
	if r.TlsPassthrough {
		s += " (tls passthrough)"
	}
	return s
}

// ParseForwardingRules parses "80:http->8080:http, 443:https->8080:http" into
// forwarding rules. The shorter "80->8080" also works: the entry side defaults
// to http and the target side follows the entry protocol (https terminating at
// http, which is what the console does).
func ParseForwardingRules(spec string) ([]godo.ForwardingRule, error) {
	var out []godo.ForwardingRule
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		left, right, ok := strings.Cut(part, "->")
		left, right = strings.TrimSpace(left), strings.TrimSpace(right)
		if !ok || left == "" || right == "" {
			return nil, fmt.Errorf("bad forwarding rule: %s", part)
		}
		entryPort, entryProto, err := forwardingSide(left, "http")
		if err != nil {
			return nil, err
		}
		targetDefault := entryProto
		if entryProto == "https" {
			targetDefault = "http"
		}
		targetPort, targetProto, err := forwardingSide(right, targetDefault)
		if err != nil {
			return nil, err
		}
		out = append(out, godo.ForwardingRule{
			EntryProtocol:  entryProto,
			EntryPort:      entryPort,
			TargetProtocol: targetProto,
			TargetPort:     targetPort,
		})
	}
	if len(out) == 0 {
		return nil, errString("at least one forwarding rule is required")
	}
	return out, nil
}

func forwardingSide(s, defaultProto string) (int, string, error) {
	portStr, proto, _ := strings.Cut(s, ":")
	portStr = strings.TrimSpace(portStr)
	proto = strings.ToLower(strings.TrimSpace(proto))
	if proto == "" {
		proto = defaultProto
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return 0, "", fmt.Errorf("bad port: %s", portStr)
	}
	return port, proto, nil
}
