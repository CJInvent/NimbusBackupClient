package main

// The tray's view of the service (3.12): a run's percentage every 3 s (the
// same poll the window uses), and once a minute the last finished run, the
// next scheduled one, the brand and the storage fault.

import (
	"strings"
	"time"

	"nimbusbackup/gui/api"
)

// trayActive reads the run in flight into s; false when the service does not
// answer.
func (c *Console) trayActive(s *trayState) bool {
	if c.api == nil {
		return false
	}
	resp, err := c.api.GetActiveRuns()
	if err != nil {
		return false
	}
	s.Running, s.Percent = false, 0
	for _, r := range resp.Runs {
		if r.Running() {
			s.Running, s.Percent = true, int(r.Percent+0.5)
			break
		}
	}
	return true
}

// traySlow reads the last finished run, the next scheduled one, the brand
// and the storage fault into s.
func (c *Console) traySlow(s *trayState, now time.Time) {
	if c.api == nil {
		return
	}
	if resp, err := c.api.GetRecentRuns(30); err == nil {
		s.LastAt = nil
		for _, r := range resp.Runs {
			if r.State == api.RunDone && !r.EndedAt.IsZero() {
				at := r.EndedAt
				s.LastAt, s.LastOK, s.LastWarn = &at, r.Success, r.Warning
				break
			}
		}
	}
	s.NextAt = nil
	consider := func(iso string) {
		if t, err := time.Parse(time.RFC3339, iso); err == nil && t.After(now) && (s.NextAt == nil || t.Before(*s.NextAt)) {
			s.NextAt = &t
		}
	}
	if jobs, err := c.api.GetScheduledJobs(); err == nil {
		for _, j := range jobs {
			if j.Enabled {
				consider(j.NextRun)
			}
		}
	}
	cp, err := c.api.GetControlPlaneStatus()
	if err != nil {
		return
	}
	s.Product = neutralProduct
	if b, ok := cp["branding"].(map[string]interface{}); ok {
		if name, _ := b["product_name"].(string); strings.TrimSpace(name) != "" {
			s.Product = strings.TrimSpace(name)
		}
	}
	if enrolled, _ := cp["enrolled"].(bool); enrolled {
		if jobs, err := c.api.GetManagedJobs(); err == nil {
			for _, j := range jobs {
				consider(j.NextRun)
			}
		}
	}
	if st, ok := cp["storage_identity"].(map[string]interface{}); ok {
		e, _ := st["error"].(string)
		s.StorageFault = e != ""
	}
}
