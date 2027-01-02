package main

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/audio"
	"soryvu/internal/devices"
	"soryvu/internal/lan"
	"soryvu/internal/update"
)

const outputDisabledLabel = "Nonaktif"

type network struct {
	visible, liveOn, hosting, receiving, hasPending, copied               *ui.Signal[bool]
	peerCount                                                             *ui.Signal[int]
	outputVer                                                             *ui.Signal[int]
	monitor                                                               *lan.Receiver
	extra                                                                 *audio.Output
	mirror                                                                *audio.Mirror
	device                                                                *ui.Signal[string]
	outputChoices                                                         []string
	ipChoices                                                             []string
	level                                                                 *ui.Signal[float64]
	h                                                                     *lan.Host
	r                                                                     *lan.Receiver
	end                                                                   func()
	done                                                                  <-chan error
	pending                                                               lan.Peer
	addr, link, line, lineKind, rxLine, rxLineKind, request, remote, mode *ui.Signal[string]
	channel                                                               *ui.Signal[int]
	delay, monitorDelay                                                   *ui.Signal[float64]
	monitorOn                                                             *ui.Signal[bool]
	cal                                                                   *calUI
	speakers                                                              *speakersUI
	confirm                                                               *confirmModal
	searching                                                             *ui.Signal[bool]
	searchResults                                                         *ui.Signal[*[]lan.Candidate]
	searchID                                                              int
	installID, deviceName                                                 string
	reconnect                                                             *devices.FileReconnectStore
	start                                                                 time.Time
}

func availableIPs() []string {
	ips := append(lan.Addresses(), "127.0.0.1")
	if len(ips) == 0 {
		return []string{"127.0.0.1"}
	}
	return ips
}

func availableOutputNames() []string {
	devices := audio.Outputs()
	names := make([]string, 0, len(devices)+1)
	names = append(names, outputDisabledLabel)
	for _, d := range devices {
		names = append(names, d.Name)
	}
	return names
}

func networkUI() *network {
	ips := availableIPs()
	addr := ips[0]
	id, name := devices.LoadOrCreateIdentity("Soryvu Desktop")
	str := func(v string) *ui.Signal[string] { return ui.NewSignal(v) }
	return &network{
		installID:     id,
		deviceName:    name,
		reconnect:     devices.NewFileReconnectStore(),
		visible:       ui.NewSignal(false),
		liveOn:        ui.NewSignal(false),
		hosting:       ui.NewSignal(false),
		receiving:     ui.NewSignal(false),
		hasPending:    ui.NewSignal(false),
		copied:        ui.NewSignal(false),
		peerCount:     ui.NewSignal(0),
		outputVer:     ui.NewSignal(0),
		channel:       ui.NewSignal(0),
		device:        str(outputDisabledLabel),
		outputChoices: availableOutputNames(),
		ipChoices:     ips,
		level:         ui.NewSignal(0.4),
		addr:          str(addr),
		link:          str("Host nonaktif"),
		line:          str("Gunakan alamat lengkap dengan sidik jari TLS."),
		lineKind:      str("info"),
		rxLine:        str("Masukkan alamat host beserta sidik jari TLS untuk bergabung."),
		rxLineKind:    str("info"),
		request:       str("Belum ada permintaan"),
		remote:        str(""),
		mode:          str("AUDIO LOKAL"),
		delay:         ui.NewSignal(0.0),
		monitorDelay:  ui.NewSignal(0.0),
		monitorOn:     ui.NewSignal(false),
		cal:           newCalUI(),
		speakers:      newSpeakersUI(),
		confirm:       newConfirmModal(),
		searching:     ui.NewSignal(false),
		searchResults: ui.NewSignal(new([]lan.Candidate)),
	}
}

func (a *app) setLine(kind, msg string) {
	a.lineKind.Set(kind)
	a.line.Set(msg)
}

func (a *app) setRxLine(kind, msg string) {
	a.rxLineKind.Set(kind)
	a.rxLine.Set(msg)
}

func (a *app) endLive() {
	if a.cal != nil {
		c := a.cal
		c.stop()
		if c.driver != nil {
			c.driver.detach()
			c.driver = nil
			c.running.Set(false)
			if ms, ok := c.initialTrims[lan.CalTargetPC]; ok {
				a.monitorDelay.Set(float64(ms))
			}
			c.setStatus("info", "Kalibrasi dihentikan bersama siaran.")
		}
		c.autoAppliedKey = ""
		c.lastCheck = time.Time{}
		c.manualOverride = false
		c.result = nil
		c.hasResult.Set(false)
	}
	if (a.liveOn.Peek() || a.monitor != nil) && a.h != nil {
		a.h.ClearAllCalibrations()
	}
	if a.end != nil {
		a.end()
		a.liveOn.Set(false)
		a.monitor = nil
		a.monitorOn.Set(false)
		a.end = nil
		a.done = nil
	}
}

func (a *app) clearSearch() {
	a.searchID++
	if a.searching != nil {
		a.searching.Set(false)
	}
	if a.searchResults != nil {
		a.searchResults.Set(new([]lan.Candidate))
	}
}

func (a *app) searchLAN() {
	if a.searching.Peek() || a.h != nil || a.r != nil {
		return
	}
	a.clearSearch()
	id := a.searchID
	a.searching.Set(true)
	a.setRxLine("info", "Mencari host LAN (3 detik)…")
	go func() {
		hosts, err := lan.Nearby()
		mygo.RunOnMain(func() {
			a.finishSearchLAN(id, hosts, err)
		})
	}()
}

func (a *app) finishSearchLAN(id int, hosts []lan.Candidate, err error) {
	if id != a.searchID || a.h != nil || a.r != nil {
		return
	}
	a.searching.Set(false)
	if err != nil {
		a.setRxLine("warning", "Discovery gagal. Gunakan alamat manual.")
		return
	}
	if len(hosts) == 0 {
		a.setRxLine("warning", "Host tidak ditemukan. Tekan Tampilkan 60 dtk di host lalu cari lagi.")
		return
	}
	a.searchResults.Set(&hosts)
	a.setRxLine("success", fmt.Sprintf("%d host ditemukan. Cocokkan sidik jari sebelum bergabung.", len(hosts)))
}

func (a *app) disconnect() {
	a.clearSearch()
	a.endLive()
	if a.h != nil {
		if !a.start.IsZero() {
			a.stop()
		}
		a.h.Close()
		a.h = nil
	}
	a.syncSpeakers()
	if a.r != nil {
		a.r.Close()
		a.r = nil
	}
	a.hosting.Set(false)
	a.receiving.Set(false)
	a.hasPending.Set(false)
	a.peerCount.Set(0)
	a.role.Set("local")
	a.mode.Set("AUDIO LOKAL")
	a.visible.Set(false)
	a.link.Set("Host nonaktif")
	a.request.Set("Belum ada permintaan")
	a.pending = lan.Peer{}
	a.setLine("info", "Koneksi ditutup")
}

func (a *app) startHost() {
	if a.h != nil || a.r != nil {
		a.setLine("warning", "Putuskan koneksi lama terlebih dahulu.")
		return
	}
	h, e := lan.Listen(a.addr.Peek())
	if e != nil {
		a.setLine("error", "Gagal membuka host. Periksa IP dan port 4318.")
		return
	}
	a.clearSearch()
	a.h = h
	a.hosting.Set(true)
	a.role.Set("host")
	a.peerCount.Set(0)
	a.mode.Set("HOST / 0 SPEAKER")
	a.link.Set(h.URL + "#" + h.Pin)
	if a.addr.Peek() == "127.0.0.1" {
		a.setLine("info", "USB via adb reverse tcp:4318 tcp:4318")
	} else {
		a.setLine("success", "Host aktif. Buka tautan di ponsel lalu cocokkan kode sebelum menerima.")
	}
	if a.playing {
		a.h.File(a.song.PCM, int(a.song.Rate), int(a.song.Channels), time.Now(), a.song.Player.Position())
	}
}

func (a *app) connect() {
	if a.h != nil || a.r != nil {
		a.setRxLine("warning", "Putuskan koneksi lama terlebih dahulu.")
		return
	}
	r, e := lan.JoinWithOptions(a.remote.Peek(), lan.JoinOptions{
		Identity: &lan.CalHello{ID: a.installID, Name: a.deviceName},
		Store:    a.reconnect,
	})
	if e != nil {
		a.setRxLine("error", e.Error())
		return
	}
	a.clearSearch()
	a.stop()
	a.r = r
	a.receiving.Set(true)
	a.role.Set("receiver")
	r.Volume(int(a.volume.Peek() * 100))
	r.Delay(int(a.delay.Peek()))
	r.Channel(a.channel.Peek())
	a.setRxLine("info", "Menghubungkan…")
	a.mode.Set("SPEAKER LAN")
}

func (a *app) live() { a.broadcast(false) }

func (a *app) broadcast(syncPC bool) {
	if a.h == nil {
		a.setLine("warning", "Mulai host terlebih dahulu.")
		return
	}
	if a.end != nil {
		a.endLive()
		a.setLine("info", "Audio sistem dihentikan")
		return
	}
	_, count := a.h.Peers()
	if count == 0 {
		a.setLine("warning", "Izinkan satu speaker terlebih dahulu.")
		return
	}
	a.stop()
	var local *lan.Receiver
	if syncPC {
		local = &lan.Receiver{}
		local.Volume(int(a.volume.Peek() * 100))
		local.Delay(int(a.monitorDelay.Peek()))
	}
	end, done, e := a.h.StartCapture(local)
	if e != nil {
		if syncPC {
			a.setLine("error", "Periksa CABLE Input dan speaker default Windows.")
		} else {
			a.setLine("error", "Loopback tidak tersedia. Periksa speaker Windows.")
		}
		return
	}
	if !syncPC {
		a.h.ClearAllCalibrations()
	}
	a.monitor = local
	a.monitorOn.Set(local != nil)
	a.liveOn.Set(true)
	a.end = end
	a.done = done
	if syncPC {
		a.setLine("success", "Sinkron aktif · Arahkan aplikasi sumber ke CABLE Input.")
	} else {
		a.setLine("success", "Siarkan sistem aktif · Kalibrasi menyesuaikan HP terhadap speaker PC.")
	}
}

func (a *app) tick() {
	if a.mirror != nil {
		select {
		case e := <-a.mirror.Result():
			a.mirror = nil
			if e != nil {
				a.setStatus("error", "Keluaran tambahan terputus.")
			}
		default:
		}
	}
	if a.r != nil {
		a.receiving.Set(true)
		a.role.Set("receiver")
		st := a.r.State()
		switch {
		case a.r.Ended():
			a.setRxLine("error", a.r.Status())
			a.r = nil
			a.receiving.Set(false)
			a.role.Set("local")
			a.mode.Set("AUDIO LOKAL")
		case st == lan.Reconnecting:
			a.setRxLine("warning", a.r.Status())
		case st == lan.Receiving || st == lan.Idle:
			a.setRxLine("success", a.r.Status())
		default:
			a.setRxLine("info", a.r.Status())
		}
	}
	if a.h != nil {
		a.syncSpeakers()
		a.hosting.Set(true)
		a.role.Set("host")
		a.visible.Set(a.h.Visible())
		pending, n := a.h.Peers()
		a.pending = pending
		a.peerCount.Set(n)
		if pending.Code != "" {
			a.hasPending.Set(true)
			label := pending.IP + "  ·  " + pending.Code
			if pending.Name != "" && !strings.EqualFold(pending.Name, "localhost") {
				label = pending.Name + "  ·  " + label
			}
			a.request.Set(label)
		} else {
			a.hasPending.Set(false)
			a.request.Set("Belum ada permintaan")
		}
		mode := "HOST"
		if pending.Code != "" {
			mode = "PERMINTAAN LAN"
		}
		if a.end != nil {
			mode = "AUDIO SISTEM"
			a.checkSavedCalibrationProfile()
			if a.monitor != nil {
				mode = "SINKRON"
				if a.h.HasSignal() {
					a.setLine("success", "Sinyal masuk · PC dan HP memakai jadwal yang sama.")
				} else {
					a.setLine("warning", "Mixer Windows → aplikasi sumber → CABLE Input")
				}
			}
			select {
			case <-a.done:
				a.endLive()
				a.setLine("warning", "Audio sistem terhenti")
			default:
			}
			if n == 0 && a.monitor == nil {
				a.endLive()
				a.setLine("warning", "Siaran berhenti karena semua speaker putus.")
			}
		}
		a.mode.Set(fmt.Sprintf("%s / %d SPEAKER", mode, n))
	}
	if a.playing {
		a.update()
	}
}

func (a *app) schedule() {
	p := a.song.Player
	a.start = time.Now().Add(lan.Lead)
	a.h.File(a.song.PCM, int(a.song.Rate), int(a.song.Channels), a.start, p.Position())
	a.setStatus("info", "Menyiapkan speaker…")
	scheduled := a.start
	time.AfterFunc(time.Until(scheduled), func() {
		mygo.RunOnMain(func() {
			if a.start == scheduled && a.playing {
				a.update()
			}
		})
	})
}

func (a *app) applyOutputByName(name string) {
	a.stopMirror()
	a.extra = nil
	if name == "" || name == outputDisabledLabel {
		a.device.Set(outputDisabledLabel)
		return
	}
	for _, d := range audio.Outputs() {
		if d.Name == name {
			chosen := d
			a.extra = &chosen
			a.device.Set(d.Name)
			if a.playing && a.start.IsZero() {
				a.startMirror(a.song.Player.Position())
			}
			return
		}
	}
	a.device.Set(outputDisabledLabel)
	a.setStatus("warning", "Perangkat keluaran tidak ditemukan lagi.")
}

func (a *app) stopMirror() {
	if a.mirror != nil {
		a.mirror.Stop()
		a.mirror = nil
	}
}

func (a *app) startMirror(offset time.Duration) {
	a.stopMirror()
	if a.extra == nil {
		return
	}
	m, e := a.song.MirrorTo(*a.extra, offset, int(a.level.Peek()*100))
	if e != nil {
		a.setStatus("error", "Keluaran tambahan gagal. Periksa Pengaturan.")
		a.setLine("error", e.Error())
		return
	}
	a.mirror = m
}

func (a *app) copyLink() {
	if !a.hosting.Peek() {
		return
	}
	mygo.Clipboard.WriteText(a.link.Peek())
	a.copied.Set(true)
	a.setLine("success", "Tautan host disalin ke clipboard.")
	time.AfterFunc(2*time.Second, func() {
		mygo.RunOnMain(func() { a.copied.Set(false) })
	})
}

func (a *app) hostPage() {
	pageHeader(iconRadio, "Host LAN", "Bagikan audio dari komputer ini ke ponsel atau PC lain di jaringan lokal.", nil)
	infoBar(a.lineKind, a.line)

	// Server & Shareable Address
	card(func() {
		sectionLabel("SERVER HOST (TLS 1.3)")
		settingsRow("Alamat adaptor LAN", "Pilih IP privat lokal atau 127.0.0.1 untuk USB ADB.", func() {
			ui.Select(a.addr, func() []string { return a.ipChoices }).Label("Alamat IP").Disabled(a.hosting).Style(s.MinWidth(168))
			ui.Button("Mulai host").Style(primaryBtnStyle()).Disabled(func() bool { return a.hosting.Get() || a.receiving.Get() }).OnClick(a.startHost)
			ui.Button("Putuskan").Style(dangerBtnStyle()).Disabled(func() bool { return !a.hosting.Get() && !a.receiving.Get() }).OnClick(func() {
				a.confirm.ask(
					"Putuskan sesi LAN?",
					"Host atau koneksi ke speaker LAN akan ditutup. Perangkat yang terhubung akan terputus.",
					"Putuskan",
					true,
					a.disconnect,
				)
			})
		})
		ui.Show(a.hosting, func() {
			dividerLine()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.PaddingX(12), s.PaddingY(9), s.Radius(6), s.Background(colorCardSubtle), s.BorderWidth(1), s.BorderColor(colorDivider)).Children(func() {
				ui.Text(func() string { return a.link.Get() }).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(colorAccent), s.Grow(1), s.Shrink(1))
				ui.Button(func() string {
					if a.copied.Get() {
						return "Disalin"
					}
					return "Salin"
				}).Style(secondaryBtnStyle(), s.Height(30)).OnClick(a.copyLink)
			})
			dividerLine()
			settingsRow("Discovery Android (UDP 4319)", "Tampilkan host selama 60 detik agar HP dapat menemukan alamat otomatis.", func() {
				ui.Show(a.visible, func() {
					ui.Button("Sembunyikan").Style(secondaryBtnStyle()).OnClick(func() {
						if a.h != nil {
							a.h.Hide()
							a.visible.Set(false)
						}
					})
				}, func() {
					ui.Button("Tampilkan 60 dtk").Style(secondaryBtnStyle()).OnClick(func() {
						if a.h == nil {
							a.setLine("warning", "Tekan Mulai host dahulu")
							return
						}
						if e := a.h.Show(); e != nil {
							a.setLine("error", "Discovery gagal. Periksa IP LAN dan UDP.")
							return
						}
						a.visible.Set(true)
						a.setLine("success", "Di HP, tekan Cari host dan cocokkan sidik jari.")
					})
				})
			})
		})
	})

	// Pending Pairing Request (prominent only when active)
	ui.Show(a.hasPending, func() {
		accentCard(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Text("Permintaan bergabung baru").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorAccent))
					ui.Text(func() string { return a.request.Get() }).Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(colorText))
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("Izinkan").Style(primaryBtnStyle()).OnClick(func() {
						if a.h != nil {
							a.h.Decide(a.pending.Code, true)
							a.tick()
						}
					})
					ui.Button("Tolak").Style(dangerBtnStyle()).OnClick(func() {
						if a.h != nil {
							a.h.Decide(a.pending.Code, false)
							a.tick()
						}
					})
				})
			})
		})
	}, func() {
		card(func() {
			settingsRow("Speaker terhubung", "Kelola posisi Kiri / Kanan dan uji nada pada tab Speaker.", func() {
				ui.Badge(func() string { return fmt.Sprintf("%d aktif", a.peerCount.Get()) })
				ui.Show(func() bool { return a.peerCount.Get() > 0 }, func() {
					ui.Button("Atur L/R").Style(secondaryBtnStyle(), s.Height(30)).OnClick(func() { a.page.Set("speakers") })
				})
			})
			ui.Dynamic(func() {
				_ = a.speakers.ver.Get()
				var names []string
				for _, e := range a.speakers.entries {
					if !e.isPC {
						names = append(names, e.name)
					}
				}
				if len(names) == 0 {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					for _, n := range names {
						ui.Badge(n)
					}
				})
			})
		})
	})

	// System Audio Capture
	card(func() {
		sectionLabel("SIARAN AUDIO SISTEM")
		settingsRow("Audio Windows · Utama", "Siarkan audio PC langsung tanpa Virtual Cable.", func() {
			ui.Show(a.liveOn, func() {
				ui.Button("Hentikan siaran").Style(dangerBtnStyle()).OnClick(func() {
					a.confirm.ask(
						"Hentikan siaran sistem?",
						"Siaran audio ke seluruh speaker terhubung akan dihentikan. Trim sementara di HP juga akan dibersihkan.",
						"Hentikan",
						true,
						a.live,
					)
				})
			}, func() {
				ui.Button("Siarkan sistem").Style(primaryBtnStyle()).Disabled(func() bool { return !a.hosting.Get() }).OnClick(a.live)
			})
		})
		dividerLine()
		settingsRow("Sinkron PC + HP · Lanjutan", "Gunakan Virtual Cable bila koreksi HP belum cukup.", func() {
			ui.Show(func() bool { return !a.liveOn.Get() }, func() {
				ui.Button("Sinkron PC + HP").Style(secondaryBtnStyle()).Disabled(func() bool { return !a.hosting.Get() }).OnClick(func() { a.broadcast(true) })
			})
			ui.Button("Mixer Windows").Style(secondaryBtnStyle()).OnClick(func() {
				if e := exec.Command("explorer.exe", "ms-settings:apps-volume").Start(); e != nil {
					a.setLine("error", "Buka pengaturan suara Windows secara manual.")
				}
			})
		})
		ui.Show(a.monitorOn, func() {
			dividerLine()
			sliderRow("Volume monitor PC", a.volume, 0, 1, func() string {
				return fmt.Sprintf("%.0f%%", a.volume.Get()*100)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text("Koreksi PC").Style(s.FontSize(13), s.TextColor(colorText), s.Shrink(0))
				ui.Slider(a.monitorDelay, -80, 350).Style(s.Grow(1), s.Shrink(1))
				ui.Text(func() string {
					return fmt.Sprintf("%+d ms", int(a.monitorDelay.Get()))
				}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorAccent), s.FontFeatures("tnum"), s.MinWidth(58))
				ui.Button("−40 ms").Style(secondaryBtnStyle(), s.Height(28), s.PaddingX(10)).OnClick(func() { a.monitorDelay.Set(-40) })
				ui.Button("Reset").Style(secondaryBtnStyle(), s.Height(28), s.PaddingX(10)).OnClick(func() { a.monitorDelay.Set(0) })
			})
		})
	})
	a.calibrationCard()
}

func (a *app) receiverPage() {
	pageHeader(iconModeLAN, "Speaker LAN", "Jadikan komputer ini speaker penerima dari host Soryvu lain.", nil)
	ui.Show(a.hosting, func() {
		kind := ui.NewSignal("warning")
		msg := ui.NewSignal("Mode Host LAN sedang aktif — putuskan host terlebih dahulu untuk bergabung sebagai speaker.")
		infoBar(kind, msg)
	}, func() {
		infoBar(a.rxLineKind, a.rxLine)
	})

	card(func() {
		sectionLabel("SAMBUNG KE HOST")
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.TextInput(a.remote).Label("IP host").Placeholder("IP#sidik-jari (mis. 192.168.1.10#a1b2c3...)").Style(inputStyle(), s.Grow(1), s.Shrink(1))
			ui.Button(func() string {
				if a.searching.Get() {
					return "Mencari…"
				}
				return "Cari host LAN"
			}).Style(secondaryBtnStyle()).Disabled(func() bool { return a.hosting.Get() || a.receiving.Get() || a.searching.Get() }).OnClick(a.searchLAN)
			ui.Button("Cari host DNS").Style(secondaryBtnStyle()).Disabled(func() bool { return a.hosting.Get() || a.receiving.Get() || a.searching.Get() }).OnClick(func() {
				a.clearSearch()
				id := a.searchID
				a.searching.Set(true)
				old := a.remote.Peek()
				a.setRxLine("info", "Mencari host DNS…")
				go func() {
					ip := lan.Discover()
					mygo.RunOnMain(func() {
						if id != a.searchID {
							return
						}
						a.searching.Set(false)
						if a.r != nil || a.h != nil || old != a.remote.Peek() {
							return
						}
						if ip == "" {
							a.setRxLine("warning", "Tidak ditemukan. Masukkan alamat lengkap beserta sidik jari.")
							return
						}
						a.remote.Set(ip + "#")
						a.setRxLine("success", "Host ditemukan. Tambahkan sidik jari TLS dari layar host.")
					})
				}()
			})
			ui.Button("Gabung").Style(primaryBtnStyle()).Disabled(func() bool { return a.hosting.Get() || a.receiving.Get() }).OnClick(a.connect)
			ui.Show(a.receiving, func() {
				ui.Button("Putuskan").Style(dangerBtnStyle()).OnClick(func() {
					a.confirm.ask(
						"Putuskan dari host?",
						"Koneksi ke host LAN ini akan ditutup.",
						"Putuskan",
						true,
						a.disconnect,
					)
				})
			})
		})
		ui.Dynamic(func() {
			list := *a.searchResults.Get()
			if len(list) == 0 {
				return
			}
			dividerLine()
			ui.Text("Cocokkan sidik jari TLS di layar host sebelum menekan Pilih.").Style(s.FontSize(12), s.TextColor(colorTextMuted))
			for _, item := range list {
				cand := item

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.PaddingX(10), s.PaddingY(8), s.Radius(6), s.Background(colorCardSubtle), s.BorderWidth(1), s.BorderColor(colorDivider)).Children(func() {
					ui.Column().Style(s.Gap(1), s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Text(cand.IP).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Text("Sidik jari: "+cand.Pin).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(colorTextMuted))
					})
					ui.Button("Pilih").Style(secondaryBtnStyle(), s.Height(28), s.PaddingX(12)).OnClick(func() {
						a.remote.Set(cand.IP + "#" + cand.Pin)
						a.setRxLine("info", "Alamat diisi. Klik Gabung lalu cocokkan kode di host.")
					})
				})
			}
		})
	})

	card(func() {
		sectionLabel("KELUARAN & SINKRONISASI")
		settingsRow("Kanal speaker", "Pilih Stereo atau pisahkan Kiri / Kanan untuk dua perangkat.", func() {
			ui.Segmented(a.channel, lan.Channels[:]...).Label("Kanal")
		})
		dividerLine()
		sliderRow("Otomatis + trim", a.delay, -10, 350, func() string { return fmt.Sprintf("%+d ms", int(a.delay.Get())) })
		sliderRow("Volume penerima", a.volume, 0, 1, func() string { return fmt.Sprintf("%.0f%%", a.volume.Get()*100) })
	})
}

func (a *app) settingsPage() {
	pageHeader(iconGear, "Pengaturan", "Konfigurasi keluaran tambahan, pembaruan aplikasi, dan keamanan.", nil)

	card(func() {
		sectionLabel("SPEAKER WAV TAMBAHAN")
		settingsRow("Perangkat keluaran kedua", "Salin pemutaran WAV lokal ke speaker tambahan selain output utama.", func() {
			ui.Select(a.device, func() []string {
				_ = a.outputVer.Get()
				return a.outputChoices
			}).Label("Speaker WAV tambahan").Style(s.MinWidth(220))
			ui.Watch(func() string { return a.device.Get() }, func(v, prev string) {
				if v != prev && !(a.extra == nil && v == outputDisabledLabel) && !(a.extra != nil && a.extra.Name == v) {
					a.applyOutputByName(v)
				}
			})
			ui.Button("Muat ulang").Style(secondaryBtnStyle()).OnClick(func() {
				a.outputChoices = availableOutputNames()
				a.outputVer.Set(a.outputVer.Peek() + 1)
			})
		})
		dividerLine()
		sliderRow("Volume salinan", a.level, 0, 1, func() string { return fmt.Sprintf("%.0f%%", a.level.Get()*100) })
	})

	a.savedProfilesCard()

	card(func() {
		sectionLabel("PEMBARUAN APLIKASI")
		settingsRow("Soryvu v"+update.Version, "Periksa rilis resmi bertanda tangan Ed25519 di GitHub Releases.", func() {
			ui.Button(a.updates.Label).Style(secondaryBtnStyle(), s.MinWidth(180)).OnClick(a.updates.Check)
		})
		dividerLine()
		a.updates.Controls()
	})

	card(func() {
		sectionLabel("KEAMANAN JARINGAN")
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(iconShield).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
			ui.Text("TLS 1.3 wajib pada seluruh koneksi LAN · Sidik jari SHA-256 diverifikasi · Gunakan hanya di jaringan tepercaya.").Style(s.FontSize(12), s.TextColor(colorTextMuted), s.Grow(1), s.Shrink(1))
		})
	})
}
