// Package streaming implements an SSE parser that delivers events on a
// channel — the natural Go idiom for streaming APIs (e.g. ai.chat stream).
//
// Usage:
//
//	events, errs := streaming.Decode(ctx, response.Body)
//	for ev := range events {
//	    fmt.Println(ev.Event, ev.Data)
//	}
//	if err := <-errs; err != nil { ... }
package streaming

import (
	"bufio"
	"context"
	"io"
	"strings"
)

// Event is one parsed SSE event.
type Event struct {
	ID    string
	Event string // "message" if no `event:` field
	Data  string // accumulated data (multi-line `data:` joined by '\n')
}

// Decode parses SSE frames from r and returns two channels: events (closed
// on EOF) and a single-element error channel (nil on clean EOF).
func Decode(ctx context.Context, r io.ReadCloser) (<-chan Event, <-chan error) {
	out := make(chan Event, 16)
	errs := make(chan error, 1)

	go func() {
		defer r.Close()
		defer close(out)
		defer close(errs)

		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 1024*1024), 16*1024*1024)
		var ev Event
		flush := func() {
			if ev.Data == "" && ev.Event == "" && ev.ID == "" {
				return
			}
			if ev.Event == "" {
				ev.Event = "message"
			}
			select {
			case out <- ev:
			case <-ctx.Done():
			}
			ev = Event{}
		}
		for sc.Scan() {
			select {
			case <-ctx.Done():
				errs <- ctx.Err()
				return
			default:
			}
			line := sc.Text()
			if line == "" {
				flush()
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue // comment
			}
			field, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "id":
				ev.ID = value
			case "event":
				ev.Event = value
			case "data":
				if ev.Data == "" {
					ev.Data = value
				} else {
					ev.Data += "\n" + value
				}
			}
		}
		flush()
		if err := sc.Err(); err != nil {
			errs <- err
		}
	}()

	return out, errs
}
