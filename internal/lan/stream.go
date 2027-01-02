package lan

import (
	"encoding/binary"
	"net/http"
	"strconv"
	"time"
)

// Record: sequence (u32), presentation time (Unix ms, u64), flags (u32),
// 480 interleaved stereo PCM16 frames. All fields are little-endian.
const recordSize = 16 + LiveBytes

func (h *Host) stream(w http.ResponseWriter, r *http.Request, key string, epoch int) {
	want, _ := strconv.Atoi(r.URL.Query().Get("epoch"))
	if want != epoch {
		w.WriteHeader(http.StatusConflict)
		return
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	if rc.Flush() != nil {
		return
	}
	var wire [recordSize]byte
	last := 0
	heartbeat := time.NewTicker(time.Second)
	defer heartbeat.Stop()
	for {
		h.mu.Lock()
		peer := h.peers[key]
		if h.mode != "live" || h.epoch != epoch || peer == nil || !peer.allowed || time.Since(peer.seen) > 12*time.Second {
			h.mu.Unlock()
			return
		}
		wake := h.wake
		// Existing receivers treat bit 0 as a final timestamp. Phone capture
		// uses that same schedule without enabling the PC cable monitor.
		finalTimestamp := h.shared || h.fastMobile
		peerCode := peer.Code
		peerChannel := peer.Channel & 3
		var pkt Packet
		if n := len(h.ring); n > 0 {
			newest := h.ring[n-1]
			if newest.Seq > last {
				pkt = newest
				if last > 0 && newest.Seq-last <= min(n, 5) {
					pkt = h.ring[n-(newest.Seq-last)]
				}
			}
		}
		h.mu.Unlock()
		if pkt.Seq == 0 {
			select {
			case <-wake:
			case <-r.Context().Done():
				return
			case <-heartbeat.C:
			}
			continue
		}
		last = pkt.Seq
		if pkt.At+10 < time.Now().UnixMilli() {
			continue
		}
		binary.LittleEndian.PutUint32(wire[:], uint32(pkt.Seq))
		binary.LittleEndian.PutUint64(wire[4:], uint64(pkt.At))
		if finalTimestamp {
			wire[12] = 1
		}
		if pkt.Target != "" && pkt.Target != CalTargetAll && pkt.Target != peerCode {
			clear(wire[16:])
		} else if peerChannel != ChannelStereo {
			applyChannelPCM(wire[16:], pkt.PCM, peerChannel)
		} else {
			copy(wire[16:], pkt.PCM)
		}
		rc.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if _, e := w.Write(wire[:]); e != nil {
			return
		}
		if rc.Flush() != nil {
			return
		}
	}
}
