package main

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/devices"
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
	ver        *ui.Signal[int]
	offlineVer *ui.Signal[int]
	saveError  *ui.Signal[string]
	pcCh       *ui.Signal[int]
	peerSigs   map[string]*ui.Signal[int]
	offChSigs  map[string]*ui.Signal[int]
	aliasSigs  map[string]*ui.Signal[string]
	entries    []speakerEntry
	store      *devices.Store
	storePath  string
	appliedIDs map[string]bool
	seenMeta   map[string]string
}

func newSpeakersUI() *speakersUI {
	path, _ := devices.DefaultStorePath()
	store := &devices.Store{}
	if path != "" {
		store, _ = devices.LoadSafe(path)
	}
	return &speakersUI{
		ver:        ui.NewSignal(0),
		offlineVer: ui.NewSignal(0),
		saveError:  ui.NewSignal(""),
		pcCh:       ui.NewSignal(0),
		peerSigs:   make(map[string]*ui.Signal[int]),
		offChSigs:  make(map[string]*ui.Signal[int]),
		aliasSigs:  make(map[string]*ui.Signal[string]),
		store:      store,
		storePath:  path,
		appliedIDs: make(map[string]bool),
		seenMeta:   make(map[string]string),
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

func (su *speakersUI) offlineChSig(id string, ch int) *ui.Signal[int] {
	sig, ok := su.offChSigs[id]
	if !ok {
		sig = ui.NewSignal(ch)
		su.offChSigs[id] = sig
		return sig
	}
	if sig.Peek() != ch {
		sig.Set(ch)
	}
	return sig
}

func (su *speakersUI) aliasSig(id, alias string) *ui.Signal[string] {
	sig, ok := su.aliasSigs[id]
	if !ok {
		sig = ui.NewSignal(alias)
		su.aliasSigs[id] = sig
		return sig
	}
	return sig
}

func (su *speakersUI) saveStoreWithRollback(mutate func()) error {
	if su.store == nil {
		return nil
	}
	backup := make([]devices.SavedDevice, len(su.store.Devices))
	copy(backup, su.store.Devices)
	mutate()
	if su.storePath != "" {
		if err := su.store.Save(su.storePath); err != nil {
			su.store.Devices = backup
			su.saveError.Set("Gagal menyimpan perubahan perangkat. Periksa izin penyimpanan.")
			return err
		}
		su.saveError.Set("")
	}
	return nil
}

func (su *speakersUI) isConnectedID(id string) bool {
	for _, e := range su.entries {
		if e.profileID == id {
			return true
		}
	}
	return false
}

func (su *speakersUI) offlineDevices() []devices.SavedDevice {
	if su.store == nil {
		return nil
	}
	var out []devices.SavedDevice
	for _, d := range su.store.Devices {
		if su.isConnectedID(d.ID) {
			continue
		}
		out = append(out, d)
	}
	return out
}

func (a *app) syncSpeakers() {
	su := a.speakers
	if su == nil {
		return
	}
	if a.h == nil {
		if len(su.entries) > 0 || len(su.appliedIDs) > 0 {
			su.entries = nil
			clear(su.peerSigs)
			clear(su.appliedIDs)
			clear(su.seenMeta)
			su.ver.Set(su.ver.Peek() + 1)
			su.offlineVer.Set(su.offlineVer.Peek() + 1)
		}
		return
	}

	dirty := false
	// Restore saved PC local channel once per host session.
	pcCh := a.h.LocalChannel()
	if su.store != nil && !su.appliedIDs[devices.PCDeviceID] {
		su.appliedIDs[devices.PCDeviceID] = true
		if saved, ok := su.store.Get(devices.PCDeviceID); ok {
			if saved.LastChannel != pcCh {
				a.h.SetLocalChannel(saved.LastChannel)
				pcCh = saved.LastChannel
			}
		} else {
			_, _ = su.store.Upsert(devices.SavedDevice{
				ID:          devices.PCDeviceID,
				Name:        "PC (Speaker Utama)",
				Kind:        "pc",
				LastChannel: pcCh,
				LastSeenAt:  time.Now(),
			})
			dirty = true
		}
	}

	var next []speakerEntry
	if su.pcCh.Peek() != pcCh {
		su.pcCh.Set(pcCh)
	}
	pcName := "PC (Speaker Utama)"
	if su.store != nil {
		if saved, ok := su.store.Get(devices.PCDeviceID); ok {
			pcName = saved.DisplayName()
		}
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
		profileID:  devices.PCDeviceID,
		name:       pcName,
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
	activeIDs := map[string]bool{devices.PCDeviceID: true}
	peers := a.h.ActivePeers()
	for _, p := range peers {
		activeCodes[p.Code] = true
		ch := p.Channel
		name := p.Name
		if name == "" || strings.EqualFold(name, "localhost") {
			name = "Speaker " + p.IP
		}
		if su.store != nil && len(p.InstallID) >= 16 {
			activeIDs[p.InstallID] = true
			if !su.appliedIDs[p.InstallID] {
				su.appliedIDs[p.InstallID] = true
				if saved, ok := su.store.Get(p.InstallID); ok {
					if saved.LastChannel != ch {
						a.h.SetPeerChannel(p.Code, saved.LastChannel)
						ch = saved.LastChannel
					}
					name = saved.DisplayName()
				} else {
					if _, err := su.store.Upsert(devices.SavedDevice{
						ID:          p.InstallID,
						Name:        p.Name,
						Kind:        "android",
						LastIP:      p.IP,
						LastChannel: ch,
						LastSeenAt:  time.Now(),
					}); err == nil {
						dirty = true
					}
				}
			} else if saved, ok := su.store.Get(p.InstallID); ok {
				name = saved.DisplayName()
			}
			metaKey := p.Name + "|" + p.IP
			if su.seenMeta[p.InstallID] != metaKey {
				su.seenMeta[p.InstallID] = metaKey
				if _, err := su.store.Upsert(devices.SavedDevice{
					ID:          p.InstallID,
					Name:        p.Name,
					LastIP:      p.IP,
					LastChannel: ch,
					LastSeenAt:  time.Now(),
				}); err == nil {
					dirty = true
				}
			}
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
			channel:    ch,
			pingable:   a.liveOn.Peek(),
			chEditable: true,
		})
	}
	if dirty && su.storePath != "" {
		if err := su.store.Save(su.storePath); err != nil {
			su.saveError.Set("Riwayat perangkat belum tersimpan. Periksa izin penyimpanan.")
		} else {
			su.saveError.Set("")
		}
		su.offlineVer.Set(su.offlineVer.Peek() + 1)
	}
	for code := range su.peerSigs {
		if !activeCodes[code] {
			delete(su.peerSigs, code)
		}
	}
	for id := range su.appliedIDs {
		if !activeIDs[id] {
			delete(su.appliedIDs, id)
			delete(su.seenMeta, id)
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
		su.offlineVer.Set(su.offlineVer.Peek() + 1)
	}
}

func (a *app) setSpeakerChannel(entry speakerEntry, ch int) {
	ch &= 3
	if a.h == nil {
		return
	}
	if entry.isPC {
		a.h.SetLocalChannel(ch)
	} else {
		a.h.SetPeerChannel(entry.key, ch)
	}
	if a.speakers != nil && a.speakers.store != nil && entry.profileID != "" {
		if err := a.speakers.saveStoreWithRollback(func() {
			if !a.speakers.store.SetChannel(entry.profileID, ch) {
				_, _ = a.speakers.store.Upsert(devices.SavedDevice{
					ID:          entry.profileID,
					Name:        entry.name,
					LastChannel: ch,
					LastSeenAt:  time.Now(),
				})
			}
		}); err != nil {
			a.setLine("error", "Gagal menyimpan kanal speaker: "+err.Error())
		}
	}
	a.syncSpeakers()
}

func (a *app) setOfflineDeviceChannel(id string, ch int) {
	su := a.speakers
	if su == nil || su.store == nil {
		return
	}
	if err := su.saveStoreWithRollback(func() {
		su.store.SetChannel(id, ch)
	}); err != nil {
		if saved, ok := su.store.Get(id); ok {
			su.offlineChSig(id, saved.LastChannel)
		}
		a.setLine("error", "Gagal menyimpan kanal default: "+err.Error())
		return
	}
	su.offlineVer.Set(su.offlineVer.Peek() + 1)
}

func (a *app) saveDeviceAlias(id, alias string) {
	su := a.speakers
	if su == nil || su.store == nil {
		return
	}
	if err := su.saveStoreWithRollback(func() {
		su.store.SetAlias(id, alias)
	}); err != nil {
		a.setLine("error", "Gagal menyimpan nama perangkat: "+err.Error())
		return
	}
	a.syncSpeakers()
	su.offlineVer.Set(su.offlineVer.Peek() + 1)
	a.setLine("success", "Nama perangkat diperbarui.")
}

func (a *app) deleteSavedDevice(id string) {
	su := a.speakers
	if su == nil || su.store == nil {
		return
	}
	if err := su.saveStoreWithRollback(func() {
		su.store.Delete(id)
	}); err != nil {
		a.setLine("error", "Gagal menghapus perangkat: "+err.Error())
		return
	}
	delete(su.offChSigs, id)
	delete(su.aliasSigs, id)
	su.offlineVer.Set(su.offlineVer.Peek() + 1)
	a.setLine("info", "Perangkat dihapus dari riwayat.")
}

func (a *app) swapSpeakerChannels() {
	if a.h == nil {
		return
	}
	if a.h.SwapChannels() > 0 {
		if a.speakers != nil && a.speakers.store != nil {
			if err := a.speakers.saveStoreWithRollback(func() {
				a.speakers.store.SetChannel(devices.PCDeviceID, a.h.LocalChannel())
				for _, p := range a.h.ActivePeers() {
					if len(p.InstallID) >= 16 {
						a.speakers.store.SetChannel(p.InstallID, p.Channel)
					}
				}
			}); err != nil {
				a.syncSpeakers()
				a.setLine("warning", "Kanal ditukar untuk sesi ini, tetapi belum tersimpan.")
				return
			}
		}
		a.syncSpeakers()
		a.setLine("success", "Kanal speaker Kiri dan Kanan berhasil ditukar.")
	}
}

func (a *app) speakersPage() {
	pageHeader(iconPair, "Speaker", "Kelola perangkat aktif, kanal Kiri / Kanan, dan riwayat perangkat tersimpan.", nil)
	ui.Show(func() bool { return a.speakers.saveError.Get() != "" }, func() {
		ui.Text(func() string { return a.speakers.saveError.Get() }).Style(s.TextColor(colorWarnText), s.FontSize(13))
	})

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
							// Watch runs once on mount with a zero previous value.
							ui.Watch(func() int { return sig.Get() }, func(v, _ int) {
								if v != e.channel {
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

	// Saved offline devices registry (alias, default L/R channel, delete).
	ui.Dynamic(func() {
		_ = a.speakers.offlineVer.Get()
		offline := a.speakers.offlineDevices()
		if len(offline) == 0 {
			return
		}
		card(func() {
			sectionLabel("PERANGKAT TERSIMPAN (OFFLINE)")
			for i, dev := range offline {
				d := dev
				if i > 0 {
					dividerLine()
				}
				lastSeen := "—"
				if !d.LastSeenAt.IsZero() {
					lastSeen = d.LastSeenAt.Local().Format("02 Jan 15:04")
				}
				sub := "Terakhir " + lastSeen
				if d.LastIP != "" {
					sub = d.LastIP + " · " + sub
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Gap(1), s.Grow(1), s.Shrink(1)).Children(func() {
							ui.Text(d.DisplayName()).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text(sub).Style(s.FontSize(12), s.TextColor(colorTextMuted))
						})
						aliasSig := a.speakers.aliasSig(d.ID, d.Alias)
						ui.TextInput(aliasSig).Label("Alias " + d.DisplayName()).Placeholder("Alias kustom").Style(s.MinWidth(140))
						ui.Button("Simpan").Style(secondaryBtnStyle(), s.Height(30), s.PaddingX(12)).OnClick(func() {
							a.saveDeviceAlias(d.ID, aliasSig.Peek())
						})
						ui.Button("Hapus").Style(dangerBtnStyle(), s.Height(30), s.PaddingX(12)).OnClick(func() {
							a.confirm.ask(
								"Hapus "+d.DisplayName()+"?",
								"Pengaturan kanal dan alias tersimpan untuk perangkat ini akan dihapus dari komputer ini.",
								"Hapus",
								true,
								func() { a.deleteSavedDevice(d.ID) },
							)
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
						ui.Text("Kanal default").Style(s.FontSize(12), s.TextColor(colorTextMuted))
						chSig := a.speakers.offlineChSig(d.ID, d.LastChannel)
						ui.Segmented(chSig, lan.Channels[:]...).Label("Kanal default " + d.DisplayName())
						// Writing rebuilds this card, so compare to the saved snapshot.
						ui.Watch(func() int { return chSig.Get() }, func(v, _ int) {
							if v != d.LastChannel {
								a.setOfflineDeviceChannel(d.ID, v)
							}
						})
					})
				})
			}
		})
	})
}
