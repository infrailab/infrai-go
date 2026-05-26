// Package video exposes video processing: transcode / clip / thumbnail.
package video

import (
	"context"
	"net/http"

	"github.com/infrailab/infrai-go/transport"
)

// Module exposes video.* capabilities.
type Module struct{ rt *transport.Transport }

// New constructs the video module.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// TranscodeRequest transcodes a source URL into a target profile.
type TranscodeRequest struct {
	SourceURL string `json:"source_url"`
	Quality   string `json:"quality,omitempty"`
	Aspect    string `json:"aspect_ratio,omitempty"`
	Format    string `json:"format,omitempty"`
}

// JobResponse carries the async job id.
type JobResponse struct {
	Ok   bool `json:"ok"`
	Data *struct {
		JobID  string `json:"job_id"`
		Status string `json:"status"`
		URL    string `json:"url,omitempty"`
	} `json:"data,omitempty"`
}

// Status returns job status.
func (m *Module) Status(ctx context.Context, jobID string) (*JobResponse, error) {
	var out JobResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method: http.MethodGet, Path: "/v1/video/jobs/" + jobID,
		Capability: "video.status", PathParams: map[string]string{"id": jobID}, NoIdemKey: true,
	}, &out)
	return &out, err
}
