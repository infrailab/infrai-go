// Package scheduling exposes the scheduling module: cron / queue / delayed.
package scheduling

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes scheduling.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the scheduling module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// CronCreateRequest registers a new cron job.
type CronCreateRequest struct {
	Name     string         `json:"name"`
	Cron     string         `json:"cron"`
	Target   string         `json:"target"` // webhook URL or capability id
	Payload  map[string]any `json:"payload,omitempty"`
	Overlap  string         `json:"overlap_policy,omitempty"`
}

// CronResponse carries the cron job id.
type CronResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		JobID string `json:"job_id"`
	} `json:"data,omitempty"`
}

// CronCreate registers a recurring job.
func (m *Module) CronCreate(ctx context.Context, req *CronCreateRequest) (*CronResponse, error) {
	var out CronResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/scheduling/cron",
		Body: req, Capability: "scheduling.cron.create",
	}, &out)
	return &out, err
}

// QueuePublish puts a message onto a named queue.
type QueuePublishRequest struct {
	Queue   string         `json:"queue"`
	Payload map[string]any `json:"payload"`
	DelaySec int           `json:"delay_sec,omitempty"`
}

// QueuePublish enqueues a message.
func (m *Module) QueuePublish(ctx context.Context, req *QueuePublishRequest) error {
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodPost, Path: "/v1/scheduling/queue/publish",
		Body: req, Capability: "scheduling.queue.publish",
	}, nil)
	return err
}
