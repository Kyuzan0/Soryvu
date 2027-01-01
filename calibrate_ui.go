package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/calibrate"
	"soryvu/internal/lan"
)

type calRow struct {
	name     string
	mode     string
	baseline string
	trim     string
	verified string
}

type calUI struct {
	micName    *ui.Signal[string]
	micVer     *ui.Signal[int]
	micDevices []calibrate.MicDevice

	running      *ui.Signal[bool]
	status       *ui.Signal[string]
	statusKind   *ui.Signal[string]
	hasResult    *ui.Signal[bool]
	profileSaved *ui.Signal[bool]
	hasProfile   *ui.Signal[bool]
	needsConfirm *ui.Signal[bool]
	lipSyncWarn  *ui.Signal[bool]
	effectiveMS  *ui.Signal[int]
	manualNote   *ui.Signal[string]
	rows         *ui.Signal[*[]calRow]

	cancel       context.CancelFunc
	result       *calibrate.Result
	initialTrims map[string]int
	savedProfile *calibrate.Profile
	store        *calibrate.ProfileStore
	storePath    string
	lastCheck    time.Time
}

func newCalUI() *calUI {
	path, _ := calibrate.DefaultProfilePath()
	store := &calibrate.ProfileStore{}
	initStatus := "Jeda musik sumber, letakkan mikrofon di posisi dengar, lalu klik Mulai kalibrasi."
	initKind := "info"
	if path != "" {
		if loaded, err := calibrate.LoadProfiles(path); err == nil {
			store = loaded
		} else {
			initKind = "warning"
			initStatus = "Profil tersimpan gagal dibaca: " + err.Error()
		}
	}
	mics, _ := calibrate.ListPhysicalMicrophones()
	micName := "Tidak ada mikrofon fisik"
	for _, m := range mics {
		if m.IsDefault {
			micName = m.Name
			break
		}
	}
	if micName == "Tidak ada mikrofon fisik" && len(mics) > 0 {
		micName = mics[0].Name
	}
	return &calUI{
		micName:      ui.NewSignal(micName),
		micVer:       ui.NewSignal(0),
		micDevices:   mics,
		running:      ui.NewSignal(false),
		status:       ui.NewSignal(initStatus),
		statusKind:   ui.NewSignal(initKind),
		hasResult:    ui.NewSignal(false),
		profileSaved: ui.NewSignal(false),
		hasProfile:   ui.NewSignal(false),
		needsConfirm: ui.NewSignal(false),
		lipSyncWarn:  ui.NewSignal(false),
		effectiveMS:  ui.NewSignal(calibrate.SharedLeadMS),
		manualNote:   ui.NewSignal(""),
		rows:         ui.NewSignal(new([]calRow)),
		store:        store,
		storePath:    path,
	}
}

func (c *calUI) setStatus(kind, msg string) {
	c.statusKind.Set(kind)
	c.status.Set(msg)
}

func (c *calUI) refreshMics() {
	mics, err := calibrate.ListPhysicalMicrophones()
	if err != nil {
		c.setStatus("error", "Gagal memuat daftar mikrofon: "+err.Error())
		return
	}
	c.micDevices = mics
	cur := c.micName.Peek()
	found := false
	for _, m := range mics {
		if m.Name == cur {
			found = true
			break
		}
	}
	if !found {
		if len(mics) > 0 {
			name := mics[0].Name
			for _, m := range mics {
				if m.IsDefault {
					name = m.Name
					break
				}
			}
			c.micName.Set(name)
		} else {
			c.micName.Set("Tidak ada mikrofon fisik")
		}
	}
	c.micVer.Set(c.micVer.Peek() + 1)
}

func (c *calUI) micChoices() []string {
	if len(c.micDevices) == 0 {
		return []string{"Tidak ada mikrofon fisik"}
	}
	out := make([]string, len(c.micDevices))
	for i, m := range c.micDevices {
		out[i] = m.Name
	}
	return out
}

func (c *calUI) selectedMicID() (string, bool) {
	name := c.micName.Peek()
	for _, m := range c.micDevices {
		if m.Name == name {
			return m.ID, true
		}
	}
	return "", false
}

func (c *calUI) stop() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
}

type hostCalDriver struct {
	a *app
}

func (d hostCalDriver) Begin() {
	if d.a.h != nil {
		d.a.h.BeginCalibration()
	}
}

func (d hostCalDriver) End() {
	if d.a.h != nil {
		d.a.h.EndCalibration()
	}
}

func (d hostCalDriver) EnqueuePCM(targetKey string, pcm []byte) {
	if d.a.h != nil {
		d.a.h.EnqueueCalibrationPCM(targetKey, pcm)
	}
}

func (d hostCalDriver) SetTrim(targetKey, session string, trimMS int, ttl time.Duration) {
	if targetKey == lan.CalTargetPC {
		if d.a.monitor != nil {
			d.a.monitor.Delay(trimMS)
		}
		mygo.RunOnMain(func() { d.a.monitorDelay.Set(float64(trimMS)) })
		return
	}
	if d.a.h != nil {
		d.a.h.SetPeerCalibration(targetKey, session, trimMS, ttl)
	}
}

func (d hostCalDriver) RevertTrim(targetKey string, initialTrimMS int) {
	if targetKey == lan.CalTargetPC {
		if d.a.monitor != nil {
			d.a.monitor.Delay(initialTrimMS)
		}
		mygo.RunOnMain(func() { d.a.monitorDelay.Set(float64(initialTrimMS)) })
		return
	}
	if d.a.h != nil {
		d.a.h.ClearPeerCalibration(targetKey)
	}
}

func (a *app) checkSavedCalibrationProfile() {
	c := a.cal
	if c == nil || c.store == nil || a.h == nil || !a.monitorOn.Peek() || c.running.Peek() {
		return
	}
	if time.Since(c.lastCheck) < 2*time.Second {
		return
	}
	c.lastCheck = time.Now()
	outDev, err := calibrate.SystemOutputDevice()
	if err != nil || outDev.ID == "" {
		return
	}
	peers := a.h.ActivePeers()
	if len(peers) == 0 {
		c.hasProfile.Set(false)
		c.needsConfirm.Set(false)
		c.savedProfile = nil
		return
	}
	peerIDs := make([]string, 0, len(peers))
	for _, p := range peers {
		if p.InstallID == "" {
			// Cannot match profile safely without stable install ID.
			c.hasProfile.Set(false)
			c.needsConfirm.Set(false)
			c.savedProfile = nil
			return
		}
		peerIDs = append(peerIDs, p.InstallID)
	}
	prof, ok := c.store.Match(outDev.ID, "shared", calibrate.Rate, peerIDs)
	if !ok {
		c.hasProfile.Set(false)
		c.needsConfirm.Set(false)
		c.savedProfile = nil
		return
	}
	c.savedProfile = prof
	c.hasProfile.Set(true)
	c.needsConfirm.Set(prof.NeedsConfirm)
}

func (a *app) applySavedProfile() {
	c := a.cal
	if c.savedProfile == nil || a.h == nil {
		return
	}
	prof := c.savedProfile
	if pcTrim, ok := prof.TrimsMS[calibrate.DefaultPCID]; ok {
		a.monitorDelay.Set(float64(pcTrim))
		if a.monitor != nil {
			a.monitor.Delay(pcTrim)
		}
	}
	maxTrim := 0
	for _, p := range a.h.ActivePeers() {
		if trim, ok := prof.TrimsMS[p.InstallID]; ok && p.CanCalibrate {
			a.h.SetPeerCalibration(p.Code, prof.ID, trim, 0)
			if trim > maxTrim {
				maxTrim = trim
			}
		}
	}
	if prof.Channels != nil {
		if pcCh, ok := prof.Channels[calibrate.DefaultPCID]; ok {
			a.h.SetLocalChannel(pcCh)
		}
		for _, p := range a.h.ActivePeers() {
			if ch, ok := prof.Channels[p.InstallID]; ok {
				a.h.SetPeerChannel(p.Code, ch)
			}
		}
		a.syncSpeakers()
	}
	eff := calibrate.SharedLeadMS + max(0, maxTrim)
	c.effectiveMS.Set(eff)
	c.lipSyncWarn.Set(eff >= calibrate.LipSyncWarnMS)
	c.needsConfirm.Set(false)
	c.setStatus("success", "Profil kalibrasi diterapkan ke PC dan speaker yang mendukung.")
}

func (a *app) startCalibration() {
	c := a.cal
	if c.running.Peek() || a.h == nil || !a.monitorOn.Peek() {
		return
	}
	micID, ok := c.selectedMicID()
	if !ok {
		c.setStatus("error", "Pilih mikrofon fisik terlebih dahulu (bukan CABLE Output).")
		return
	}
	peers := a.h.ActivePeers()
	if len(peers) == 0 {
		c.setStatus("warning", "Hubungkan minimal satu speaker HP sebelum kalibrasi.")
		return
	}
	outDev, _ := calibrate.SystemOutputDevice()
	pcName := outDev.Name
	if pcName == "" {
		pcName = "Speaker PC"
	}

	initial := map[string]int{lan.CalTargetPC: int(a.monitorDelay.Peek())}
	targets := []calibrate.Target{{
		Key:       lan.CalTargetPC,
		ProfileID: calibrate.DefaultPCID,
		Name:      pcName,
		RouteID:   outDev.ID,
		// Reserve ~30 ms headroom above the hard -80 ms localMonitor clamp so
		// WASAPI jitter cannot trigger crackling/dropouts on PC output.
		Bounds:       calibrate.Bounds{MinMS: -50, MaxMS: 350},
		CanAutoApply: true,
		InitialTrim:  initial[lan.CalTargetPC],
	}}
	for _, p := range peers {
		name := p.Name
		if name == "" || strings.EqualFold(name, "localhost") {
			name = "Speaker " + p.IP
		}
		pid := p.InstallID
		if pid == "" {
			pid = p.Code
		}
		initial[p.Code] = 0
		targets = append(targets, calibrate.Target{
			Key:          p.Code,
			ProfileID:    pid,
			Name:         name,
			RouteID:      p.RouteID,
			Bounds:       calibrate.Bounds{MinMS: -10, MaxMS: 350},
			CanAutoApply: p.CanCalibrate,
			InitialTrim:  0,
		})
	}
	c.initialTrims = initial
	c.hasResult.Set(false)
	c.profileSaved.Set(false)
	c.manualNote.Set("")
	c.running.Set(true)
	c.setStatus("info", "Memulai kalibrasi…")

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	go func() {
		res, err := calibrate.Run(ctx, hostCalDriver{a: a}, calibrate.Config{
			MicDeviceID:  micID,
			PCOutputID:   outDev.ID,
			PCOutputName: pcName,
			Targets:      targets,
			OnStatus: func(msg string) {
				mygo.RunOnMain(func() { c.setStatus("info", msg) })
			},
		})
		mygo.RunOnMain(func() {
			c.running.Set(false)
			c.cancel = nil
			if err != nil {
				c.setStatus("error", "Kalibrasi dibatalkan/gagal: "+err.Error())
				return
			}
			c.result = res
			c.hasResult.Set(true)
			c.effectiveMS.Set(res.EffectiveLatencyMS)
			c.lipSyncWarn.Set(res.LipSyncWarning)
			if len(res.ManualOnly) > 0 {
				c.manualNote.Set("Atur trim manual pada perangkat lama: " + strings.Join(res.ManualOnly, ", "))
			} else {
				c.manualNote.Set("")
			}
			rows := make([]calRow, 0, len(targets))
			for _, tg := range targets {
				mode := "Otomatis"
				if !tg.CanAutoApply {
					mode = "Manual"
				}
				base := formatMS(res.Baseline[tg.Key].RelativeMS)
				trim := fmt.Sprintf("%+d ms", res.TrimsMS[tg.Key])
				ver := "—"
				if v, ok := res.Verified[tg.Key]; ok {
					ver = formatMS(v.RelativeMS)
				}
				rows = append(rows, calRow{name: tg.Name, mode: mode, baseline: base, trim: trim, verified: ver})
			}
			c.rows.Set(&rows)
			if res.RolledBack {
				c.setStatus("warning", "Hasil verifikasi tidak membaik; koreksi awal dipulihkan.")
			} else {
				c.setStatus("success", fmt.Sprintf("Selesai · total latensi efektif ~%d ms. Klik Simpan profil bila suara sudah menyatu.", res.EffectiveLatencyMS))
			}
		})
	}()
}

func (a *app) buildProfileFromResult(res *calibrate.Result) calibrate.Profile {
	pcID := res.PCOutputID
	pcName := res.PCOutputName
	if pcID == "" {
		if outDev, err := calibrate.SystemOutputDevice(); err == nil {
			pcID = outDev.ID
			pcName = outDev.Name
		}
	}
	lastErr := make(map[string]float64, len(res.ProfileTrimsMS))
	for pid, v := range res.ProfileBaselineMS {
		lastErr[pid] = v
	}
	for pid, v := range res.ProfileVerifiedMS {
		lastErr[pid] = v
	}
	channels := make(map[string]int, len(res.ProfileTrimsMS))
	if a.h != nil {
		channels[calibrate.DefaultPCID] = a.h.LocalChannel()
		for _, p := range a.h.ActivePeers() {
			if p.InstallID != "" {
				channels[p.InstallID] = p.Channel
			}
		}
	}
	return calibrate.Profile{
		PCOutputID:   pcID,
		PCOutputName: pcName,
		Mode:         "shared",
		SampleRate:   calibrate.Rate,
		TrimsMS:      res.ProfileTrimsMS,
		Channels:     channels,
		DeviceNames:  res.DeviceNames,
		RouteIDs:     res.RouteIDs,
		LastErrorMS:  lastErr,
		VerifiedAt:   time.Now(),
		NeedsConfirm: res.NeedsRouteConfirm,
	}
}

func (a *app) saveCalibrationProfile() {
	c := a.cal
	if c.result == nil || c.store == nil || c.storePath == "" {
		return
	}
	res := c.result
	prof := a.buildProfileFromResult(res)
	if err := prof.Validate(); err != nil {
		c.setStatus("error", "Profil tidak valid: "+err.Error())
		return
	}
	saved := c.store.Upsert(prof)
	if err := c.store.Save(c.storePath); err != nil {
		c.setStatus("error", "Gagal menyimpan profil: "+err.Error())
		return
	}
	// Promote temporary peer trims to persistent session trims.
	if a.h != nil {
		for _, p := range a.h.ActivePeers() {
			if trim, ok := res.TrimsMS[p.Code]; ok && p.CanCalibrate {
				a.h.SetPeerCalibration(p.Code, saved.ID, trim, 0)
			}
		}
	}
	c.savedProfile = &saved
	c.hasProfile.Set(true)
	c.profileSaved.Set(true)
	c.needsConfirm.Set(false)
	c.setStatus("success", "Profil disimpan ke "+filepath.Base(c.storePath))
}

func (a *app) openCalibrationFolder() {
	if a.cal == nil || a.cal.storePath == "" {
		return
	}
	if err := mygo.Shell.OpenPath(filepath.Dir(a.cal.storePath)); err != nil {
		a.cal.setStatus("error", "Gagal membuka folder profil.")
	}
}

func (a *app) exportCalibrationResult() {
	c := a.cal
	var prof calibrate.Profile
	var baseMS, verMS map[string]float64
	var effMS int
	var lipWarn bool
	var manual []string
	switch {
	case c.result != nil:
		prof = a.buildProfileFromResult(c.result)
		baseMS = c.result.ProfileBaselineMS
		verMS = c.result.ProfileVerifiedMS
		effMS = c.result.EffectiveLatencyMS
		lipWarn = c.result.LipSyncWarning
		manual = c.result.ManualOnly
	case c.savedProfile != nil:
		prof = *c.savedProfile
		verMS = prof.LastErrorMS
		effMS = c.effectiveMS.Peek()
		lipWarn = c.lipSyncWarn.Peek()
	default:
		c.setStatus("warning", "Belum ada hasil atau profil kalibrasi untuk diekspor.")
		return
	}
	defaultName := "soryvu-kalibrasi-" + time.Now().Format("2006-01-02") + ".json"
	target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       "Ekspor hasil kalibrasi",
		DefaultPath: defaultName,
		Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil {
		c.setStatus("error", "Gagal membuka dialog simpan: "+err.Error())
		return
	}
	if target == "" {
		return
	}
	exp := calibrate.ExportedCalibration{
		Schema:             calibrate.ExportSchema,
		SavedAt:            time.Now(),
		Profile:            prof,
		BaselineMS:         baseMS,
		VerifiedMS:         verMS,
		EffectiveLatencyMS: effMS,
		LipSyncWarning:     lipWarn,
		ManualOnly:         manual,
	}
	if err := calibrate.ExportFile(target, exp); err != nil {
		c.setStatus("error", "Gagal mengekspor hasil: "+err.Error())
		return
	}
	c.setStatus("success", "Hasil kalibrasi diekspor ke "+filepath.Base(target))
}

func (a *app) importCalibrationProfile() {
	c := a.cal
	if c.store == nil || c.storePath == "" {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:   "Impor profil kalibrasi",
		Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil {
		c.setStatus("error", "Gagal membuka dialog file: "+err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	prof, err := calibrate.ImportProfile(paths[0])
	if err != nil {
		c.setStatus("error", "Gagal mengimpor profil: "+err.Error())
		return
	}
	saved := c.store.Upsert(prof)
	if err := c.store.Save(c.storePath); err != nil {
		c.setStatus("error", "Gagal menyimpan profil impor: "+err.Error())
		return
	}
	c.savedProfile = &saved
	c.hasProfile.Set(true)
	c.needsConfirm.Set(saved.NeedsConfirm)
	c.hasResult.Set(false)
	c.profileSaved.Set(true)
	c.setStatus("success", "Profil diimpor dan disimpan ke "+filepath.Base(c.storePath))
}

func (a *app) restoreCalibration() {
	c := a.cal
	c.stop()
	if c.initialTrims != nil {
		if pcTrim, ok := c.initialTrims[lan.CalTargetPC]; ok {
			a.monitorDelay.Set(float64(pcTrim))
			if a.monitor != nil {
				a.monitor.Delay(pcTrim)
			}
		}
	} else {
		a.monitorDelay.Set(0)
		if a.monitor != nil {
			a.monitor.Delay(0)
		}
	}
	if a.h != nil {
		a.h.ClearAllCalibrations()
	}
	c.hasResult.Set(false)
	c.profileSaved.Set(false)
	c.setStatus("info", "Koreksi dipulihkan ke nilai awal.")
}

func (a *app) deleteCalibrationProfile() {
	c := a.cal
	if c.savedProfile == nil || c.store == nil {
		return
	}
	backup := append([]calibrate.Profile(nil), c.store.Profiles...)
	c.store.Delete(c.savedProfile.ID)
	if c.storePath != "" {
		if err := c.store.Save(c.storePath); err != nil {
			c.store.Profiles = backup
			c.setStatus("error", "Gagal menghapus profil dari disk: "+err.Error())
			return
		}
	}
	c.savedProfile = nil
	c.hasProfile.Set(false)
	c.profileSaved.Set(false)
	c.needsConfirm.Set(false)
	if a.h != nil {
		a.h.ClearAllCalibrations()
	}
	c.setStatus("info", "Profil kalibrasi dihapus dari disk.")
}

func (a *app) calibrationCard() {
	c := a.cal
	ui.Show(a.monitorOn, func() {
		card(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconMic).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
				sectionLabel("KALIBRASI OTOMATIS (BETA · v0.6)")
			})
			infoBar(c.statusKind, c.status)

			settingsRow("Mikrofon pengukuran", "Hanya aktif selama kalibrasi & disimpan di RAM (CABLE Output dikecualikan).", func() {
				ui.Select(c.micName, func() []string {
					_ = c.micVer.Get()
					return c.micChoices()
				}).Label("Mikrofon").Disabled(c.running).Style(s.MinWidth(210))
				ui.Button("Muat ulang").Style(secondaryBtnStyle()).Disabled(c.running).OnClick(c.refreshMics)
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Show(c.running, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Button("Batal").Style(dangerBtnStyle()).OnClick(c.stop)
					})
				}, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Button("Mulai kalibrasi").Style(primaryBtnStyle()).OnClick(a.startCalibration)
						ui.Show(func() bool { return c.hasResult.Get() && !c.profileSaved.Get() }, func() {
							ui.Button("Simpan profil").Style(secondaryBtnStyle()).OnClick(a.saveCalibrationProfile)
						})
						ui.Show(c.hasResult, func() {
							ui.Button("Pulihkan").Style(secondaryBtnStyle()).OnClick(func() {
								a.confirm.ask(
									"Pulihkan koreksi awal?",
									"Seluruh koreksi waktu pada PC dan HP akan dikembalikan ke nilai sebelum kalibrasi.",
									"Pulihkan",
									false,
									a.restoreCalibration,
								)
							})
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Show(func() bool { return c.hasProfile.Get() && c.needsConfirm.Get() && !c.hasResult.Get() }, func() {
							ui.Button("Terapkan profil").Style(secondaryBtnStyle()).OnClick(a.applySavedProfile)
						})
						ui.Show(func() bool { return c.hasResult.Get() || c.hasProfile.Get() }, func() {
							ui.Button("Ekspor JSON").Style(secondaryBtnStyle()).OnClick(a.exportCalibrationResult)
						})
						ui.Button("Impor JSON").Style(secondaryBtnStyle()).OnClick(a.importCalibrationProfile)
						ui.Show(c.hasProfile, func() {
							ui.Button("Hapus profil").Style(dangerBtnStyle()).OnClick(func() {
								a.confirm.ask(
									"Hapus profil kalibrasi?",
									"Profil tersimpan akan dihapus permanen dari komputer ini dan trim otomatis di HP akan dibersihkan.",
									"Hapus profil",
									true,
									a.deleteCalibrationProfile,
								)
							})
						})
					})
				})
			})

			ui.Show(c.hasProfile, func() {
				if c.storePath != "" {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
						ui.Text("Profil lokal: "+filepath.Base(c.storePath)).Style(s.FontSize(11), s.TextColor(colorTextCaption))
						ui.Button("Buka folder").Style(secondaryBtnStyle(), s.Height(26), s.PaddingX(10)).OnClick(a.openCalibrationFolder)
					})
				}
			})

			ui.Show(c.lipSyncWarn, func() {
				ui.Row().Style(s.Width(s.Fill), s.PaddingX(12), s.PaddingY(8), s.Radius(6), s.Background(colorWarnBg), s.BorderWidth(1), s.BorderColor(colorWarnBorder), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(iconWarning).Style(s.Width(14), s.Height(14), s.TextColor(colorWarnText))
					ui.Text(func() string {
						return fmt.Sprintf("Total latensi efektif ~%d ms — cocok untuk musik, tetapi bisa terasa telat untuk lip-sync video atau game.", c.effectiveMS.Get())
					}).Style(s.FontSize(12), s.TextColor(colorWarnText), s.Grow(1), s.Shrink(1))
				})
			})

			ui.Show(c.hasResult, func() {
				dividerLine()
				ui.Show(func() bool { return c.manualNote.Get() != "" }, func() {
					ui.Text(func() string { return c.manualNote.Get() }).Style(s.FontSize(12), s.TextColor(colorWarnText))
				})
				ui.Dynamic(func() {
					rows := *c.rows.Get()
					if len(rows) == 0 {
						return
					}
					ui.Row().Style(s.Width(s.Fill), s.PaddingBottom(4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colorDivider)).Children(func() {
						ui.Text("PERANGKAT").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorTextCaption), s.Grow(1), s.Shrink(1))
						ui.Text("AWAL").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorTextCaption), s.Width(86))
						ui.Text("TRIM").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorTextCaption), s.Width(76))
						ui.Text("UJI").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorTextCaption), s.Width(76))
					})
					for _, r := range rows {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.PaddingY(6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colorDivider)).Children(func() {
							ui.Text(r.name+" · "+r.mode).Style(s.FontSize(12), s.TextColor(colorText), s.Grow(1), s.Shrink(1))
							ui.Text(r.baseline).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(colorTextMuted), s.Width(86))
							ui.Text(r.trim).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(colorText), s.Width(76))
							ui.Text(r.verified).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(colorAccent), s.Width(76))
						})
					}
				})
			})
		})
	})
}
