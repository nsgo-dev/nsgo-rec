//go:build windows || linux

package recorder

import "testing"

// useEncoder registers e for the rest of the test and the one registered before it afterwards.
func useEncoder(t *testing.T, e Encoder) {
	t.Helper()
	encoders.mu.Lock()
	prev := encoders.e
	encoders.e = e
	encoders.mu.Unlock()
	t.Cleanup(func() { RegisterEncoder(prev) })
}

// The Windows and Linux recorders write through ffsink without the app importing anything for it.
func TestFFsinkEncoderRegistered(t *testing.T) {
	enc, err := registeredEncoder()
	if err != nil {
		t.Fatalf("registeredEncoder: %v", err)
	}
	if _, ok := enc.(ffsinkEncoder); !ok {
		t.Fatalf("registered encoder is %T, want ffsinkEncoder", enc)
	}
}
