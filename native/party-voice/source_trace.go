package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// Keep identifiers comparable within this helper process without recording
// participant IDs, network credentials or media payloads.
type sourceTrace struct{ key []byte }

var traceFieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z_-]{0,39}$`)

func (t sourceTrace) fieldName(name string) string {
	if !traceFieldName.MatchString(name) {
		return "key_" + t.alias(name)
	}
	return name
}

func (t sourceTrace) alias(value string) string {
	if value == "" || value == "-" {
		return value
	}
	hash := hmac.New(sha256.New, t.key)
	hash.Write([]byte(value))
	return hex.EncodeToString(hash.Sum(nil)[:8])
}

func (t sourceTrace) controlValue(key string, value any) any {
	switch item := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(item))
		for name, child := range item {
			result[t.fieldName(name)] = t.controlValue(name, child)
		}
		return result
	case []any:
		result := make([]any, len(item))
		for index, child := range item {
			result[index] = t.controlValue(key, child)
		}
		return result
	case string, json.Number:
		switch strings.ToLower(strings.ReplaceAll(key, "_", "")) {
		case "accountid", "peerid", "bridgepeerid", "mediasubscriptionpeers", "mediapublishmentpeers",
			"mid", "msid", "msids", "ssrc", "ssrcs", "csrc", "csrcs", "trackid", "streamid", "cname", "sid", "label":
			return t.alias(fmt.Sprint(item))
		}
	}
	return nil
}

func (t sourceTrace) control(message map[string]any) {
	kind, _ := message["type"].(string)
	if kind == "" {
		kind, _ = message["eventType"].(string)
	}
	switch kind {
	case "setMediaPubSubPeers", "offerUpdated", "user_table_updated", "peerCreated", "peerDeleted",
		"dataChannelCreated", "dataChannelDeleted":
		t.write("control "+kind, t.controlValue("", message))
	}
}

func (t sourceTrace) write(label string, value any) {
	summary, err := json.Marshal(value)
	if err == nil && len(summary) <= 8192 {
		fmt.Fprintf(os.Stderr, "Sony source trace %s %s\n", label, summary)
	}
}

func (t sourceTrace) offer(offer string) {
	for _, section := range strings.Split(offer, "\nm=")[1:] {
		if !strings.HasPrefix(section, "audio ") {
			continue
		}
		attributes := make(map[string][]string)
		for _, line := range strings.Split(section, "\n")[1:] {
			if !strings.HasPrefix(line, "a=") {
				continue
			}
			name, value, _ := strings.Cut(strings.TrimSpace(line[2:]), ":")
			safeName := t.fieldName(name)
			if _, seen := attributes[safeName]; !seen {
				attributes[safeName] = nil
			}
			switch name {
			case "extmap":
				fields := strings.Fields(value)
				if len(fields) >= 2 {
					switch fields[1] {
					case "urn:ietf:params:rtp-hdrext:sdes:mid", "urn:ietf:params:rtp-hdrext:ssrc-audio-level",
						"urn:ietf:params:rtp-hdrext:csrc-audio-level":
						attributes[name] = append(attributes[name], fields[1])
					}
				}
			case "mid", "msid", "ssrc-group":
				for _, field := range strings.Fields(value) {
					attributes[name] = append(attributes[name], t.alias(field))
				}
			case "ssrc":
				ssrc, detail, _ := strings.Cut(value, " ")
				field, data, _ := strings.Cut(detail, ":")
				attributes[name] = append(attributes[name], t.alias(ssrc))
				switch field {
				case "cname", "msid", "mslabel", "label":
					for _, token := range strings.Fields(data) {
						attributes["ssrc."+field] = append(attributes["ssrc."+field], t.alias(ssrc)+"="+t.alias(token))
					}
				}
			}
		}
		t.write("offer audio", attributes)
	}
}

func (b *bridge) traceRTP(receiver *webrtc.RTPReceiver, track *webrtc.TrackRemote) func(*rtp.Packet) {
	seen := make(map[string]bool)
	var previousSSRC uint32
	var previousCSRCs []uint32
	var midExtension uint8
	for _, extension := range receiver.GetParameters().HeaderExtensions {
		if extension.URI == "urn:ietf:params:rtp-hdrext:sdes:mid" {
			midExtension = uint8(extension.ID)
			break
		}
	}
	var previousWireMID string
	return func(packet *rtp.Packet) {
		if len(seen) >= 8 {
			return
		}
		var wireMID string
		if midExtension != 0 {
			wireMID = string(packet.GetExtension(midExtension))
		}
		if len(seen) > 0 && previousSSRC == packet.SSRC && previousWireMID == wireMID &&
			slices.Equal(previousCSRCs, packet.CSRC) {
			return
		}
		previousSSRC, previousWireMID = packet.SSRC, wireMID
		previousCSRCs = append(previousCSRCs[:0], packet.CSRC...)
		sorted := slices.Clone(packet.CSRC)
		slices.Sort(sorted)
		key := fmt.Sprint(packet.SSRC, sorted, strconv.Quote(wireMID))
		if seen[key] {
			return
		}
		seen[key] = true
		var mid string
		for _, transceiver := range b.sony.GetTransceivers() {
			if transceiver.Receiver() == receiver {
				mid = transceiver.Mid()
				break
			}
		}
		csrcs := make([]string, 0, len(packet.CSRC))
		for _, csrc := range packet.CSRC {
			csrcs = append(csrcs, b.trace.alias(fmt.Sprint(csrc)))
		}
		b.trace.write("RTP", map[string]any{
			"mid": b.trace.alias(mid), "ssrc": b.trace.alias(fmt.Sprint(packet.SSRC)), "csrcs": csrcs,
			"wireMid": b.trace.alias(wireMID), "trackId": b.trace.alias(track.ID()), "streamId": b.trace.alias(track.StreamID()),
		})
	}
}
