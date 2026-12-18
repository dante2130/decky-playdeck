package main

import (
	"fmt"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"
)

// Each active Sony source owns one Steam sender, since Pion uses that
// sender's SSRC for every RTP packet written to its track.
type speakerSlot struct {
	track    *webrtc.TrackLocalStaticRTP
	busy     bool
	timeline speakerTimeline
}

func (b *bridge) prepareSpeakers(offer string, first *webrtc.TrackLocalStaticRTP) error {
	var description sdp.SessionDescription
	if err := description.UnmarshalString(offer); err != nil {
		return fmt.Errorf("read Steam audio offer: %w", err)
	}
	b.speakers = []*speakerSlot{{track: first}}
	count := 0
	for _, media := range description.MediaDescriptions {
		if media.MediaName.Media != "audio" || media.MediaName.Port.Value == 0 {
			continue
		}
		if _, sendOnly := media.Attribute("sendonly"); sendOnly {
			continue
		}
		if _, inactive := media.Attribute("inactive"); inactive {
			continue
		}
		count++
	}
	for index := 1; index < min(count, 15); index++ {
		id := fmt.Sprintf("voice_chat_%d", index)
		track, err := webrtc.NewTrackLocalStaticRTP(
			webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, id, id)
		if err != nil {
			return err
		}
		if _, err := b.local.AddTrack(track); err != nil {
			return err
		}
		b.speakers = append(b.speakers, &speakerSlot{track: track})
	}
	return nil
}

func (b *bridge) acquireSpeaker() *speakerSlot {
	b.speakerLock.Lock()
	defer b.speakerLock.Unlock()
	for _, slot := range b.speakers {
		if !slot.busy {
			slot.busy = true
			return slot
		}
	}
	return nil
}

func (b *bridge) releaseSpeaker(slot *speakerSlot) {
	b.speakerLock.Lock()
	defer b.speakerLock.Unlock()
	slot.busy = false
}

type rtpOffset struct {
	sequence  uint16
	timestamp uint32
}

type speakerTimeline struct {
	lastSequence  uint16
	lastTimestamp uint32
	lastWritten   time.Time
}

// Reusing a slot must not restart the RTP sequence space that Steam is
// already receiving. Preserve the new source's packet gaps and timing.
func (t *speakerTimeline) offset(packet *rtp.Packet, now time.Time) *rtpOffset {
	if t.lastWritten.IsZero() {
		return &rtpOffset{}
	}
	elapsedTicks := uint32(max(40, now.Sub(t.lastWritten).Milliseconds()) * 48)
	return &rtpOffset{
		sequence:  t.lastSequence + 1 - packet.SequenceNumber,
		timestamp: t.lastTimestamp + elapsedTicks - packet.Timestamp,
	}
}

func (t *speakerTimeline) record(packet *rtp.Packet, now time.Time) {
	if t.lastWritten.IsZero() || int16(packet.SequenceNumber-t.lastSequence) > 0 {
		t.lastSequence = packet.SequenceNumber
		t.lastTimestamp = packet.Timestamp
		t.lastWritten = now
	}
}
