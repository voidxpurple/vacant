package app

import "context"

type HealthStatus string

const (
	HealthStatusOK          HealthStatus = "ok"
	HealthStatusUnavailable HealthStatus = "unavailable"
)

type ProbeResult struct {
	Name string
	Up   bool
	Err  error
}

type HealthReport struct {
	Status HealthStatus
	Checks []ProbeResult
}

func (r HealthReport) OK() bool {
	return r.Status == HealthStatusOK
}

type Health struct {
	probes []Probe
}

func NewHealth(probes ...Probe) *Health {
	copied := make([]Probe, 0, len(probes))
	for _, probe := range probes {
		if probe != nil {
			copied = append(copied, probe)
		}
	}
	return &Health{probes: copied}
}

func (h *Health) Check(ctx context.Context) HealthReport {
	results := make([]ProbeResult, 0, len(h.probes))
	status := HealthStatusOK
	for _, probe := range h.probes {
		err := probe.Check(ctx)
		up := err == nil
		if !up {
			status = HealthStatusUnavailable
		}
		results = append(results, ProbeResult{
			Name: probe.Name(),
			Up:   up,
			Err:  err,
		})
	}
	return HealthReport{
		Status: status,
		Checks: results,
	}
}
