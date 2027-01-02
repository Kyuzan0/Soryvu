// Package playbackcapture bridges Android AudioPlaybackCapture (API 29+)
// into Go via MyGo's native plugin host. On non-Android platforms it is a
// safe no-op returning Supported() == false.
package playbackcapture

// Audio format constants shared by Android capture and lan.Host.
const (
	SampleRate = 48000
	Channels   = 2
	FrameCount = 480 // 10 ms at 48 kHz
	BlockBytes = FrameCount * Channels * 2
)

// Chunk carries one 10 ms stereo PCM16 block from an active capture session.
type Chunk struct {
	ReadEndMS int64 // Native read completion, before JSON encoding and main-thread delivery.
	Session   string
	Seq       uint64
	Samples   int64
	Signal    bool
	PCM       []byte
}

// StateEvent notifies Go about session start/stop/revocation transitions.
type StateEvent struct {
	Session string `json:"session"`
	State   string `json:"state"`
	Reason  string `json:"reason"`
}
