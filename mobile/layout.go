package main

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/assets"
	"soryvu/internal/lan"
)

const (
	tabBroadcast = iota
	tabSpeakers
	tabReceive
	tabSettings
)

var pages = []struct{ title, icon string }{
	{"Siarkan", "waveform"}, {"Speaker", "speaker"}, {"Terima", "headphones"}, {"Setelan", "gear"},
}

func (m *mobile) layout() {
	safe := ui.Current().SafeArea().Get()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(mColorBg), s.TextColor(mColorText), s.Padding(safe.Top, safe.Right, safe.Bottom, safe.Left)).Children(func() {
		ui.DynamicOn(func() int { return m.tab.Get() }, func(tab int) {
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(0), s.Grow(1)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(18), s.Gap(14)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(pages[tab].title).Style(s.FontSize(28), s.FontWeight(s.Bold), s.Grow(1))
						ui.Icon(mIconWave).Style(s.Width(23), s.Height(23), s.TextColor(mColorAccent))
						ui.Text("Soryvu").Style(s.FontWeight(s.Semibold))
					})
					ui.Show(m.hasPending, func() {
						mCard(func() {
							ui.Text("Permintaan speaker").Style(s.FontWeight(s.Semibold))
							ui.Text(func() string { return m.hostInfo.Get() }).Style(s.FontSize(12))
							m.approval()
						})
					})
					ui.Show(func() bool {
						return m.statusKind.Get() == "error" || m.statusKind.Get() == "warning" || tab == tabReceive && !m.hosting.Get() || tab == tabBroadcast && m.hosting.Get()
					}, m.statusBar)
					switch tab {
					case tabBroadcast:
						m.hostPage()
					case tabSpeakers:
						ui.Show(m.hosting, func() {
							ui.Show(func() bool { return len(*m.activePeers.Get()) == 0 }, func() {
								m.shortcut("Belum ada speaker. Bagikan tautan atau tampilkan kode QR.", "Bagikan koneksi", tabBroadcast)
							}, m.peerList)
						}, func() { m.shortcut("Buka host LAN untuk mengatur speaker.", "Buka Siarkan", tabBroadcast) })
					case tabReceive:
						ui.Show(m.hosting, func() { m.shortcut("Tutup host LAN sebelum menerima audio.", "Kelola host", tabBroadcast) }, func() {
							ui.Show(m.connected, func() { mCard(func() { m.visual(false); m.receiverControls() }); m.audioControls() }, func() { mCard(func() { m.visual(true); m.findHost() }) })
						})
					case tabSettings:
						mCard(func() {
							ui.Text("Perangkat").Style(s.FontWeight(s.Semibold))
							ui.Text(m.deviceName).Style(s.TextColor(mColorTextMuted))
							mDivider()
							ui.Text("Palet warna").Style(s.FontWeight(s.Semibold))
							ui.Button(palettes[m.palette.Peek()].name).Style(mSecondaryBtn(), s.TextColor(mColorAccent)).OnClick(func() { m.picker.Set(true) })
						})
						m.updateControls()
					}
				})
			})
			m.miniPlayer(tab)
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(8), s.Background(mColorCardSubtle)).Children(func() {
			for i, page := range pages {
				ui.DynamicOn(func() bool { return m.tab.Get() == i }, func(on bool) {
					fg, bg := mColorTextMuted, mColorCardSubtle
					if on {
						fg, bg = mColorAccent, mColorAccentTint
					}
					ui.Column().Style(s.Width(0), s.Grow(1), s.Height(62), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Radius(18), s.Background(bg)).OnClick(func() { m.tab.Set(i) }).Children(func() {
						ui.Icon(assets.Icon(page.icon)).Style(s.Width(23), s.Height(23), s.TextColor(fg))
						ui.Text(page.title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				})
			}
		})
	})
}

func (m *mobile) shortcut(hint, label string, target int) {
	mCard(func() { ui.Text(hint); ui.Button(label).Style(mPrimaryBtn()).OnClick(func() { m.tab.Set(target) }) })
}

func (m *mobile) hostPage() {
	ui.Show(m.connected, func() { m.shortcut("Putuskan koneksi penerima sebelum menyiarkan.", "Kelola penerima", tabReceive) }, func() {
		mCard(func() {
			m.visual(false)
			ui.Show(m.hosting, func() {
				ui.Text(func() string { return fmt.Sprintf("%d speaker terhubung", len(*m.activePeers.Get())) }).Style(s.TextColor(secondaryAccent))
				m.broadcast()
			}, func() {
				ui.Text("Bagikan audio lewat Wi-Fi lokal.").Style(s.TextColor(mColorTextMuted))
				ui.Button("Buka host LAN").Style(mPrimaryBtn()).OnClick(m.openHost)
			})
		})
		ui.Show(m.hosting, func() {
			mCard(m.connection)
			ui.Show(m.trackOpen, m.audioControls)
		})
	})
}

func (m *mobile) miniPlayer(tab int) {
	ui.Show(func() bool {
		return tab != tabBroadcast && (m.capturing.Get() || m.trackOpen.Get()) || tab != tabReceive && m.connected.Get()
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(10), s.Background(mColorSecBg), s.Align(s.Center)).Children(func() {
			ui.Icon(mIconWave).Style(s.Width(24), s.Height(24), s.TextColor(mColorAccent))
			ui.Column().Style(s.Grow(1), s.Shrink(1)).OnClick(func() {
				if m.connected.Peek() {
					m.tab.Set(tabReceive)
				} else {
					m.tab.Set(tabBroadcast)
				}
			}).Children(func() {
				ui.Text(m.sourceTitle).Style(s.FontWeight(s.Semibold))
				ui.Text(m.durationLabel).Style(s.TextColor(secondaryAccent), s.FontSize(13))
			})
			ui.Button(func() string {
				if m.capturing.Get() {
					return m.liveAction()
				}
				if m.playing.Get() || m.connected.Get() && !m.paused.Get() {
					return "Jeda"
				}
				return "Lanjut"
			}).Style(mPrimaryBtn(), s.Width(92)).OnClick(func() {
				switch {
				case m.capturing.Peek():
					m.toggleLive()
				case m.connected.Peek():
					if m.paused.Peek() {
						m.command(mygo.MediaPlay)
					} else {
						m.command(mygo.MediaPause)
					}
				case m.playing.Peek():
					m.pauseTrack()
				default:
					m.resumeTrack()
				}
			})
		})
	})
}
func (m *mobile) trimButtons() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for _, b := range []struct {
			label string
			step  float64
		}{{"−1 ms", -1}, {"Reset", 0}, {"+1 ms", 1}} {
			ui.Button(b.label).Style(mSecondaryBtn(), s.Width(0), s.Grow(1)).OnClick(func() {
				v := m.trim.Peek() + b.step
				if b.step == 0 {
					v = 0
				}
				m.trim.Set(max(-10, min(350, v)))
			})
		}
	})
}
func (m *mobile) stereoMap(peers []lan.PeerInfo) {
	mCard(func() {
		ui.Text("Tata letak stereo").Style(s.FontWeight(s.Semibold), s.FontSize(17))
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			for i, c := range []s.Color{mColorAccent, secondaryAccent} {
				ui.Column().Style(s.Width(0), s.Grow(1), s.Align(s.Center), s.Padding(10), s.Gap(6), s.Background(c.Alpha(.12)), s.Radius(16)).Children(func() {
					ui.Text(lan.Channels[i+1]).Style(s.TextColor(c), s.FontWeight(s.Bold))
					found := false
					for _, p := range peers {
						if p.Channel == i+1 {
							found = true
							ui.Text(peerDisplayName(p)).Style(s.FontSize(13))
						}
					}
					if !found {
						ui.Text("—")
					}
				})
			}
		})
		ui.Button("Tukar L/R").Style(mSecondaryBtn()).OnClick(func() {
			if m.host != nil {
				m.host.SwapChannels()
				m.hostTick()
			}
		})
	})
}
