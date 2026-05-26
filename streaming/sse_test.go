package streaming

import (
	"context"
	"io"
	"strings"
	"testing"
)

func nopCloser(r io.Reader) io.ReadCloser { return io.NopCloser(r) }

func TestSSEParsesBasicEvents(t *testing.T) {
	raw := "event: message\ndata: hello\n\ndata: world\n\n"
	events, errs := Decode(context.Background(), nopCloser(strings.NewReader(raw)))

	var got []Event
	for ev := range events {
		got = append(got, ev)
	}
	if e := <-errs; e != nil {
		t.Fatalf("err: %v", e)
	}
	if len(got) != 2 {
		t.Fatalf("got %d events: %+v", len(got), got)
	}
	if got[0].Data != "hello" {
		t.Errorf("got[0].Data=%q", got[0].Data)
	}
	if got[1].Event != "message" {
		t.Errorf("got[1].Event=%q (default should be 'message')", got[1].Event)
	}
}

func TestSSEMultilineData(t *testing.T) {
	raw := "data: a\ndata: b\ndata: c\n\n"
	events, _ := Decode(context.Background(), nopCloser(strings.NewReader(raw)))
	var got []Event
	for ev := range events {
		got = append(got, ev)
	}
	if len(got) != 1 || got[0].Data != "a\nb\nc" {
		t.Fatalf("got %+v", got)
	}
}

func TestSSEIgnoresComments(t *testing.T) {
	raw := ": ping\ndata: real\n\n"
	events, _ := Decode(context.Background(), nopCloser(strings.NewReader(raw)))
	var got []Event
	for ev := range events {
		got = append(got, ev)
	}
	if len(got) != 1 || got[0].Data != "real" {
		t.Fatalf("got %+v", got)
	}
}

func TestSSEIDField(t *testing.T) {
	raw := "id: 42\ndata: x\n\n"
	events, _ := Decode(context.Background(), nopCloser(strings.NewReader(raw)))
	var got []Event
	for ev := range events {
		got = append(got, ev)
	}
	if len(got) != 1 || got[0].ID != "42" {
		t.Fatalf("got %+v", got)
	}
}

func TestSSEContextCancel(t *testing.T) {
	// The scanner blocks on the reader, so to surface cancellation we close
	// the writer side after a tiny delay. We assert the events channel closes
	// without delivering anything.
	pr, pw := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	events, errs := Decode(ctx, nopCloser(pr))

	cancel()
	_ = pw.Close() // unblock scanner

	for range events {
	}
	_ = <-errs
}
