package main

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestStdinCloseSignalDisabled(t *testing.T) {
	if signal := stdinCloseSignal(false, strings.NewReader("")); signal != nil {
		t.Fatal("stdinCloseSignal(false) returned a channel, want nil")
	}
}

func TestStdinCloseSignalClosesOnEOF(t *testing.T) {
	signal := stdinCloseSignal(true, strings.NewReader(""))

	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatal("stdinCloseSignal did not close after EOF")
	}
}

func TestStdinCloseSignalWaitsForOpenReader(t *testing.T) {
	reader, writer := io.Pipe()
	defer func() {
		_ = writer.Close()
	}()

	signal := stdinCloseSignal(true, reader)
	select {
	case <-signal:
		t.Fatal("stdinCloseSignal closed while stdin was still open")
	default:
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatal("stdinCloseSignal did not close after the writer closed")
	}
}
