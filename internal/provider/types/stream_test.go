package types

import (
	"context"
	"testing"
	"time"
)

// TestSendStreamChunk verifies the ctx-aware send prevents producer goroutines
// from blocking forever when a client disconnects and the channel is full (M-7).
func TestSendStreamChunkNormal(t *testing.T) {
	ch := make(chan *StreamChunk, 1)
	if !SendStreamChunk(context.Background(), ch, &StreamChunk{Delta: "hi"}) {
		t.Fatal("send should succeed with buffer available")
	}
	if got := <-ch; got.Delta != "hi" {
		t.Errorf("chunk = %+v", got)
	}
}

func TestSendStreamChunkCancelledWhenFull(t *testing.T) {
	ch := make(chan *StreamChunk, 1)
	ch <- &StreamChunk{Delta: "occupy"} // fill buffer, no consumer

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan bool, 1)
	go func() {
		done <- SendStreamChunk(ctx, ch, &StreamChunk{Delta: "blocked"})
	}()

	select {
	case ok := <-done:
		if ok {
			t.Error("send to full channel with cancelled ctx must return false")
		}
	case <-time.After(time.Second):
		t.Fatal("SendStreamChunk blocked despite cancelled context")
	}
}

func TestSendStreamChunkUnblocksOnCancel(t *testing.T) {
	ch := make(chan *StreamChunk) // unbuffered, no receiver
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan bool, 1)
	go func() {
		done <- SendStreamChunk(ctx, ch, &StreamChunk{Delta: "x"})
	}()

	time.Sleep(10 * time.Millisecond) // let the send block
	cancel()

	select {
	case ok := <-done:
		if ok {
			t.Error("send must report false after cancellation")
		}
	case <-time.After(time.Second):
		t.Fatal("SendStreamChunk did not unblock on cancellation")
	}
}
