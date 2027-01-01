package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/calibrate"
	"soryvu/internal/devices"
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

	running           *ui.Signal[bool]
	status            *ui.Signal[string]
	statusKind        *ui.Signal[string]
	hasResult         *ui.Signal[bool]
	profileSaved      *ui.Signal[bool]
	hasProfile        *ui.Signal[bool]
	needsConfirm      *ui.Signal[bool]
	lipSyncWarn       *ui.Signal[bool]
	effectiveMS       *ui.Signal[int]
	manualNote        *ui.Signal[string]
	rows              *ui.Signal[*[]calRow]
	profileName       *ui.Signal[string]
	selectedLabel     *ui.Signal[string]
	profileVer        *ui.Signal[int]
	activeProfileInfo *ui.Signal[string]

	cancel            context.CancelFunc
	driver            *hostCalDriver
	manualOverride    bool
	result            *calibrate.Result
	initialTrims      map[string]int
	initialPeerActive map[string]bool
	savedProfile      *calibrate.Profile
	store             *calibrate.ProfileStore
	storePath         string
	labelToID         map[string]string
	autoAppliedKey    string
	lastCheck         time.Time
	probingOutput     bool
}

func profileChoiceLabel(p calibrate.Profile) string {
	mode := "Sinkron PC + HP"
	if p.Mode == "direct" {
		mode = "Siarkan sistem"
	}
	return p.DisplayName() + " · " + mode + " [" + p.ID[:min(6, len(p.ID))] + "]"
}

func formatProfileSummary(p *calibrate.Profile) string {
	if p == nil {
		return "Belum ada profil kalibrasi tersimpan."
	}
	peers := len(p.TrimsMS)
	if _, hasPC := p.TrimsMS[calibrate.DefaultPCID]; hasPC && peers > 0 {
		peers--
	}
	ts := p.UpdatedAt
	if ts.IsZero() {
		ts = p.VerifiedAt
	}
	when := "—"
	if !ts.IsZero() {
		when = ts.Local().Format("02 Jan 15:04")
	}
	pc := p.PCOutputName
	if pc == "" {
		pc = p.PCOutputID
	}
	return fmt.Sprintf("%s · %d speaker · diperbarui %s", pc, peers, when)
}

func newCalUI() *calUI {
	path, _ := calibrate.DefaultProfilePath()
	store := &calibrate.ProfileStore{}
	initStatus := "Jeda musik sumber, letakkan mikrofon di posisi dengar, lalu klik Mulai kalibrasi."
	initKind := "info"
	if path != "" {
		var warn string
		store, warn = calibrate.LoadProfilesSafe(path)
		if warn != "" {
			initKind = "warning"
			initStatus = warn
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
	c := &calUI{
		micName:           ui.NewSignal(micName),
		micVer:            ui.NewSignal(0),
		micDevices:        mics,
		running:           ui.NewSignal(false),
		status:            ui.NewSignal(initStatus),
		statusKind:        ui.NewSignal(initKind),
		hasResult:         ui.NewSignal(false),
		profileSaved:      ui.NewSignal(false),
		hasProfile:        ui.NewSignal(false),
		needsConfirm:      ui.NewSignal(false),
		lipSyncWarn:       ui.NewSignal(false),
		effectiveMS:       ui.NewSignal(calibrate.SharedLeadMS),
		manualNote:        ui.NewSignal(""),
		rows:              ui.NewSignal(new([]calRow)),
		profileName:       ui.NewSignal(""),
		selectedLabel:     ui.NewSignal(""),
		profileVer:        ui.NewSignal(0),
		activeProfileInfo: ui.NewSignal("Belum ada profil kalibrasi tersimpan."),
		store:             store,
		storePath:         path,
		labelToID:         make(map[string]string),
	}
	c.syncProfileState(initKind == "warning")
	return c
}

func (c *calUI) syncProfileState(preserveStatus bool) {
	clear(c.labelToID)
	if c.store == nil || len(c.store.Profiles) == 0 {
		c.savedProfile = nil
		c.hasProfile.Set(false)
		c.needsConfirm.Set(false)
		c.selectedLabel.Set("")
		c.profileName.Set("")
		c.activeProfileInfo.Set("Belum ada profil kalibrasi tersimpan.")
		c.profileVer.Set(c.profileVer.Peek() + 1)
		return
	}
	for _, p := range c.store.Profiles {
		c.labelToID[profileChoiceLabel(p)] = p.ID
	}
	last, ok := c.store.LastProfile()
	if !ok {
		c.savedProfile = nil
		c.hasProfile.Set(false)
		c.needsConfirm.Set(false)
		c.selectedLabel.Set("")
		c.activeProfileInfo.Set("Belum ada profil kalibrasi tersimpan.")
		c.profileVer.Set(c.profileVer.Peek() + 1)
		return
	}
	c.savedProfile = last
	c.hasProfile.Set(true)
	c.needsConfirm.Set(last.NeedsConfirm)
	c.selectedLabel.Set(profileChoiceLabel(*last))
	c.profileName.Set(last.Name)
	c.activeProfileInfo.Set(formatProfileSummary(last))
	c.profileVer.Set(c.profileVer.Peek() + 1)
	if !preserveStatus {
		c.setStatus("info", "Profil terakhir dimuat: "+last.DisplayName())
	}
}

func (c *calUI) profileChoices() []string {
	if c.store == nil || len(c.store.Profiles) == 0 {
		return []string{"(Belum ada profil)"}
	}
	out := make([]string, 0, len(c.store.Profiles))
	for _, p := range c.store.Profiles {
		out = append(out, profileChoiceLabel(p))
	}
	return out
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

// A worker owns one host session. Detach it before reusing the host for
// another capture. Never wait for RunOnMain while holding the driver lock.
type hostCalDriver struct {
	direct        bool
	mu            sync.Mutex
	host          *lan.Host
	initialActive map[string]bool
	a             *app
}

func (a *app) newCalDriver() *hostCalDriver {
	return &hostCalDriver{host: a.h, initialActive: a.cal.initialPeerActive, a: a, direct: a.directMode()}
}

func (a *app) directMode() bool { return a.liveOn.Peek() && !a.monitorOn.Peek() }

func (a *app) calibrationMode() string {
	if a.directMode() {
		return "direct"
	}
	return "shared"
}

func (d *hostCalDriver) ReferenceWindows(samples [][]float64) {
	d.withHost(func(h *lan.Host) { h.ReferenceWindows(samples) })
}

func (d *hostCalDriver) PlayReference(samples []float32) func() {
	p := audio.NewSound(calibrate.Rate, 1, samples).NewPlayer()
	d.withHost(func(*lan.Host) { p.Play() })
	return func() { p.Close() }
}

func (d *hostCalDriver) detach() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.host != nil {
		d.host.EndCalibration()
		d.host = nil
	}
}

func (d *hostCalDriver) withHost(fn func(*lan.Host)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.host != nil {
		fn(d.host)
	}
}
func (d *hostCalDriver) Begin() { d.withHost((*lan.Host).BeginCalibration) }
func (d *hostCalDriver) End()   { d.withHost((*lan.Host).EndCalibration) }
func (d *hostCalDriver) EnqueuePCM(key string, pcm []byte) {
	d.withHost(func(h *lan.Host) { h.EnqueueCalibrationPCM(key, pcm) })
}
func (d *hostCalDriver) SetTrim(key, session string, ms int, ttl time.Duration) {
	if key == lan.CalTargetPC {
		if d.direct {
			return
		}
		mygo.RunOnMain(func() {
			if d.a.cal.driver != d {
				return
			}
			d.a.monitorDelay.Set(float64(ms))
			if d.a.monitor != nil {
				d.a.monitor.Delay(ms)
			}
		})
		return
	}
	d.withHost(func(h *lan.Host) { h.SetPeerCalibration(key, session, ms, ttl) })
}
func (d *hostCalDriver) RevertTrim(key string, ms int) {
	if key == lan.CalTargetPC || d.initialActive[key] {
		d.SetTrim(key, "restore", ms, 0)
		return
	}
	d.withHost(func(h *lan.Host) { h.ClearPeerCalibration(key) })
}

func (c *calUI) saveStoreWithRollback(mutate func()) error {
	if c.store == nil {
		return nil
	}
	backup := make([]calibrate.Profile, len(c.store.Profiles))
	copy(backup, c.store.Profiles)
	prevLast := c.store.LastProfileID
	mutate()
	if c.storePath != "" {
		if err := c.store.Save(c.storePath); err != nil {
			c.store.Profiles = backup
			c.store.LastProfileID = prevLast
			return err
		}
	}
	return nil
}

func profileMatchesActive(prof calibrate.Profile, outDevID string, peers []lan.PeerInfo) bool {
	if prof.PCOutputID == "" || outDevID == "" || prof.PCOutputID != outDevID || len(peers) == 0 {
		return false
	}
	expected := 0
	for k := range prof.TrimsMS {
		if k != calibrate.DefaultPCID {
			expected++
		}
	}
	if expected != len(peers) {
		return false
	}
	for _, p := range peers {
		if p.InstallID == "" {
			return false
		}
		if _, ok := prof.TrimsMS[p.InstallID]; !ok {
			return false
		}
	}
	return true
}

func (a *app) canAutoApply() bool {
	c := a.cal
	return c != nil && c.store != nil && len(c.store.Profiles) > 0 && a.h != nil &&
		(a.liveOn.Peek() || a.monitorOn.Peek()) && !c.running.Peek() && !c.manualOverride
}

func (a *app) checkSavedCalibrationProfile() {
	c := a.cal
	if !a.canAutoApply() || c.probingOutput || time.Since(c.lastCheck) < 2*time.Second {
		return
	}
	c.lastCheck = time.Now()
	if len(a.h.ActivePeers()) == 0 {
		c.autoAppliedKey = ""
		return
	}
	c.probingOutput = true
	host, monitor := a.h, a.monitor
	go func() {
		dev, err := calibrate.SystemOutputDevice()
		mygo.RunOnMain(func() {
			c.probingOutput = false
			if err == nil && host == a.h && monitor == a.monitor {
				a.matchSavedProfile(dev.ID)
			}
		})
	}()
}

func (a *app) matchSavedProfile(outputID string) {
	if !a.canAutoApply() || outputID == "" {
		return
	}
	c := a.cal
	peers := a.h.ActivePeers()
	if len(peers) == 0 {
		c.autoAppliedKey = ""
		return
	}
	peerIDs := make([]string, 0, len(peers))
	sessions := make([]string, 0, len(peers))
	for _, p := range peers {
		if p.InstallID == "" {
			return
		}
		peerIDs = append(peerIDs, p.InstallID)
		sessions = append(sessions, p.Code)
	}
	sort.Strings(peerIDs)
	prof, ok := c.store.Match(outputID, a.calibrationMode(), calibrate.Rate, peerIDs)
	if !ok {
		return
	}
	sort.Strings(sessions)
	matchKey := prof.ID + "|" + strings.Join(sessions, ",")
	if matchKey == c.autoAppliedKey {
		return
	}
	c.savedProfile = prof
	c.hasProfile.Set(true)
	c.needsConfirm.Set(prof.NeedsConfirm)
	c.selectedLabel.Set(profileChoiceLabel(*prof))
	c.activeProfileInfo.Set(formatProfileSummary(prof))
	c.autoAppliedKey = matchKey
	if !prof.NeedsConfirm {
		a.applyProfileForOutput(outputID)
	}
}

func (a *app) selectCalibrationProfile(label string) {
	c := a.cal
	if c.store == nil {
		return
	}
	id, ok := c.labelToID[label]
	if !ok {
		return
	}
	if c.savedProfile != nil && c.savedProfile.ID == id {
		return
	}
	if err := c.saveStoreWithRollback(func() {
		c.store.SetLastProfile(id)
	}); err != nil {
		c.setStatus("error", "Gagal menyimpan pilihan profil: "+err.Error())
		return
	}
	c.autoAppliedKey = ""
	c.manualOverride = false
	c.syncProfileState(true)
	if c.savedProfile != nil {
		c.setStatus("info", "Profil aktif diganti ke "+c.savedProfile.DisplayName())
	}
	if a.h != nil && a.liveOn.Peek() {
		a.checkSavedCalibrationProfile()
	}
}

func (a *app) applySavedProfile() {
	dev, _ := calibrate.SystemOutputDevice()
	a.applyProfileForOutput(dev.ID)
}

func (a *app) applyProfileForOutput(outputID string) {
	c := a.cal
	if c.savedProfile == nil || c.running.Peek() {
		return
	}
	prof := c.savedProfile
	direct := prof.Mode == "direct"
	if direct != a.directMode() {
		c.setStatus("warning", "Mode profil berbeda. Aktifkan mode siaran yang sesuai dengan profil.")
		return
	}
	c.manualOverride = false
	outMismatch := prof.PCOutputID != "" && outputID != prof.PCOutputID
	// Validate missing registry entries before applying even the PC trim.
	for id, ch := range prof.Channels {
		if outMismatch && id == calibrate.DefaultPCID {
			continue
		}
		if err := (devices.SavedDevice{ID: id, LastChannel: ch}).Validate(); err != nil {
			c.setStatus("error", "Kanal atau identitas perangkat dalam profil tidak valid.")
			return
		}
	}
	if c.store != nil && c.store.LastProfileID != prof.ID {
		if err := c.saveStoreWithRollback(func() {
			c.store.SetLastProfile(prof.ID)
		}); err != nil {
			c.setStatus("error", "Gagal menyimpan pilihan profil: "+err.Error())
			return
		}
	}
	// Persist profile L/R channels to devices.json so offline and non-sync
	// sessions immediately inherit them on connect.
	if len(prof.Channels) > 0 && a.speakers != nil && a.speakers.store != nil {
		if err := a.speakers.saveStoreWithRollback(func() {
			for id, ch := range prof.Channels {
				if (outMismatch || direct) && id == calibrate.DefaultPCID {
					continue
				}
				if !a.speakers.store.SetChannel(id, ch) {
					name := prof.DeviceNames[id]
					if id == calibrate.DefaultPCID {
						name = "PC (Speaker Utama)"
					}
					_, _ = a.speakers.store.Upsert(devices.SavedDevice{
						ID:          id,
						Name:        name,
						LastChannel: ch,
						LastSeenAt:  time.Now(),
					})
				}
			}
		}); err != nil {
			c.setStatus("error", "Profil belum diterapkan sepenuhnya. Gagal menyimpan kanal: "+err.Error())
			return
		}
		a.speakers.offlineVer.Set(a.speakers.offlineVer.Peek() + 1)
	}
	pcTrimApplied := false
	if pcTrim, ok := prof.TrimsMS[calibrate.DefaultPCID]; ok && !outMismatch && !direct {
		a.monitorDelay.Set(float64(pcTrim))
		if a.monitor != nil {
			a.monitor.Delay(pcTrim)
		}
		pcTrimApplied = true
	}
	expectedPeers := 0
	for k := range prof.TrimsMS {
		if k != calibrate.DefaultPCID {
			expectedPeers++
		}
	}
	appliedPeers := 0
	maxTrim := 0
	if a.h != nil {
		for _, p := range a.h.ActivePeers() {
			if trim, ok := prof.TrimsMS[p.InstallID]; ok && p.CanCalibrate {
				a.h.SetPeerCalibration(p.Code, prof.ID, trim, 0)
				appliedPeers++
				if trim > maxTrim {
					maxTrim = trim
				}
			}
		}
		if prof.Channels != nil {
			if !outMismatch && !direct {
				if pcCh, ok := prof.Channels[calibrate.DefaultPCID]; ok {
					a.h.SetLocalChannel(pcCh)
				}
			}
			for _, p := range a.h.ActivePeers() {
				if ch, ok := prof.Channels[p.InstallID]; ok {
					a.h.SetPeerChannel(p.Code, ch)
				}
			}
		}
		a.syncSpeakers()
	}
	eff := calibrate.SharedLeadMS + max(0, maxTrim)
	if direct {
		eff = calibrate.DirectLeadMS + max(0, maxTrim)
	}
	c.effectiveMS.Set(eff)
	c.lipSyncWarn.Set(eff >= calibrate.LipSyncWarnMS)
	c.needsConfirm.Set(false)
	if outMismatch {
		c.setStatus("warning", "Output PC berbeda dengan profil \""+prof.DisplayName()+"\". Trim PC dilewati.")
		return
	}
	if a.h == nil {
		if pcTrimApplied {
			c.setStatus("success", fmt.Sprintf("Profil \"%s\" disiapkan (Koreksi PC %+d ms & kanal tersimpan).", prof.DisplayName(), int(a.monitorDelay.Peek())))
		} else {
			c.setStatus("success", "Profil \""+prof.DisplayName()+"\" disiapkan untuk sesi berikutnya.")
		}
		return
	}
	if appliedPeers < expectedPeers {
		c.setStatus("warning", fmt.Sprintf("Profil \"%s\" diterapkan sebagian (%d/%d speaker cocok).", prof.DisplayName(), appliedPeers, expectedPeers))
		return
	}
	if direct {
		c.setStatus("success", "Profil Siarkan sistem diterapkan ke speaker penerima. Waktu PC tetap.")
		return
	}
	if !a.monitorOn.Peek() {
		c.setStatus("success", "Profil \""+prof.DisplayName()+"\" diterapkan ke speaker & koreksi PC disiapkan.")
		return
	}
	c.setStatus("success", "Profil \""+prof.DisplayName()+"\" diterapkan ke PC dan speaker.")
}

func (a *app) startCalibration() {
	c := a.cal
	if c.running.Peek() || a.h == nil || !a.liveOn.Peek() {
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
	if a.directMode() && (outDev.ID == "" || strings.Contains(strings.ToLower(outDev.Name), "vb-audio virtual cable")) {
		c.setStatus("warning", "Pilih speaker fisik sebagai output default Windows untuk Siarkan sistem.")
		return
	}
	pcName := outDev.Name
	if pcName == "" {
		pcName = "Speaker PC"
	}

	initial := map[string]int{lan.CalTargetPC: int(a.monitorDelay.Peek())}
	initialActive := make(map[string]bool, len(peers))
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
		prevTrim := 0
		if p.CalActive {
			prevTrim = p.CalTrimMS
		}
		initial[p.Code] = prevTrim
		initialActive[p.Code] = p.CalActive
		targets = append(targets, calibrate.Target{
			Key:          p.Code,
			ProfileID:    pid,
			Name:         name,
			RouteID:      p.RouteID,
			Bounds:       calibrate.Bounds{MinMS: -10, MaxMS: 350},
			CanAutoApply: p.CanCalibrate,
			InitialTrim:  prevTrim,
		})
	}
	c.initialTrims = initial
	c.initialPeerActive = initialActive
	c.result = nil
	c.manualOverride = true
	c.hasResult.Set(false)
	c.profileSaved.Set(false)
	c.manualNote.Set("")
	c.running.Set(true)
	c.setStatus("info", "Memulai kalibrasi…")

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	driver := a.newCalDriver()
	c.driver = driver
	go func() {
		defer cancel()
		res, err := calibrate.Run(ctx, driver, calibrate.Config{
			Direct:       driver.direct,
			MicDeviceID:  micID,
			PCOutputID:   outDev.ID,
			PCOutputName: pcName,
			Targets:      targets,
			OnStatus: func(msg string) {
				mygo.RunOnMain(func() {
					if c.driver == driver {
						c.setStatus("info", msg)
					}
				})
			},
		})
		mygo.RunOnMain(func() {
			if c.driver != driver {
				return
			}
			c.driver = nil
			c.running.Set(false)
			c.cancel = nil
			if err != nil {
				c.setStatus("error", "Kalibrasi dibatalkan/gagal: "+err.Error())
				return
			}
			if !res.RolledBack {
				c.result = res
			}
			c.hasResult.Set(!res.RolledBack)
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
				if res.Direct && tg.Key == lan.CalTargetPC {
					mode = "Acuan"
				}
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
	mode := "shared"
	if res.Direct {
		mode = "direct"
	}
	if a.h != nil {
		if !res.Direct {
			channels[calibrate.DefaultPCID] = a.h.LocalChannel()
		}
		for _, p := range a.h.ActivePeers() {
			if p.InstallID != "" {
				channels[p.InstallID] = p.Channel
			}
		}
	}
	return calibrate.Profile{
		Name:         strings.TrimSpace(a.cal.profileName.Peek()),
		PCOutputID:   pcID,
		PCOutputName: pcName,
		Mode:         mode,
		SampleRate:   calibrate.Rate,
		TrimsMS:      res.ProfileTrimsMS,
		Channels:     channels,
		DeviceNames:  res.DeviceNames,
		RouteIDs:     res.RouteIDs,
		LastErrorMS:  lastErr,
		VerifiedAt:   time.Now(),
		UpdatedAt:    time.Now(),
		NeedsConfirm: res.NeedsRouteConfirm,
	}
}

func (a *app) saveCalibrationProfile() {
	c := a.cal
	if c.result == nil || c.result.RolledBack || c.store == nil || c.storePath == "" {
		return
	}
	res := c.result
	prof := a.buildProfileFromResult(res)
	if err := prof.Validate(); err != nil {
		c.setStatus("error", "Profil tidak valid: "+err.Error())
		return
	}
	var saved calibrate.Profile
	err := c.saveStoreWithRollback(func() {
		if prof.Name != "" {
			saved = c.store.SaveNamed(prof)
		} else {
			saved = c.store.Upsert(prof)
		}
	})
	if err != nil {
		c.setStatus("error", "Gagal menyimpan profil: "+err.Error())
		return
	}
	// Ensure PC and peer trims are applied persistently.
	if pcTrim, ok := res.TrimsMS[lan.CalTargetPC]; ok && !res.Direct {
		a.monitorDelay.Set(float64(pcTrim))
		if a.monitor != nil {
			a.monitor.Delay(pcTrim)
		}
	}
	if a.h != nil {
		for _, p := range a.h.ActivePeers() {
			if trim, ok := res.TrimsMS[p.Code]; ok && p.CanCalibrate {
				a.h.SetPeerCalibration(p.Code, saved.ID, trim, 0)
			}
		}
	}
	c.autoAppliedKey = ""
	c.manualOverride = false
	c.profileSaved.Set(true)
	c.syncProfileState(true)
	c.setStatus("success", "Profil \""+saved.DisplayName()+"\" disimpan ke "+filepath.Base(c.storePath))
}

func (a *app) updateSelectedCalibrationProfile() {
	c := a.cal
	if c.savedProfile == nil || c.store == nil || c.storePath == "" {
		return
	}
	prof := *c.savedProfile
	if name := strings.TrimSpace(c.profileName.Peek()); name != "" {
		prof.Name = name
	}
	hwSkipped := false
	if a.h != nil && a.liveOn.Peek() && prof.Mode == a.calibrationMode() {
		outDev, _ := calibrate.SystemOutputDevice()
		peers := a.h.ActivePeers()
		if profileMatchesActive(prof, outDev.ID, peers) {
			nextTrims := make(map[string]int, len(prof.TrimsMS))
			for k, v := range prof.TrimsMS {
				nextTrims[k] = v
			}
			nextChannels := make(map[string]int, len(prof.Channels))
			for k, v := range prof.Channels {
				nextChannels[k] = v
			}
			if !a.directMode() {
				nextTrims[calibrate.DefaultPCID] = int(a.monitorDelay.Peek())
				nextChannels[calibrate.DefaultPCID] = a.h.LocalChannel()
			}
			for _, p := range peers {
				if p.CalActive {
					nextTrims[p.InstallID] = p.CalTrimMS
				}
				nextChannels[p.InstallID] = p.Channel
			}
			prof.TrimsMS = nextTrims
			prof.Channels = nextChannels
		} else {
			hwSkipped = true
		}
	}
	prof.UpdatedAt = time.Now()
	if err := prof.Validate(); err != nil {
		c.setStatus("error", "Profil tidak valid: "+err.Error())
		return
	}
	var saved calibrate.Profile
	if err := c.saveStoreWithRollback(func() {
		saved = c.store.SaveNamed(prof)
	}); err != nil {
		c.setStatus("error", "Gagal memperbarui profil: "+err.Error())
		return
	}
	c.autoAppliedKey = ""
	c.manualOverride = false
	c.syncProfileState(true)
	if hwSkipped {
		c.setStatus("warning", "Nama profil diperbarui, tetapi trim/kanal tidak diubah karena perangkat aktif tidak cocok.")
		return
	}
	c.setStatus("success", "Profil \""+saved.DisplayName()+"\" diperbarui.")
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
	profs, err := calibrate.ImportProfiles(paths[0])
	if err != nil {
		c.setStatus("error", "Gagal mengimpor profil: "+err.Error())
		return
	}
	if err := c.saveStoreWithRollback(func() {
		for _, prof := range profs {
			c.store.Upsert(prof)
		}
	}); err != nil {
		c.setStatus("error", "Gagal menyimpan profil impor: "+err.Error())
		return
	}
	c.hasResult.Set(false)
	c.profileSaved.Set(true)
	c.autoAppliedKey = ""
	c.syncProfileState(true)
	c.setStatus("success", fmt.Sprintf("%d profil diimpor dan disimpan ke %s", len(profs), filepath.Base(c.storePath)))
}

func (a *app) restoreCalibration() {
	c := a.cal
	c.stop()
	c.result = nil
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
		for _, p := range a.h.ActivePeers() {
			if c.initialPeerActive[p.Code] {
				a.h.SetPeerCalibration(p.Code, "restore", c.initialTrims[p.Code], 0)
			} else {
				a.h.ClearPeerCalibration(p.Code)
			}
		}
	}
	c.effectiveMS.Set(calibrate.SharedLeadMS)
	c.lipSyncWarn.Set(false)
	c.autoAppliedKey = ""
	c.manualOverride = true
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
	prevLast := c.store.LastProfileID
	c.store.Delete(c.savedProfile.ID)
	if c.storePath != "" {
		if err := c.store.Save(c.storePath); err != nil {
			c.store.Profiles = backup
			c.store.LastProfileID = prevLast
			c.setStatus("error", "Gagal menghapus profil dari disk: "+err.Error())
			return
		}
	}
	c.autoAppliedKey = ""
	c.profileSaved.Set(false)
	if a.h != nil {
		a.h.ClearAllCalibrations()
	}
	c.syncProfileState(true)
	c.setStatus("info", "Profil kalibrasi dihapus dari disk.")
}

// savedProfilesCard renders the saved profile manager inside Settings.
func (a *app) savedProfilesCard() {
	c := a.cal
	card(func() {
		sectionLabel("PROFIL KALIBRASI TERSIMPAN")
		infoBar(c.statusKind, c.status)
		settingsRow("Profil aktif", "Profil terakhir otomatis dimuat saat startup dan dapat langsung diterapkan kapan saja.", func() {
			ui.Select(c.selectedLabel, func() []string {
				_ = c.profileVer.Get()
				return c.profileChoices()
			}).Label("Profil kalibrasi").Disabled(func() bool { return !c.hasProfile.Get() }).Style(s.MinWidth(220))
			ui.Watch(func() string { return c.selectedLabel.Get() }, func(v, prev string) {
				if v != prev && v != "" {
					a.selectCalibrationProfile(v)
				}
			})
		})
		ui.Text(func() string { return c.activeProfileInfo.Get() }).Style(s.FontSize(12), s.TextColor(colorTextMuted))
		ui.Show(c.hasProfile, func() {
			dividerLine()
			settingsRow("Nama profil", "Ubah nama atau simpan ulang trim & kanal speaker saat ini ke profil aktif.", func() {
				ui.TextInput(c.profileName).Label("Nama profil").Placeholder("mis. Musik, Ruang Tamu").Style(s.MinWidth(180))
				ui.Button("Perbarui").Style(secondaryBtnStyle()).OnClick(a.updateSelectedCalibrationProfile)
			})
		})
		dividerLine()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(c.hasProfile, func() {
				ui.Button("Terapkan").Style(primaryBtnStyle()).OnClick(a.applySavedProfile)
			})
			ui.Button("Impor JSON").Style(secondaryBtnStyle()).OnClick(a.importCalibrationProfile)
			ui.Show(func() bool { return c.hasResult.Get() || c.hasProfile.Get() }, func() {
				ui.Button("Ekspor JSON").Style(secondaryBtnStyle()).OnClick(a.exportCalibrationResult)
			})
			if c.storePath != "" {
				ui.Button("Buka folder").Style(secondaryBtnStyle()).OnClick(a.openCalibrationFolder)
			}
			ui.Spacer()
			ui.Show(c.hasProfile, func() {
				ui.Button("Hapus").Style(dangerBtnStyle()).OnClick(func() {
					a.confirm.ask(
						"Hapus profil kalibrasi?",
						"Profil terpilih akan dihapus permanen dari komputer ini.",
						"Hapus",
						true,
						a.deleteCalibrationProfile,
					)
				})
			})
		})
	})
}

func (a *app) calibrationCard() {
	c := a.cal
	canCalibrate := func() bool { return a.liveOn.Get() && a.peerCount.Get() > 0 }
	card(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconMic).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
			sectionLabel("KALIBRASI OTOMATIS (BETA · v0.6)")
		})
		ui.Show(func() bool { return !canCalibrate() && !c.running.Get() }, func() {
			ui.Row().Style(s.Width(s.Fill), s.PaddingX(12), s.PaddingY(8), s.Radius(6), s.Background(colorInfoBg), s.BorderWidth(1), s.BorderColor(colorInfoBorder), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(iconInfo).Style(s.Width(14), s.Height(14), s.TextColor(colorInfoText), s.Shrink(0))
				ui.Text(func() string {
					if !a.hosting.Get() || a.peerCount.Get() == 0 {
						return "Hubungkan minimal satu speaker, lalu pilih Siarkan sistem untuk memulai kalibrasi."
					}
					return "Pilih Siarkan sistem untuk kalibrasi tanpa Virtual Cable."
				}).Style(s.FontSize(12), s.TextColor(colorInfoText), s.Grow(1), s.Shrink(1))
			})
		})
		ui.Show(func() bool { return a.liveOn.Get() && !a.monitorOn.Get() }, func() {
			ui.Text("Jeda audio lain. PC menjadi acuan tetap. Hanya waktu speaker penerima yang dikoreksi.").Style(s.FontSize(12), s.TextColor(colorTextMuted), s.Width(s.Fill))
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
					ui.Button("Mulai kalibrasi").Style(primaryBtnStyle()).Disabled(func() bool { return !canCalibrate() }).OnClick(a.startCalibration)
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
					ui.Show(func() bool { return c.hasProfile.Get() && !c.hasResult.Get() }, func() {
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
}
