package main

import (
	"testing"
	"time"

	"github.com/pion/rtp"
)

func TestSpeakerSlotReuseContinuesRTPSequence(t *testing.T) {
	now := time.Unix(100, 0)
	slot := &speakerSlot{}
	b := &bridge{speakers: []*speakerSlot{slot}}
	if b.acquireSpeaker() != slot || b.acquireSpeaker() != nil {
		t.Fatal("concurrent sources shared one Steam sender")
	}
	slot.timeline.record(&rtp.Packet{Header: rtp.Header{SequenceNumber: 65535, Timestamp: 10000}}, now)
	// An older packet may arrive out of order just before the source leaves.
	slot.timeline.record(&rtp.Packet{Header: rtp.Header{SequenceNumber: 65534, Timestamp: 8080}}, now)
	b.releaseSpeaker(slot)
	if b.acquireSpeaker() != slot {
		t.Fatal("released sender was not reused")
	}
	packet := &rtp.Packet{Header: rtp.Header{SequenceNumber: 24000, Timestamp: 100}}
	offset := slot.timeline.offset(packet, now.Add(40*time.Millisecond))
	if sequence, timestamp := packet.SequenceNumber+offset.sequence, packet.Timestamp+offset.timestamp; sequence != 0 || timestamp != 11920 {
		t.Fatalf("reused sender starts at seq=%d timestamp=%d, want 0 and 11920", sequence, timestamp)
	}
}
