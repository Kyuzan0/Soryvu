// Package assets holds the app's icons. They are drawn for Soryvu as SVGs;
// the PNGs are generated from those SVGs with:
//
//	go run ./tools/assets
package assets

import (
	"embed"
	"fmt"

	"github.com/egoist/mygo/ui"
)

//go:embed icons/*.svg
var icons embed.FS

// Tray icons, by application state.
var (
	//go:embed tray/idle.png
	TrayIdle []byte
	//go:embed tray/playing.png
	TrayPlaying []byte
	//go:embed tray/hosting.png
	TrayHosting []byte
	//go:embed tray/synced.png
	TraySynced []byte
)

// Icon returns an icon from the icons folder by name without the .svg suffix.
// It panics if the icon does not exist.
func Icon(name string) *ui.SVG {
	b, err := icons.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(fmt.Sprint("assets: ", err))
	}
	return ui.MustParseSVG(b)
}
