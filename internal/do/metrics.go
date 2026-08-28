package do

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/metrics"
)

// MetricKinds is every droplet metric the monitoring API serves, in the order
// the metrics view cycles through them.
var MetricKinds = []string{
	"cpu",
	"bandwidth",
	"filesystem_free",
	"filesystem_size",
	"load_1",
	"load_5",
	"load_15",
	"memory_cached",
	"memory_free",
	"memory_total",
	"memory_available",
}

// MetricSeries is one labelled timeline out of a metrics response. `cpu` and
// `bandwidth` return several (one per mode / per interface); the rest return
// exactly one.
type MetricSeries struct {
	Label   string
	Samples []MetricSample
}

// MetricOptions carries the extra query parameters some metric kinds need.
type MetricOptions struct {
	Interface string // bandwidth: "public" | "private"
	Direction string // bandwidth: "inbound" | "outbound"
}

// GetDropletMetric fetches one metric kind for a droplet over a window and
// returns every series it contains. Unknown kinds are rejected rather than
// silently returning nothing, mirroring the Electron client's METRIC_KINDS
// guard.
func (c *Client) GetDropletMetric(ctx context.Context, kind string, dropletID int, start, end time.Time, opts MetricOptions) ([]MetricSeries, error) {
	kind = strings.TrimSpace(kind)
	if !ValidMetricKind(kind) {
		return nil, fmt.Errorf("unknown metric: %s", kind)
	}
	args := &godo.DropletMetricsRequest{HostID: itoa(dropletID), Start: start, End: end}

	var (
		resp *godo.MetricsResponse
		err  error
	)
	switch kind {
	case "cpu":
		resp, _, err = c.godo.Monitoring.GetDropletCPU(ctx, args)
	case "bandwidth":
		resp, _, err = c.godo.Monitoring.GetDropletBandwidth(ctx, &godo.DropletBandwidthMetricsRequest{
			DropletMetricsRequest: *args,
			Interface:             defaultStr(opts.Interface, "public"),
			Direction:             defaultStr(opts.Direction, "inbound"),
		})
	case "filesystem_free":
		resp, _, err = c.godo.Monitoring.GetDropletFilesystemFree(ctx, args)
	case "filesystem_size":
		resp, _, err = c.godo.Monitoring.GetDropletFilesystemSize(ctx, args)
	case "load_1":
		resp, _, err = c.godo.Monitoring.GetDropletLoad1(ctx, args)
	case "load_5":
		resp, _, err = c.godo.Monitoring.GetDropletLoad5(ctx, args)
	case "load_15":
		resp, _, err = c.godo.Monitoring.GetDropletLoad15(ctx, args)
	case "memory_cached":
		resp, _, err = c.godo.Monitoring.GetDropletCachedMemory(ctx, args)
	case "memory_free":
		resp, _, err = c.godo.Monitoring.GetDropletFreeMemory(ctx, args)
	case "memory_total":
		resp, _, err = c.godo.Monitoring.GetDropletTotalMemory(ctx, args)
	case "memory_available":
		resp, _, err = c.godo.Monitoring.GetDropletAvailableMemory(ctx, args)
	}
	if err != nil {
		return nil, err
	}
	return toSeries(resp), nil
}

func ValidMetricKind(kind string) bool {
	for _, k := range MetricKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// toSeries flattens a metrics response into labelled series. The label is
// built from whichever metric dimensions the series carries, minus the host
// id, which is the same for every one of them.
func toSeries(resp *godo.MetricsResponse) []MetricSeries {
	if resp == nil {
		return nil
	}
	out := make([]MetricSeries, 0, len(resp.Data.Result))
	for _, series := range resp.Data.Result {
		s := MetricSeries{Label: seriesLabel(series.Metric)}
		for _, p := range series.Values {
			s.Samples = append(s.Samples, MetricSample{
				When:  p.Timestamp.Time(),
				Value: float64(p.Value),
			})
		}
		sortByTime(s.Samples)
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

func seriesLabel(metric metrics.Metric) string {
	parts := make([]string, 0, len(metric))
	for k, v := range metric {
		if k == "host_id" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s", k, v))
	}
	sort.Strings(parts)
	if len(parts) == 0 {
		return "value"
	}
	return strings.Join(parts, " ")
}
