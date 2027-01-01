package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/lan"
)

type speakerEntry struct {
	key        string // "PC" or peer Code
	profileID  string
	name       string
	subtitle   string
	isPC       bool
	canAuto    bool
	trimMS     int
	hasTrim    bool
	channel    int
	pingable   bool
	chEditable bool
}

type speakersUI struct {
	ver      *ui.Signal[int]
	pcCh     *ui.Signal[int]
	peerSigs map[string]*ui.Signal[int]
	entries  []speakerEntry
}

func newSpeakersUI() *speakersUI {
	return &speakersUI{
		ver:      ui.NewSignal(0),
		pcCh:     ui.NewSignal(0),
		peerSigs: make(map[string]*ui.Signal[int]),
	}
}

func (su *speakersUI) sigFor(code string, ch int) *ui.Signal[int] {
	sig, ok := su.peerSigs[code]
	if !ok {
		sig = ui.NewSignal(ch)
		su.peerSigs[code] = sig
		return sig
	}
	if sig.Peek() != ch {
		sig.Set(ch)
	}
	return sig
}

func (a *app) syncSpeakers() {
	su := a.speakers
	if su == nil {
		return
	}
	if a.h == nil {
		if len(su.entries) > 0 {
			su.entries = nil
			clear(su.peerSigs)
			su.ver.Set(su.ver.Peek() + 1)
		}
		return
	}
	var next []speakerEntry
	pcCh := a.h.LocalChannel()
	if su.pcCh.Peek() != pcCh {
		su.pcCh.Set(pcCh)
	}
	pcSub := "Aktif pada mode Sinkron PC + HP"
	pcEditable := false
	pcPing := false
	if a.monitor != nil {
		pcSub = "Monitor lokal · Sinkron PC + HP"
		pcEditable = true
		pcPing = true
	} else if a.liveOn.Peek() {
		pcSub = "Siaran langsung Windows (atur L/R di mode Sinkron)"
	}
	next = append(next, speakerEntry{
		key:        lan.CalTargetPC,
		profileID:  "PC",
		name:       "PC (Speaker Utama)",
		subtitle:   pcSub,
		isPC:       true,
		canAuto:    pcEditable,
		trimMS:     int(a.monitorDelay.Peek()),
		hasTrim:    pcEditable,
		channel:    pcCh,
		pingable:   pcPing,
		chEditable: pcEditable,
	})

	activeCodes := make(map[string]bool)
	peers := a.h.ActivePeers()
	for _, p := range peers {
		activeCodes[p.Code] = true
		name := p.Name
		if name == "" || strings.EqualFold(name, "localhost") {
			name = "Speaker " + p.IP
		}
		mode := "Manual (APK lama / Browser)"
		if p.CanCalibrate {
			mode = "Otomatis"
		}
		next = append(next, speakerEntry{
			key:        p.Code,
			profileID:  p.InstallID,
			name:       name,
			subtitle:   p.IP + " · " + mode,
			isPC:       false,
			canAuto:    p.CanCalibrate,
			trimMS:     p.CalTrimMS,
			hasTrim:    p.CalActive,
			channel:    p.Channel,
			pingable:   a.liveOn.Peek(),
			chEditable: true,
		})
	}
	for code := range su.peerSigs {
		if !activeCodes[code] {
			delete(su.peerSigs, code)
		}
	}

	changed := len(next) != len(su.entries)
	if !changed {
		for i := range next {
			if next[i] != su.entries[i] {
				changed = true
				break
			}
		}
	}
	if changed {
		su.entries = next
		su.ver.Set(su.ver.Peek() + 1)
	}
}

func (a *app) setSpeakerChannel(entry speakerEntry, ch int) {
	if a.h == nil {
		return
	}
	if entry.isPC {
		a.h.SetLocalChannel(ch)
	} else {
		a.h.SetPeerChannel(entry.key, ch)
	}
	a.syncSpeakers()
}

func (a *app) swapSpeakerChannels() {
	if a.h == nil {
		return
	}
	if a.h.SwapChannels() > 0 {
		a.syncSpeakers()
		a.setLine("success", "Kanal speaker Kiri dan Kanan berhasil ditukar.")
	}
}

func (a *app) speakersPage() {
	pageHeader(iconPair, "Speaker", "Kelola seluruh perangkat keluaran dan atur kanal Kiri / Kanan per speaker.", nil)

	ui.Show(func() bool { return !a.hosting.Get() }, func() {
		card(func() {
			ui.Column().Style(s.Width(s.Fill), s.PaddingY(18), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Icon(iconModeSpeaker).Style(s.Width(28), s.Height(28), s.TextColor(colorTextCaption))
				ui.Text("Belum ada sesi Host LAN aktif").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text("Mulai Host LAN dan sambungkan speaker untuk mengatur posisi Kiri / Kanan dan uji nada.").Style(s.FontSize(12), s.TextColor(colorTextMuted))
				ui.Button("Buka Host LAN").Style(primaryBtnStyle()).OnClick(func() { a.page.Set("host") })
			})
		})
	}, func() {
		card(func() {
			settingsRow("Orientasi Stereo", "Kiri / Kanan mengacu pada posisi duduk Anda menghadap speaker.", func() {
				ui.Button("Tukar L ⇄ R").Style(secondaryBtnStyle()).OnClick(a.swapSpeakerChannels)
			})
		})

		ui.Dynamic(func() {
			_ = a.speakers.ver.Get()
			entries := a.speakers.entries
			if len(entries) == 0 {
				return
			}
			for _, item := range entries {
				e := item
				card(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Grow(1), s.Shrink(1)).Children(func() {
							ic := iconModeSpeaker
							if e.isPC {
								ic = iconPC
							}
							ui.Box().Style(
								s.Width(34),
								s.Height(34),
								s.Radius(8),
								s.Background(colorCardSubtle),
								s.BorderWidth(1),
								s.BorderColor(colorDivider),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Shrink(0),
							).Children(func() {
								ui.Icon(ic).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
							})
							ui.Column().Style(s.Gap(1), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(e.name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
								ui.Text(e.subtitle).Style(s.FontSize(12), s.TextColor(colorTextMuted))
							})
						})
						if e.hasTrim {
							ui.Badge(fmt.Sprintf("%+d ms", e.trimMS))
						}
						ui.Button("Uji").Style(secondaryBtnStyle(), s.Height(30), s.PaddingX(12)).Disabled(func() bool { return !e.pingable }).OnClick(func() {
							if a.h != nil {
								a.h.PingSpeaker(e.key)
							}
						})
						if !e.isPC {
							ui.Button("Lupakan").Style(dangerBtnStyle(), s.Height(30), s.PaddingX(12)).OnClick(func() {
								a.confirm.ask(
									"Lupakan "+e.name+"?",
									"Koneksi speaker akan diputus dan izin sambung ulang 24 jam akan dicabut.",
									"Lupakan",
									true,
									func() {
										if a.h != nil {
											a.h.ForgetPeer(e.key)
											a.syncSpeakers()
										}
									},
								)
							})
						}
					})
					dividerLine()
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Text("Kanal speaker").Style(s.FontSize(12), s.TextColor(colorTextMuted))
						var sig *ui.Signal[int]
						if e.isPC {
							sig = a.speakers.pcCh
						} else {
							sig = a.speakers.sigFor(e.key, e.channel)
						}
						if e.chEditable {
							ui.Segmented(sig, lan.Channels[:]...).Label("Kanal " + e.name)
							ui.Watch(func() int { return sig.Get() }, func(v, prev int) {
								if v != prev {
									a.setSpeakerChannel(e, v)
								}
							})
						} else {
							ui.Text("Terkunci pada mode langsung").Style(s.FontSize(12), s.TextColor(colorTextCaption))
						}
					})
				})
			}
		})
	})
}
