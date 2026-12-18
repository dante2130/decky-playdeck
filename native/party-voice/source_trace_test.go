package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSonySourceTraceCorrelatesWithoutLoggingRawValues(t *testing.T) {
	trace := sourceTrace{key: []byte("first session")}
	decoder := json.NewDecoder(strings.NewReader(`{
		"payload": {"assignments": [{"peerId":"example-peer","ssrc":4294967295,"mid":"2"}],
		"sdp":"secret offer text","icePwd":"secret ICE password"}
	}`))
	decoder.UseNumber()
	var message map[string]any
	if err := decoder.Decode(&message); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(trace.controlValue("", message))
	if err != nil {
		t.Fatal(err)
	}
	got := string(encoded)
	for _, raw := range []string{"example-peer", "4294967295", "secret offer text", "secret ICE password"} {
		if strings.Contains(got, raw) {
			t.Fatalf("trace exposed %q", raw)
		}
	}
	if !strings.Contains(got, trace.alias("4294967295")) || !strings.Contains(got, trace.alias("2")) {
		t.Fatal("control identifiers cannot be matched to RTP and SDP aliases")
	}
	other := sourceTrace{key: []byte("second session")}
	if trace.alias("example-peer") == other.alias("example-peer") {
		t.Fatal("aliases must be scoped to the helper process")
	}
}
