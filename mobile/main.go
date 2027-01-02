package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/backgroundaudio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/assets"
	"soryvu/internal/audio"
	"soryvu/internal/devices"
	"soryvu/internal/lan"
	"soryvu/internal/update"
	"soryvu/mobile/playbackcapture"
)

var (
	mColorBg           = s.Hex("#10161A")
	mColorCard         = s.Hex("#192329")
	mColorCardBorder   = s.Hex("#2A3A43")
	mColorCardSubtle   = s.Hex("#131C21")
	mColorDivider      = s.Hex("#26353D")
	mColorInputBg      = s.Hex("#11191E")
	mColorInputBorder  = s.Hex("#384B55")
	mColorAccent       = s.Hex("#53D9B0")
	mColorAccentHover  = s.Hex("#6FE5C2")
	mColorAccentPress  = s.Hex("#42C49D")
	mColorAccentText   = s.Hex("#0B241E")
	mColorAccentTint   = s.RGBA(83, 217, 176, 0.12)
	mColorAccentLine   = s.RGBA(83, 217, 176, 0.42)
	mColorText         = s.Hex("#EDF5F4")
	mColorTextMuted    = s.Hex("#9EB3BC")
	mColorSecBg        = s.Hex("#23313A")
	mColorSecHover     = s.Hex("#2C3E49")
	mColorSecPress     = s.Hex("#1C2830")
	mColorSecBorder    = s.Hex("#3A4F5A")
	mColorDangerBg     = s.Hex("#3B1E24")
	mColorDangerHover  = s.Hex("#4A252D")
	mColorDangerPress  = s.Hex("#30181D")
	mColorDangerBorder = s.Hex("#7D3A46")
	mColorDangerText   = s.Hex("#FFB8C1")
	mColorWarnBg       = s.RGBA(245, 185, 66, 0.12)
	mColorWarnBorder   = s.RGBA(245, 185, 66, 0.42)
	mColorWarnText     = s.Hex("#F7CE76")
	mColorInfoBg       = s.RGBA(96, 195, 252, 0.11)
	mColorInfoBorder   = s.RGBA(96, 195, 252, 0.36)
	mColorInfoText     = s.Hex("#8ED7FF")
)

var (
	mIconWave    = assets.Icon("waveform")
	mIconShield  = assets.Icon("shield")
	mIconInfo    = assets.Icon("info")
	mIconCheck   = assets.Icon("check")
	mIconWarning = assets.Icon("warning")
	mIconCross   = assets.Icon("cross")
	mIconSpeaker = assets.Icon("speaker")
	mIconRadio   = assets.Icon("radio")
	mIconLatency = assets.Icon("latency")
	mIconStereo  = assets.Icon("stereo")
	mIconLink    = assets.Icon("link")
)

func mobileTheme() *ui.Theme {
	t := ui.DarkTheme().WithAccent(mColorAccent)
	t.Background = mColorBg
	t.Surface = mColorSecBg
	t.SurfaceHover = mColorSecHover
	t.SurfacePressed = mColorSecPress
	t.Border = mColorSecBorder
	t.Text = mColorText
	t.TextMuted = mColorTextMuted
	t.AccentText = mColorAccentText
	return t
}

func mPrimaryBtn() s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.Height(46),
		s.Radius(8),
		s.Background(mColorAccent),
		s.TextColor(mColorAccentText),
		s.FontWeight(s.Semibold),
		s.FontSize(14),
		s.Hover(s.Background(mColorAccentHover)),
		s.Pressed(s.Background(mColorAccentPress)),
	)
}

func mSecondaryBtn() s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.Height(44),
		s.Radius(8),
		s.Background(mColorSecBg),
		s.TextColor(mColorText),
		s.BorderWidth(1),
		s.BorderColor(mColorSecBorder),
		s.FontWeight(s.Medium),
		s.FontSize(14),
		s.Hover(s.Background(mColorSecHover)),
		s.Pressed(s.Background(mColorSecPress)),
	)
}

func mDangerBtn() s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.Height(44),
		s.Radius(8),
		s.Background(mColorDangerBg),
		s.TextColor(mColorDangerText),
		s.BorderWidth(1),
		s.BorderColor(mColorDangerBorder),
		s.FontWeight(s.Medium),
		s.FontSize(14),
		s.Hover(s.Background(mColorDangerHover)),
		s.Pressed(s.Background(mColorDangerPress)),
	)
}

func mInputStyle() s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.Height(44),
		s.PaddingX(12),
		s.Radius(8),
		s.Background(mColorInputBg),
		s.TextColor(mColorText),
		s.BorderWidth(1),
		s.BorderColor(mColorInputBorder),
		s.FontSize(13),
		s.FocusWithin(s.BorderColor(mColorAccent)),
	)
}

func mCard(fn func()) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(12),
		s.Background(mColorCard),
		s.BorderWidth(1),
		s.BorderColor(mColorCardBorder),
		s.Radius(12),
	).Children(fn)
}

func mSectionLabel(text string) {
	ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(mColorTextMuted), s.LetterSpacing(0.6))
}

func mDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(mColorDivider))
}

type mobile struct {
	updates                            *update.Controller
	visible, searching                 *ui.Signal[bool]
	results                            *ui.Signal[*[]lan.Candidate]
	searchID                           int
	host                               *lan.Host
	hosting, hasPending                *ui.Signal[bool]
	capturing, captureSupported        *ui.Signal[bool]
	captureStatsText                   *ui.Signal[string]
	activePeers                        *ui.Signal[*[]lan.PeerInfo]
	captureGen                         int
	captureStarting                    bool
	captureSession                     string
	capturePump                        *capturePump
	pending                            lan.Peer
	track                              *audio.Song
	start                              time.Time
	hostInfo                           *ui.Signal[string]
	channel                            *ui.Signal[int]
	receiver                           *lan.Receiver
	address, status, statusKind        *ui.Signal[string]
	connected, paused, copied          *ui.Signal[bool]
	volume, trim                       *ui.Signal[float64]
	autoTrimText                       *ui.Signal[string]
	hostChannelText                    *ui.Signal[string]
	confirmOpen                        *ui.Signal[bool]
	confirmTitle, confirmBody          *ui.Signal[string]
	confirmLabel                       *ui.Signal[string]
	confirmAction                      func()
	installID, deviceName              string
	prefsPath                          string
	reconnect                          *devices.FileReconnectStore
	userPaused, interrupted, announced bool
	published                          mygo.PlaybackState
}

func loadOrCreateDeviceIdentity() (id, name string) {
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" && !strings.EqualFold(strings.TrimSpace(host), "localhost") {
		name = strings.TrimSpace(host)
	} else if out, err := exec.Command("getprop", "ro.product.model").Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		name = strings.TrimSpace(string(out))
	} else {
		name = "Android Speaker"
	}
	dir, err := os.UserConfigDir()
	if err == nil {
		p := filepath.Join(dir, "Soryvu", "device.id")
		if data, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(data))) >= 16 {
			return strings.TrimSpace(string(data)), name
		}
		var b [12]byte
		_, _ = rand.Read(b[:])
		id = hex.EncodeToString(b[:])
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err == nil {
			_ = os.WriteFile(p, []byte(id), 0o600)
		}
		return id, name
	}
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:]), name
}

func newMobile() *mobile {
	id, name := loadOrCreateDeviceIdentity()
	prefsPath, _ := mobilePrefsPath()
	prefs := loadMobilePrefs(prefsPath)
	return &mobile{
		installID:        id,
		deviceName:       name,
		prefsPath:        prefsPath,
		reconnect:        devices.NewFileReconnectStore(),
		updates:          update.New(),
		visible:          ui.NewSignal(false),
		searching:        ui.NewSignal(false),
		results:          ui.NewSignal(new([]lan.Candidate)),
		hosting:          ui.NewSignal(false),
		hasPending:       ui.NewSignal(false),
		capturing:        ui.NewSignal(false),
		captureSupported: ui.NewSignal(false),
		captureStatsText: ui.NewSignal(""),
		activePeers:      ui.NewSignal(new([]lan.PeerInfo)),
		hostInfo:         ui.NewSignal(""),
		channel:          ui.NewSignal(prefs.Channel),
		address:          ui.NewSignal(""),
		status:           ui.NewSignal("Di host, tekan Tampilkan 60 dtk. Lalu pilih Cari host."),
		statusKind:       ui.NewSignal("info"),
		connected:        ui.NewSignal(false),
		paused:           ui.NewSignal(false),
		copied:           ui.NewSignal(false),
		volume:           ui.NewSignal(prefs.Volume),
		trim:             ui.NewSignal(prefs.Trim),
		autoTrimText:     ui.NewSignal(""),
		hostChannelText:  ui.NewSignal(""),
		confirmOpen:      ui.NewSignal(false),
		confirmTitle:     ui.NewSignal(""),
		confirmBody:      ui.NewSignal(""),
		confirmLabel:     ui.NewSignal("Ya"),
	}
}

func (m *mobile) askConfirm(title, body, label string, fn func()) {
	m.confirmTitle.Set(title)
	m.confirmBody.Set(body)
	m.confirmLabel.Set(label)
	m.confirmAction = fn
	m.confirmOpen.Set(true)
}

func (m *mobile) confirmDialog() {
	ui.Dialog(m.confirmOpen, func(panel ui.Element) {
		panel.Style(
			s.Padding(20),
			s.Gap(12),
			s.Radius(12),
			s.Background(mColorCard),
			s.BorderWidth(1),
			s.BorderColor(mColorCardBorder),
			s.MaxWidth(360),
		)
		ui.Text(func() string { return m.confirmTitle.Get() }).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(mColorText))
		ui.Text(func() string { return m.confirmBody.Get() }).Style(s.FontSize(13), s.TextColor(mColorTextMuted), s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Button("Batal").Style(mSecondaryBtn(), s.Grow(1), s.Shrink(1)).OnClick(func() {
				m.confirmOpen.Set(false)
				m.confirmAction = nil
			})
			ui.Button(func() string { return m.confirmLabel.Get() }).Style(mDangerBtn(), s.Grow(1), s.Shrink(1)).OnClick(func() {
				fn := m.confirmAction
				m.confirmOpen.Set(false)
				m.confirmAction = nil
				if fn != nil {
					fn()
				}
			})
		})
	})
}

func (m *mobile) setStatus(kind, msg string) {
	m.statusKind.Set(kind)
	m.status.Set(msg)
}

func (m *mobile) join() {
	if m.receiver != nil {
		return
	}
	r, err := lan.JoinWithOptions(m.address.Peek(), lan.JoinOptions{
		Identity: &lan.CalHello{ID: m.installID, Name: m.deviceName},
		Store:    m.reconnect,
	})
	if err != nil {
		m.setStatus("error", err.Error())
		return
	}
	m.clearSearch()
	m.receiver = r
	r.Volume(int(m.volume.Peek() * 100))
	r.Delay(int(m.trim.Peek()))
	r.Channel(m.channel.Peek())
	m.connected.Set(true)
	m.setStatus("info", r.Status())
}

func (m *mobile) stop() {
	m.clearSearch()
	m.visible.Set(false)
	if m.host != nil {
		m.stopAppCapture()
		m.stopTrack()
		m.host.Close()
		m.host = nil
		m.hosting.Set(false)
		m.hasPending.Set(false)
		m.hostInfo.Set("")
		m.activePeers.Set(new([]lan.PeerInfo))
		m.pending = lan.Peer{}
	}
	if m.receiver != nil {
		m.receiver.SetPaused(true)
		m.receiver.Close()
		m.receiver = nil
	}
	m.connected.Set(false)
	m.autoTrimText.Set("")
	m.hostChannelText.Set("")
	m.userPaused, m.interrupted = false, false
	m.paused.Set(false)
	if m.announced {
		mygo.NowPlaying.Clear()
		m.announced = false
	}
}

func (m *mobile) command(cmd mygo.MediaCommand) {
	if m.host != nil {
		if cmd == mygo.MediaStop {
			m.stop()
		} else if cmd == mygo.MediaPause {
			m.pauseTrack()
		} else if cmd == mygo.MediaPlay {
			m.resumeTrack()
		}
		return
	}
	if m.receiver == nil {
		return
	}
	switch cmd {
	case mygo.MediaPause:
		m.userPaused = true
	case mygo.MediaPlay:
		m.userPaused = false
		m.interrupted = false
	case mygo.MediaStop:
		m.stop()
		m.status.Set("Sesi ditutup.")
		return
	default:
		return
	}
	m.refresh()
}

func (m *mobile) event(e backgroundaudio.Event) {
	if m.host != nil {
		switch e.Kind {
		case backgroundaudio.FocusLost, backgroundaudio.OutputRemoved, backgroundaudio.FocusLostTransient, backgroundaudio.Interrupted, backgroundaudio.Duck:
			m.pauseTrack()
		}
		return
	}
	if m.receiver == nil {
		return
	}
	switch e.Kind {
	case backgroundaudio.FocusLost, backgroundaudio.OutputRemoved:
		m.userPaused = true
	case backgroundaudio.FocusLostTransient, backgroundaudio.Interrupted, backgroundaudio.Duck:
		m.interrupted = true
	case backgroundaudio.FocusGained:
		m.interrupted = false
	case backgroundaudio.InterruptionEnded:
		m.interrupted = false
		if !e.ResumeAllowed {
			m.userPaused = true
		}
	default:
		return
	}
	m.refresh()
}

func (m *mobile) refresh() {
	if m.host != nil {
		m.hostTick()
		return
	}
	r := m.receiver
	if r == nil {
		return
	}
	if r.Ended() {
		m.setStatus("error", r.Status())
		m.stop()
		return
	}
	pause := m.userPaused || m.interrupted
	m.paused.Set(pause)
	r.SetPaused(pause)
	if active, ms := r.AutoTrim(); active {
		m.autoTrimText.Set(fmt.Sprintf("Trim otomatis host aktif: %+d ms", ms))
	} else {
		m.autoTrimText.Set("")
	}
	if active, ch := r.HostChannel(); active && ch >= 0 && ch < len(lan.Channels) {
		m.hostChannelText.Set("Kanal diatur host: " + lan.Channels[ch])
	} else {
		m.hostChannelText.Set("")
	}
	switch r.State() {
	case lan.Reconnecting:
		m.setStatus("warning", r.Status())
	case lan.Receiving, lan.Idle:
		m.setStatus("success", r.Status())
	default:
		m.setStatus("info", r.Status())
	}
	state := mediaState(r.State(), pause)
	if !m.announced && r.State() == lan.Receiving {
		m.announced = true
		m.published = state
		mygo.NowPlaying.Set(mygo.NowPlayingInfo{Title: "Soryvu", Artist: "Speaker LAN", State: state})
	} else if m.announced && state != m.published {
		m.published = state
		mygo.NowPlaying.SetPlayback(state, 0)
	}
}

func mediaState(st lan.State, pause bool) mygo.PlaybackState {
	if pause || st != lan.Receiving {
		return mygo.PlaybackPaused
	}
	return mygo.PlaybackPlaying
}

func (m *mobile) roleKey() string {
	if m.hosting.Get() {
		return "host"
	}
	if m.connected.Get() {
		if m.statusKind.Get() == "warning" {
			return "reconnecting"
		}
		return "receiver"
	}
	return "idle"
}

func (m *mobile) copyHostURL() {
	if m.host == nil {
		return
	}
	mygo.Clipboard.WriteText(m.host.URL + "#" + m.host.Pin)
	m.copied.Set(true)
	m.setStatus("success", "Tautan host disalin.")
	time.AfterFunc(2*time.Second, func() {
		mygo.RunOnMain(func() { m.copied.Set(false) })
	})
}

func (m *mobile) header() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(
				s.Width(40),
				s.Height(40),
				s.Radius(10),
				s.Background(mColorAccentTint),
				s.BorderWidth(1),
				s.BorderColor(mColorAccentLine),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Icon(mIconWave).Style(s.Width(20), s.Height(20), s.TextColor(mColorAccent))
			})
			ui.Column().Style(s.Gap(1)).Children(func() {
				ui.Text("Soryvu").Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(mColorText))
				ui.Text("Speaker LAN").Style(s.FontSize(12), s.TextColor(mColorTextMuted))
			})
		})
		ui.DynamicOn(m.roleKey, func(role string) {
			label, ic, bg, bd, fg := "Siaga", mIconSpeaker, mColorSecBg, mColorSecBorder, mColorTextMuted
			switch role {
			case "host":
				label, ic, bg, bd, fg = "Host LAN", mIconRadio, mColorAccentTint, mColorAccentLine, mColorAccent
			case "reconnecting":
				label, ic, bg, bd, fg = "Menyambung…", mIconLink, mColorWarnBg, mColorWarnBorder, mColorWarnText
			case "receiver":
				label, ic, bg, bd, fg = "Terhubung", mIconCheck, mColorAccentTint, mColorAccentLine, mColorAccent
			}
			ui.Row().Style(
				s.Gap(6),
				s.Align(s.Center),
				s.PaddingX(10),
				s.PaddingY(5),
				s.Radius(14),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
			).Children(func() {
				ui.Icon(ic).Style(s.Width(13), s.Height(13), s.TextColor(fg))
				ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
			})
		})
	})
}

func (m *mobile) statusBar() {
	ui.DynamicOn(func() string { return m.statusKind.Get() }, func(kind string) {
		bg, bd, fg, ic := mColorInfoBg, mColorInfoBorder, mColorInfoText, mIconInfo
		switch kind {
		case "success":
			bg, bd, fg, ic = mColorAccentTint, mColorAccentLine, mColorAccent, mIconCheck
		case "warning":
			bg, bd, fg, ic = mColorWarnBg, mColorWarnBorder, mColorWarnText, mIconWarning
		case "error":
			bg, bd, fg, ic = mColorDangerBg, mColorDangerBorder, mColorDangerText, mIconCross
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.PaddingX(12),
			s.PaddingY(10),
			s.Gap(10),
			s.Align(s.Center),
			s.Radius(10),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(bd),
		).Children(func() {
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.Shrink(0))
			ui.Text(func() string { return m.status.Get() }).Style(s.FontSize(12), s.TextColor(mColorText), s.Grow(1), s.Shrink(1))
		})
	})
}

func (m *mobile) view() {
	ctx := ui.Current()
	ctx.SetTheme(mobileTheme())
	safe := ctx.SafeArea().Get()
	padTop := max(float32(20), safe.Top+12)
	padBottom := max(float32(28), safe.Bottom+16)
	padLeft := max(float32(18), safe.Left+14)
	padRight := max(float32(18), safe.Right+14)

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(mColorBg)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(padTop, padRight, padBottom, padLeft),
			s.Gap(14),
			s.TextColor(mColorText),
		).Children(func() {
			m.header()
			m.statusBar()

			// Session Card (adapts cleanly between Idle / Connected / Host LAN)
			mCard(func() {
				ui.Show(m.hosting, func() {
					mSectionLabel("HOST LAN AKTIF")
					ui.Box().Style(
						s.Width(s.Fill),
						s.Padding(12),
						s.Radius(8),
						s.Background(mColorCardSubtle),
						s.BorderWidth(1),
						s.BorderColor(mColorDivider),
					).Children(func() {
						ui.Text(func() string { return m.hostInfo.Get() }).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mColorAccent))
					})
					ui.Button(func() string {
						if m.copied.Get() {
							return "Disalin"
						}
						return "Salin tautan host"
					}).Style(mSecondaryBtn()).OnClick(m.copyHostURL)
					ui.Show(m.visible, func() {
						ui.Button("Sembunyikan").Style(mSecondaryBtn()).OnClick(func() { m.host.Hide(); m.visible.Set(false) })
					}, func() {
						ui.Button("Tampilkan 60 dtk").Style(mSecondaryBtn()).OnClick(func() {
							if e := m.host.Show(); e != nil {
								m.setStatus("warning", "Discovery gagal. Gunakan alamat manual.")
								return
							}
							m.visible.Set(true)
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Button("Izinkan").Style(mPrimaryBtn(), s.Grow(1), s.Shrink(1)).Disabled(func() bool { return !m.hasPending.Get() }).OnClick(func() { m.decide(true) })
						ui.Button("Tolak").Style(mDangerBtn(), s.Grow(1), s.Shrink(1)).Disabled(func() bool { return !m.hasPending.Get() }).OnClick(func() { m.decide(false) })
					})
					ui.Show(m.captureSupported, func() {
						mDivider()
						ui.Show(m.capturing, func() {
							ui.Button("Hentikan siaran audio HP").Style(mDangerBtn()).OnClick(func() {
								m.askConfirm(
									"Hentikan siaran audio HP?",
									"Capture audio aplikasi akan dihentikan dan antrean dikosongkan.",
									"Hentikan",
									func() {
										m.stopAppCapture()
										m.setStatus("info", "Siaran audio HP dihentikan.")
									},
								)
							})
							ui.Show(func() bool { return m.captureStatsText.Get() != "" }, func() {
								ui.Text(func() string { return m.captureStatsText.Get() }).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(mColorTextMuted))
							})
						}, func() {
							ui.Button("Siarkan audio HP").Style(mPrimaryBtn()).OnClick(m.startAppCapture)
						})
					})
					mDivider()
					ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						ui.Button("Pilih WAV").Style(mSecondaryBtn(), s.Grow(1), s.Shrink(1)).OnClick(m.pickTrack)
						ui.Button("Jeda / lanjut").Style(mSecondaryBtn(), s.Grow(1), s.Shrink(1)).OnClick(func() {
							if m.start.IsZero() {
								m.resumeTrack()
							} else {
								m.pauseTrack()
							}
						})
					})
					ui.Dynamic(func() {
						peers := *m.activePeers.Get()
						if len(peers) == 0 {
							return
						}
						mDivider()
						mSectionLabel("SPEAKER TERHUBUNG")
						for _, item := range peers {
							peer := item
							chSig := ui.NewSignal(peer.Channel)
							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(10),
								s.Gap(8),
								s.Radius(8),
								s.Background(mColorCardSubtle),
								s.BorderWidth(1),
								s.BorderColor(mColorDivider),
							).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
									ui.Column().Style(s.Gap(1), s.Grow(1), s.Shrink(1)).Children(func() {
										ui.Text(peerDisplayName(peer)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(mColorText))
										ui.Text(peer.IP).Style(s.FontSize(11), s.TextColor(mColorTextMuted))
									})
									ui.Button("Lupakan").Style(mDangerBtn(), s.Height(30), s.PaddingX(10)).OnClick(func() {
										m.askConfirm(
											"Lupakan "+peerDisplayName(peer)+"?",
											"Koneksi speaker akan diputus dan izin sambung ulang dicabut.",
											"Lupakan",
											func() { m.forgetHostPeer(peer.Code) },
										)
									})
								})
								ui.Segmented(chSig, lan.Channels[:]...).FillEqually().Label("Kanal " + peerDisplayName(peer))
								ui.Watch(func() int { return chSig.Get() }, func(v, prev int) {
									if shouldUpdatePeerChannel(peer.Channel,prev,v) {
										m.setPeerChannel(peer.Code, v)
									}
								})
							})
						}
					})
					ui.Button("Tutup host").Style(mDangerBtn()).OnClick(func() {
						m.askConfirm(
							"Tutup host LAN?",
							"Seluruh speaker yang terhubung ke host ini akan terputus.",
							"Tutup host",
							func() { m.stop(); m.setStatus("info", "Host ditutup") },
						)
					})
				}, func() {
					ui.Show(func() bool { return !m.connected.Get() }, func() {
						mSectionLabel("TEMUKAN ATAU GABUNG HOST")
						ui.Show(m.searching, func() {
							ui.Row().Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(mColorAccentTint), s.BorderWidth(1), s.BorderColor(mColorAccentLine)).Children(func() {
								ui.Text("Mencari selama 3 detik...").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(mColorAccent))
							})
						}, func() {
							ui.Button("Cari host").Style(mPrimaryBtn()).OnClick(m.search)
						})
						ui.Dynamic(func() {
							list := *m.results.Get()
							if len(list) > 0 {
								ui.Text("Cocokkan sidik jari di layar host sebelum bergabung.").Style(s.FontSize(12), s.TextColor(mColorTextMuted))
							}
							for _, item := range list {
								cand := item
								ui.Column().Style(
									s.Width(s.Fill),
									s.Padding(12),
									s.Gap(8),
									s.Radius(8),
									s.Background(mColorCardSubtle),
									s.BorderWidth(1),
									s.BorderColor(mColorAccentLine),
								).Children(func() {
									ui.Text(cand.IP).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(mColorText))
									ui.Text(cand.Pin).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(mColorAccent))
									ui.Button("Cocok, gabung "+cand.IP).Style(mPrimaryBtn(), s.Height(40)).OnClick(func() {
										m.address.Set(cand.IP + "#" + cand.Pin)
										m.join()
									})
								})
							}
						})
						mDivider()
						ui.Text("Atau masukkan alamat manual").Style(s.FontSize(12), s.TextColor(mColorTextMuted))
						ui.TextInput(m.address).Label("Alamat host").Placeholder("IP#sidik-jari").Style(mInputStyle())
						ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							ui.Button("Gabung").Style(mSecondaryBtn(), s.Grow(1), s.Shrink(1)).OnClick(m.join)
							ui.Button("Host LAN").Style(mSecondaryBtn(), s.Grow(1), s.Shrink(1)).OnClick(m.openHost)
						})
					}, func() {
						mSectionLabel("KONTROL SPEAKER")
						ui.Show(m.paused, func() {
							ui.Button("Lanjut").Style(mPrimaryBtn()).OnClick(func() { m.command(mygo.MediaPlay) })
						}, func() {
							ui.Button("Jeda HP").Style(mPrimaryBtn()).OnClick(func() { m.command(mygo.MediaPause) })
						})
						ui.Button("Putuskan").Style(mDangerBtn()).OnClick(func() {
							m.askConfirm(
								"Putuskan dari host?",
								"Pemutaran speaker pada HP ini akan dihentikan.",
								"Putuskan",
								func() { m.command(mygo.MediaStop) },
							)
						})
					})
				})
			})

			// Audio & Sync Card
			mCard(func() {
				mSectionLabel("AUDIO & SINKRONISASI")
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text("Volume HP").Style(s.FontSize(13), s.TextColor(mColorText))
					ui.Text(func() string { return fmt.Sprintf("%.0f%%", m.volume.Get()*100) }).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(mColorAccent), s.FontFeatures("tnum"))
				})
				ui.Slider(m.volume, 0, 1).Style(s.Width(s.Fill))
				mDivider()
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Icon(mIconLatency).Style(s.Width(16), s.Height(16), s.TextColor(mColorAccent))
						ui.Text("Koreksi tambahan").Style(s.FontSize(13), s.TextColor(mColorText))
					})
					ui.Text(func() string { return fmt.Sprintf("%+.0f ms", m.trim.Get()) }).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(mColorAccent), s.FontFeatures("tnum"))
				})
				ui.Slider(m.trim, -10, 350).Style(s.Width(s.Fill))
				ui.Show(func() bool { return m.autoTrimText.Get() != "" }, func() {
					ui.Text(func() string { return m.autoTrimText.Get() }).Style(s.FontSize(12), s.TextColor(mColorAccent), s.FontFeatures("tnum"))
				})
				mDivider()
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(mIconStereo).Style(s.Width(16), s.Height(16), s.TextColor(mColorAccent))
					ui.Text("Kanal speaker").Style(s.FontSize(13), s.TextColor(mColorText))
				})
				ui.Show(func() bool { return m.hostChannelText.Get() != "" }, func() {
					ui.Text(func() string { return m.hostChannelText.Get() }).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(mColorAccent))
				}, func() {
					ui.Segmented(m.channel, lan.Channels[:]...).FillEqually().Label("Kanal")
				})
			})

			// App Updates Card
			mCard(func() {
				mSectionLabel("PEMBARUAN APLIKASI")
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
					ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Text("Soryvu v"+update.Version).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(mColorText))
						ui.Text("Rilis resmi GitHub").Style(s.FontSize(12), s.TextColor(mColorTextMuted))
					})
					ui.Button(m.updates.Label).Style(mSecondaryBtn(), s.Width(168), s.Height(38)).OnClick(m.updates.Check)
				})
				mDivider()
				m.updates.Controls()
			})

			// Security Footer
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.PaddingTop(2)).Children(func() {
				ui.Icon(mIconShield).Style(s.Width(13), s.Height(13), s.TextColor(mColorAccent))
				ui.Text("TLS 1.3 · Trim -10 hingga +350 ms").Style(s.FontSize(12), s.TextColor(mColorTextMuted))
			})
		})
	})

	saveCurrentPrefs := func() {
		saveMobilePrefs(m.prefsPath, mobilePrefs{
			Volume:  m.volume.Peek(),
			Trim:    m.trim.Peek(),
			Channel: m.channel.Peek(),
		})
	}
	ui.Watch(func() float64 { return m.volume.Get() }, func(v, prev float64) {
		if m.receiver != nil {
			m.receiver.Volume(int(v * 100))
		} else if m.track != nil {
			m.track.Player.SetVolume(v)
		}
		if v != prev {
			saveCurrentPrefs()
		}
	})
	ui.Watch(func() float64 { return m.trim.Get() }, func(v, prev float64) {
		if m.receiver != nil {
			m.receiver.Delay(int(v))
		}
		if v != prev {
			saveCurrentPrefs()
		}
	})
	ui.Watch(func() int { return m.channel.Get() }, func(v, prev int) {
		if m.receiver != nil {
			m.receiver.Channel(v)
		}
		if v != prev {
			saveCurrentPrefs()
		}
	})
	m.updates.Dialogs()
	m.confirmDialog()
}

func main() {
	m := newMobile()
	defer m.stop()
	defer mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, _ time.Duration) { m.command(cmd) })()
	defer backgroundaudio.OnEvent(m.event)()
	done := make(chan struct{})
	defer close(done)
	mygo.App.WhenReady(func() {
		go func() {
			supported := playbackcapture.Supported()
			mygo.RunOnMain(func() { m.captureSupported.Set(supported) })
		}()
		m.updates.Start(func() bool { return m.host != nil || m.receiver != nil })
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "Soryvu",
			Width:           400,
			Height:          780,
			BackgroundColor: "#10161A",
			Content:         ui.View(m.view),
		})
		go func() {
			tick := time.NewTicker(150 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-done:
					return
				case <-tick.C:
					mygo.RunOnMain(m.refresh)
				}
			}
		}()
	})
	defer m.updates.Stop()
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
