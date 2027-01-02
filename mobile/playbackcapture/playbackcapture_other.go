//go:build !android

package playbackcapture

import "errors"

// Supported reports whether AudioPlaybackCapture is supported on this platform.
func Supported() bool { return false }

// Start is unavailable outside Android.
func Start(string, func(Chunk), func(StateEvent)) (string, error) {
	return "", errors.New("capture audio HP hanya tersedia di Android 10+")
}

// Stop is a no-op outside Android.
func Stop(string) {}
