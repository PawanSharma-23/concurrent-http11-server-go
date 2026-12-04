package server

import "sync/atomic"

type Counters struct {
	TotalConnections  atomic.Uint64
	ActiveConnections atomic.Int64
	TotalRequests     atomic.Uint64
	TotalErrors       atomic.Uint64
}

type Snapshot struct {
	TotalConnections  uint64  `json:"total_connections"`
	ActiveConnections int64   `json:"active_connections"`
	TotalRequests     uint64  `json:"total_requests"`
	TotalErrors       uint64  `json:"total_errors"`
	ErrorRate         float64 `json:"error_rate"`
}

func (c *Counters) Snapshot() Snapshot {
	requests := c.TotalRequests.Load()
	errors := c.TotalErrors.Load()
	rate := 0.0
	if requests > 0 {
		rate = float64(errors) / float64(requests)
	}
	return Snapshot{
		TotalConnections:  c.TotalConnections.Load(),
		ActiveConnections: c.ActiveConnections.Load(),
		TotalRequests:     requests,
		TotalErrors:       errors,
		ErrorRate:         rate,
	}
}
