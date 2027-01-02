//go:build android

package playbackcapture

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"

	"github.com/egoist/mygo"
)

type rawChunk struct {
	ReadEndMS int64  `json:"readEndMs"`
	Session   string `json:"session"`
	Seq       uint64 `json:"seq"`
	Samples   int64  `json:"samples"`
	Signal    bool   `json:"signal"`
	PCM       string `json:"pcm"`
}

var (
	regOnce sync.Once
	mu      sync.Mutex
	onChunk func(Chunk)
	onState func(StateEvent)
)

func ensureListeners() {
	regOnce.Do(func() {
		n := mygo.Native("playbackcapture")
		n.On("chunk", func(data []byte) {
			var rc rawChunk
			if json.Unmarshal(data, &rc) != nil || rc.PCM == "" {
				return
			}
			pcm, err := base64.StdEncoding.DecodeString(rc.PCM)
			if err != nil || len(pcm) == 0 {
				return
			}
			mu.Lock()
			cb := onChunk
			mu.Unlock()
			if cb != nil {
				cb(Chunk{
					ReadEndMS: rc.ReadEndMS,
					Session:   rc.Session,
					Seq:       rc.Seq,
					Samples:   rc.Samples,
					Signal:    rc.Signal,
					PCM:       pcm,
				})
			}
		})
		n.On("state", func(data []byte) {
			var ev StateEvent
			if json.Unmarshal(data, &ev) != nil {
				return
			}
			mu.Lock()
			cb := onState
			mu.Unlock()
			if cb != nil {
				cb(ev)
			}
		})
	})
}

// Supported reports whether the Android device supports AudioPlaybackCapture (API 29+).
func Supported() bool {
	var res struct {
		Supported bool `json:"supported"`
	}
	if err := mygo.Native("playbackcapture").Call(context.Background(), "isSupported", nil, &res); err != nil {
		return false
	}
	return res.Supported
}

// Start prompts for permissions/MediaProjection consent and starts streaming
// 10 ms stereo PCM16 blocks to chunkCB. It returns the active session ID.
func Start(session string, chunkCB func(Chunk), stateCB func(StateEvent)) (string, error) {
	ensureListeners()
	mu.Lock()
	onChunk = chunkCB
	onState = stateCB
	mu.Unlock()

	var res struct {
		Session string `json:"session"`
	}
	if err := mygo.Native("playbackcapture").Call(context.Background(), "start", map[string]string{"session": session}, &res); err != nil {
		return "", err
	}
	if res.Session == "" || res.Session != session {
		return "", errors.New("sesi capture tidak mengembalikan ID")
	}
	return res.Session, nil
}

// Stop terminates the active capture session cleanly and releases locks/service.
func Stop(session string) {
	_ = mygo.Native("playbackcapture").Call(context.Background(), "stop", map[string]string{"session": session}, nil)
}
