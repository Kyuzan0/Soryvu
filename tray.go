package main

import (
	"log"

	"github.com/egoist/mygo"
	"soryvu/assets"
)

func (a *app) trayState() (key string, icon []byte, tip string) {
	switch {
	case a.r != nil:
		return "synced", assets.TraySynced, "Soryvu — Speaker LAN aktif"
	case a.h != nil:
		return "hosting", assets.TrayHosting, "Soryvu — Host LAN aktif"
	case a.playing:
		return "playing", assets.TrayPlaying, "Soryvu — Memutar audio"
	default:
		return "idle", assets.TrayIdle, "Soryvu — Siaga"
	}
}

func (a *app) trayMenu(w *mygo.Window) *mygo.Menu {
	items := []*mygo.MenuItem{
		{
			ID:    "show",
			Label: "Buka Soryvu",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if w != nil {
					w.Show()
					w.Focus()
				}
			},
		},
		mygo.Separator(),
		{
			ID:       "toggle",
			Label:    "Putar / Jeda",
			Disabled: a.song == nil || a.r != nil || a.end != nil,
			Click:    func(*mygo.MenuItem, *mygo.Window) { a.toggle() },
		},
		{
			ID:       "stop",
			Label:    "Berhenti",
			Disabled: a.song == nil,
			Click:    func(*mygo.MenuItem, *mygo.Window) { a.stop() },
		},
	}
	if a.h != nil || a.r != nil {
		items = append(items, &mygo.MenuItem{
			ID:    "disconnect",
			Label: "Putuskan sesi LAN",
			Click: func(*mygo.MenuItem, *mygo.Window) { a.disconnect() },
		})
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			ID:    "quit",
			Label: "Keluar",
			Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
		},
	)
	return mygo.NewMenu(items)
}

func (a *app) setupTray(w *mygo.Window) {
	key, icon, tip := a.trayState()
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "main",
		Icon:    icon,
		ToolTip: tip,
		Menu:    a.trayMenu(w),
	})
	if err != nil {
		log.Println("tray:", err)
		return
	}
	a.tray = tray
	a.trayKey = key
	tray.OnClick(func() {
		w.Show()
		w.Focus()
	})
	tray.OnMenuWillOpen(func() {
		tray.SetMenu(a.trayMenu(w))
	})
}

func (a *app) syncTray() {
	if a.tray == nil {
		return
	}
	key, icon, tip := a.trayState()
	if key == a.trayKey {
		return
	}
	if err := a.tray.SetIcon(icon, false); err != nil {
		log.Println("tray icon:", err)
	}
	a.tray.SetToolTip(tip)
	a.trayKey = key
}
