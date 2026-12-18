package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/collector"
	"github.com/yhzhu99/KeyPulse/internal/rime"
	"github.com/yhzhu99/KeyPulse/internal/store"
	"github.com/yhzhu99/KeyPulse/internal/uiapp"
	"github.com/yhzhu99/KeyPulse/internal/voxt"
)

type runtimeApp struct {
	statistics       *store.Store
	dashboard        *uiapp.App
	collector        *collector.Collector
	window           *mygo.Window
	popover          *mygo.Window
	popoverClosing   bool
	tray             *mygo.Tray
	lock             *os.File
	mu               sync.RWMutex
	performMu        sync.Mutex
	refreshScheduler *refreshScheduler
	syncMu           sync.Mutex
	quitting         atomic.Bool
	stopPoll         chan struct{}
	voxtSignature    voxt.FileSignature
	voxtPath         string
	watcher          *rime.Watcher
	voxtWatcher      *voxt.Watcher
	voxtWatcherMu    sync.Mutex
	lastTrayTitle    string
	lastTrayTip      string
	lastDashboardKey string
	lastPopoverKey   string
	showTitle        atomic.Bool
}

// refreshScheduler implements leading + trailing coalescing: the first
// refresh runs immediately, later requests within the interval merge into one
// trailing refresh, and no timer remains once activity stops.
type refreshScheduler struct {
	interval time.Duration
	mu       sync.Mutex
	last     time.Time
	pending  bool
	timer    *time.Timer
	stopped  bool
	fire     func()
}

func newRefreshScheduler(interval time.Duration, fire func()) *refreshScheduler {
	return &refreshScheduler{interval: interval, fire: fire}
}

func (scheduler *refreshScheduler) Request(force bool) {
	if scheduler == nil {
		return
	}
	scheduler.mu.Lock()
	if scheduler.stopped {
		scheduler.mu.Unlock()
		return
	}
	now := time.Now()
	if !force && !scheduler.last.IsZero() && now.Sub(scheduler.last) < scheduler.interval {
		scheduler.pending = true
		if scheduler.timer == nil {
			wait := scheduler.interval - now.Sub(scheduler.last)
			scheduler.timer = time.AfterFunc(wait, scheduler.trailing)
		}
		scheduler.mu.Unlock()
		return
	}
	scheduler.last = now
	scheduler.pending = false
	if scheduler.timer != nil {
		scheduler.timer.Stop()
		scheduler.timer = nil
	}
	fire := scheduler.fire
	scheduler.mu.Unlock()
	if fire != nil {
		fire()
	}
}

func (scheduler *refreshScheduler) trailing() {
	scheduler.mu.Lock()
	scheduler.timer = nil
	if scheduler.stopped || !scheduler.pending {
		scheduler.mu.Unlock()
		return
	}
	scheduler.pending = false
	scheduler.last = time.Now()
	fire := scheduler.fire
	scheduler.mu.Unlock()
	if fire != nil {
		fire()
	}
}

func (scheduler *refreshScheduler) Stop() {
	if scheduler == nil {
		return
	}
	scheduler.mu.Lock()
	scheduler.stopped = true
	scheduler.pending = false
	if scheduler.timer != nil {
		scheduler.timer.Stop()
		scheduler.timer = nil
	}
	scheduler.mu.Unlock()
}

func main() {
	if runtime.GOOS != "darwin" {
		log.Println("KeyPulse 仅支持 macOS；数据层仍可在其他平台测试")
		return
	}
	lock, err := acquireLock()
	if err != nil {
		log.Fatal(err)
	}
	defer releaseLock(lock)

	statistics, err := store.New("")
	if err != nil {
		log.Fatal(err)
	}
	application := &runtimeApp{statistics: statistics, lock: lock, stopPoll: make(chan struct{})}
	application.refreshScheduler = newRefreshScheduler(100*time.Millisecond, application.performRefresh)
	application.showTitle.Store(true)
	application.dashboard = uiapp.New(statistics)
	application.dashboard.OpenPermissions = collector.OpenPermissions
	application.dashboard.Restart = application.restart
	application.watcher = rime.NewWatcher("", func(at time.Time, app string, zh, enWords, enChars int) {
		if application.collector != nil {
			application.collector.ResetWords()
			if time.Since(at) <= 15*time.Second && time.Since(at) >= -5*time.Second {
				application.collector.MarkRimeActivity()
			}
		}
		if !application.dashboard.IsPaused() {
			_ = statistics.AddRimeCommit(at, app, zh, enWords, enChars)
			application.refresh(true)
		}
	})
	_ = application.watcher.EnsureInstalled()
	sink := eventSink{
		statistics: application.statistics,
		dashboard:  application.dashboard,
		refresh:    func() { application.refresh(false) },
	}
	application.collector = collector.New(sink)
	application.collector.SetChineseMode(application.watcher.IsChineseMode)
	// Warm up frontmost app & IME synchronously on the main thread before
	// starting background watchers so early Rime commits never miss app attribution.
	collector.Warmup()
	application.dashboard.RimeStatus = func() string {
		switch application.watcher.Status() {
		case rime.StatusConnected:
			return "已连接"
		case rime.StatusInstalled:
			return "已安装"
		default:
			return "未检测到"
		}
	}
	application.dashboard.VoxtStatus = application.voxtStatus
	application.dashboard.KeyboardStatus = func() string {
		if application.collector.StalePermission() {
			return "需重授"
		}
		if application.collector.PermissionRequired() {
			return "待授权"
		}
		return "正常"
	}
	_ = application.collector.Start()
	application.watcher.Start()
	_, _ = application.syncVoxt()
	application.startVoxtWatcher()

	mygo.App.SetName("KeyPulse")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		application.quitting.Store(true)
		application.refreshScheduler.Stop()
		close(application.stopPoll)
		application.collector.Stop()
		watcher := application.watcher
		go watcher.Stop()
		go application.stopVoxtWatcher()
		_ = application.statistics.Close()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		application.mu.RLock()
		popover := application.popover
		tray := application.tray
		application.mu.RUnlock()
		if popover != nil {
			popover.Close()
		}
		if tray != nil {
			tray.Destroy()
		}
	})
	mygo.App.WhenReady(application.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

type eventSink struct {
	statistics *store.Store
	dashboard  *uiapp.App
	refresh    func()
}

func (sink eventSink) PermissionRequired(required bool) {
	sink.dashboard.SetPermissionRequired(required)
	if sink.refresh != nil {
		sink.refresh()
	}
}

func (sink eventSink) Keyboard(event collector.KeyEvent) {
	if sink.dashboard.IsPaused() || event.Secure {
		return
	}
	_ = sink.statistics.AddKeystroke(time.Now(), event.App)
	if event.ZhChars > 0 && !event.SquirrelRime {
		_ = sink.statistics.AddDirectCJK(time.Now(), event.App, event.ZhChars)
	}
	if event.EnWords > 0 {
		_ = sink.statistics.AddKeyboardEnglish(time.Now(), event.App, event.EnWords)
	}
	if sink.refresh != nil {
		sink.refresh()
	}
}

func (sink eventSink) WordCounts(app string, counts collector.WordCounts) {
	if sink.dashboard.IsPaused() || counts.EnWords == 0 {
		return
	}
	_ = sink.statistics.AddKeyboardEnglish(time.Now(), app, counts.EnWords)
	if sink.refresh != nil {
		sink.refresh()
	}
}

func (sink eventSink) Shortcut(event collector.ShortcutEvent) {
	if sink.dashboard.IsPaused() || event.Secure {
		return
	}
	_ = sink.statistics.AddShortcut(time.Now(), event.App, collector.NormalizeShortcut(event))
	if sink.refresh != nil {
		sink.refresh()
	}
}

func (application *runtimeApp) resolvedVoxtPath() string {
	if application.voxtPath != "" {
		return application.voxtPath
	}
	return voxt.DefaultPath()
}

func (application *runtimeApp) voxtStatus() string {
	application.voxtWatcherMu.Lock()
	watcher := application.voxtWatcher
	application.voxtWatcherMu.Unlock()
	if watcher != nil {
		switch watcher.Status() {
		case voxt.StatusWatching:
			return "正常"
		case voxt.StatusReady:
			return "待连接"
		default:
			return "未检测到"
		}
	}
	if voxt.Signature(application.resolvedVoxtPath()).DBExists {
		return "待连接"
	}
	return "未检测到"
}

func (application *runtimeApp) syncVoxt() (voxt.Result, error) {
	application.syncMu.Lock()
	defer application.syncMu.Unlock()
	syncer := voxt.New(application.resolvedVoxtPath())
	var total voxt.Result
	var lastErr error
	// Bounded second pass catches any voice write that landed while the first
	// read-only SQLite scan was in flight.
	for attempt := 0; attempt < 2; attempt++ {
		beforeSig := syncer.Signature()
		result, err := syncer.Sync(context.Background(), application.statistics)
		lastErr = err
		if err != nil {
			break
		}
		total.Rows = result.Rows
		total.Added += result.Added
		total.Characters += result.Characters
		total.AudioMS += result.AudioMS
		application.mu.Lock()
		application.voxtSignature = beforeSig
		application.mu.Unlock()
		if syncer.Signature().Equal(beforeSig) {
			break
		}
	}
	if total.Added > 0 {
		application.refresh(true)
	}
	return total, lastErr
}

func (application *runtimeApp) syncVoxtIfChanged() {
	if application.quitting.Load() || application.dashboard.IsPaused() {
		return
	}
	signature := voxt.Signature(application.resolvedVoxtPath())
	application.mu.RLock()
	last := application.voxtSignature
	application.mu.RUnlock()
	if !signature.Equal(last) {
		_, _ = application.syncVoxt()
	}
}

func (application *runtimeApp) togglePaused() {
	paused := !application.dashboard.IsPaused()
	application.dashboard.SetPaused(paused)
	if !paused {
		go application.syncVoxtIfChanged()
	}
	application.refresh(true)
}

func (application *runtimeApp) startVoxtWatcher() {
	path := application.resolvedVoxtPath()
	watcher := voxt.NewWatcher(path, application.onVoxtChanged)
	application.voxtWatcherMu.Lock()
	old := application.voxtWatcher
	application.voxtWatcher = watcher
	application.voxtWatcherMu.Unlock()
	if old != nil {
		go old.Stop()
	}
	watcher.Start()
	application.refresh(true)
	application.mu.RLock()
	last := application.voxtSignature
	application.mu.RUnlock()
	if !voxt.Signature(path).Equal(last) {
		go func() { _, _ = application.syncVoxt() }()
	}
}

func (application *runtimeApp) stopVoxtWatcher() {
	application.voxtWatcherMu.Lock()
	watcher := application.voxtWatcher
	application.voxtWatcher = nil
	application.voxtWatcherMu.Unlock()
	if watcher != nil {
		watcher.Stop()
	}
}

func (application *runtimeApp) onVoxtChanged(signature voxt.FileSignature) {
	if application.quitting.Load() {
		return
	}
	// Always refresh so live Header Voxt status reflects DB creation/removal.
	application.refresh(false)
	if application.dashboard.IsPaused() {
		return
	}
	if !signature.DBExists {
		return
	}
	_, _ = application.syncVoxt()
}

func (application *runtimeApp) restart() {
	path, _ := os.Executable()
	if index := strings.Index(path, ".app/"); index >= 0 {
		path = path[:index+4]
	}
	// Release the kernel lock before launching the replacement bundle.
	application.mu.Lock()
	lock := application.lock
	application.lock = nil
	application.mu.Unlock()
	releaseLock(lock)
	go func() {
		_ = exec.Command("open", path).Run()
		mygo.App.Quit()
	}()
}

func (application *runtimeApp) refresh(force bool) {
	application.refreshScheduler.Request(force)
}

func (application *runtimeApp) refreshKey(todayDate string) string {
	kb := ""
	if application.dashboard.KeyboardStatus != nil {
		kb = application.dashboard.KeyboardStatus()
	}
	rm := ""
	if application.dashboard.RimeStatus != nil {
		rm = application.dashboard.RimeStatus()
	}
	vx := ""
	if application.dashboard.VoxtStatus != nil {
		vx = application.dashboard.VoxtStatus()
	}
	return fmt.Sprintf("%d|%s|%t|%t|%s|%s|%s|%t",
		application.statistics.Generation(),
		todayDate,
		application.dashboard.PermissionRequired(),
		application.dashboard.IsPaused(),
		kb, rm, vx,
		application.showTitle.Load(),
	)
}

func (application *runtimeApp) performRefresh() {
	if application.quitting.Load() {
		return
	}
	application.performMu.Lock()
	defer application.performMu.Unlock()
	application.mu.RLock()
	window := application.window
	popover := application.popover
	tray := application.tray
	application.mu.RUnlock()
	todayDate := time.Now().Format("2006-01-02")
	stateKey := application.refreshKey(todayDate)
	if window != nil && window.IsVisible() && stateKey != application.lastDashboardKey {
		application.lastDashboardKey = stateKey
		window.Invalidate()
	}
	if popover != nil && stateKey != application.lastPopoverKey {
		application.lastPopoverKey = stateKey
		popover.Invalidate()
	}
	if tray != nil {
		today := application.statistics.TodaySummary(todayDate)
		permRequired := application.dashboard.PermissionRequired()
		title := ""
		if application.showTitle.Load() {
			title = trayDisplayTitle(today.OutputTotal, permRequired)
		}
		tip := fmt.Sprintf("今日产出 %d 字词 · 中文 %d · 英文 %d · 击键 %d", today.OutputTotal, today.ZhTotal, today.EnWordsTotal, today.Keystrokes)
		if permRequired {
			tip = "需重新授权「输入监控」，物理击键与英文统计暂停 · " + tip
		}
		if title != application.lastTrayTitle {
			application.lastTrayTitle = title
			tray.SetTitle(title)
		}
		if tip != application.lastTrayTip {
			application.lastTrayTip = tip
			tray.SetToolTip(tip)
		}
	}
}

func (application *runtimeApp) ready() {
	var err error
	application.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), IconIsTemplate: true, ToolTip: "KeyPulse"})
	if err != nil {
		log.Fatal(err)
	}
	application.tray.OnClick(application.togglePopover)
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开面板", Click: func(*mygo.MenuItem, *mygo.Window) {
			application.showDashboard()
		}},
		{Label: "暂停/恢复统计", Click: func(*mygo.MenuItem, *mygo.Window) {
			application.togglePaused()
		}},
		mygo.Separator(),
		{Label: "退出 KeyPulse", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	application.tray.OnRightClick(func() {
		application.closePopover()
		application.tray.SetMenu(menu)
		defer application.tray.SetMenu(nil)
		application.tray.PopUpMenu()
	})
	application.refresh(true)
	go application.voxtFallbackLoop()
	go application.midnightLoop()
}

func (application *runtimeApp) midnightLoop() {
	for {
		now := time.Now().Local()
		nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 1, 0, time.Local)
		timer := time.NewTimer(time.Until(nextMidnight))
		select {
		case <-timer.C:
			if !application.quitting.Load() {
				application.refresh(true)
			}
		case <-application.stopPoll:
			timer.Stop()
			return
		}
	}
}

func (application *runtimeApp) ensureDashboardWindow() *mygo.Window {
	application.mu.Lock()
	if application.window != nil && !application.window.IsDestroyed() {
		window := application.window
		application.mu.Unlock()
		return window
	}
	application.mu.Unlock()

	window := mygo.NewWindow(mygo.WindowOptions{
		Title:       "KeyPulse",
		Width:       980,
		Height:      720,
		MinWidth:    840,
		MinHeight:   620,
		Hidden:      true,
		Content:     ui.View(application.dashboard.View),
		SkipTaskbar: true,
	})
	window.OnClosed(func() {
		application.mu.Lock()
		if application.window == window {
			application.window = nil
		}
		application.mu.Unlock()
	})
	window.OnShow(func() {
		application.performMu.Lock()
		application.lastDashboardKey = ""
		application.performMu.Unlock()
		application.refresh(true)
	})
	application.mu.Lock()
	if application.window != nil && !application.window.IsDestroyed() {
		existing := application.window
		application.mu.Unlock()
		window.Destroy()
		return existing
	}
	application.window = window
	application.mu.Unlock()
	return window
}

func (application *runtimeApp) showDashboard() {
	application.closePopover()
	window := application.ensureDashboardWindow()
	window.Show()
	window.Focus()
	application.refresh(true)
}

func (application *runtimeApp) closePopover() {
	application.mu.Lock()
	popover := application.popover
	if popover != nil {
		application.popoverClosing = true
	}
	application.mu.Unlock()
	if popover != nil {
		popover.Close()
	}
}

func (application *runtimeApp) togglePopover() {
	application.mu.Lock()
	popover := application.popover
	closing := application.popoverClosing
	if popover != nil && !closing {
		application.popoverClosing = true
	}
	application.mu.Unlock()
	if popover != nil {
		if !closing {
			popover.Close()
		}
		return
	}
	if closing {
		return
	}
	view := &uiapp.PopoverView{
		Store:           application.statistics,
		Permission:      func() bool { return application.dashboard.PermissionRequired() },
		OpenPermissions: collector.OpenPermissions,
		Restart:         application.restart,
		KeyboardStatus:  application.dashboard.KeyboardStatus,
		RimeStatus:      application.dashboard.RimeStatus,
		VoxtStatus:      application.dashboard.VoxtStatus,
		OpenDashboard:   application.showDashboard,
		Paused:  func() bool { return application.dashboard.IsPaused() },
		OnPause: application.togglePaused,
		OnQuit:  mygo.App.Quit,
		ShowTitle: application.showTitle.Load,
		SetShowTitle: func(value bool) {
			application.showTitle.Store(value)
			application.refresh(true)
		},
	}
	popoverHeight := 356
	if application.dashboard.PermissionRequired() {
		popoverHeight = 408
	}
	popover = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      application.tray,
		Placement: mygo.PlacementBottom,
		Gap:       4,
		Width:     360,
		Height:    popoverHeight,
		Focusable: true,
		Shadow:    true,
		Popover:   true,
		Content:   ui.View(view.View),
	})
	application.mu.Lock()
	application.popover = popover
	application.popoverClosing = false
	application.mu.Unlock()
	application.performMu.Lock()
	application.lastPopoverKey = ""
	application.performMu.Unlock()
	popover.OnClosed(func() {
		application.mu.Lock()
		if application.popover == popover {
			application.popover = nil
			application.popoverClosing = false
		}
		application.mu.Unlock()
	})
	application.refresh(true)
}

func (application *runtimeApp) voxtFallbackLoop() {
	for {
		interval := 10 * time.Minute
		application.voxtWatcherMu.Lock()
		watcher := application.voxtWatcher
		application.voxtWatcherMu.Unlock()
		if watcher == nil || !watcher.Active() {
			interval = 30 * time.Second
		}
		timer := time.NewTimer(interval)
		select {
		case <-timer.C:
			application.voxtFallbackTick()
		case <-application.stopPoll:
			timer.Stop()
			return
		}
	}
}

func (application *runtimeApp) voxtFallbackTick() {
	if application.quitting.Load() {
		return
	}
	application.syncVoxtIfChanged()
	application.voxtWatcherMu.Lock()
	watcher := application.voxtWatcher
	application.voxtWatcherMu.Unlock()
	if watcher == nil || !watcher.Active() {
		dir := filepath.Dir(application.resolvedVoxtPath())
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			application.startVoxtWatcher()
		}
	}
}

func acquireLock() (*os.File, error) {
	home, _ := os.UserHomeDir()
	directory := filepath.Join(home, "Library", "Application Support", "KeyPulse")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return nil, err
	}
	return acquireLockAt(filepath.Join(directory, "keypulse.lock"))
}

func acquireLockAt(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("KeyPulse 已在运行: %w", err)
	}
	if err := file.Truncate(0); err != nil {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
		return nil, err
	}
	if _, err := file.WriteString(strconv.Itoa(os.Getpid()) + "\n"); err != nil {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func releaseLock(file *os.File) {
	if file == nil {
		return
	}
	path := file.Name()
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	_ = file.Close()
	_ = os.Remove(path)
}

func trayTitle(output int) string {
	if output >= 1000 {
		return fmt.Sprintf(" %.1fk", float64(output)/1000)
	}
	return fmt.Sprintf(" %d字词", output)
}

func trayDisplayTitle(output int, permissionRequired bool) string {
	base := trayTitle(output)
	if permissionRequired {
		return base + " · 待授权"
	}
	return base
}

func trayIcon() []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{R: 17, G: 24, B: 39, A: 255}
	pulse := color.NRGBA{R: 52, G: 168, B: 118, A: 255}

	// A rounded keycap silhouette keeps the template icon legible at 16px.
	drawRoundedRect(canvas, image.Rect(4, 4, 28, 28), 6, ink)
	drawRoundedRect(canvas, image.Rect(6, 6, 26, 26), 4, color.NRGBA{A: 0})
	points := []image.Point{{8, 18}, {11, 18}, {13, 12}, {16, 21}, {19, 15}, {21, 18}, {24, 18}}
	drawPolyline(canvas, points, pulse, 2)

	var output bytes.Buffer
	_ = png.Encode(&output, canvas)
	return output.Bytes()
}

func drawRoundedRect(dst *image.NRGBA, rect image.Rectangle, radius int, c color.NRGBA) {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			dx := minDistanceToEdge(x, rect.Min.X, rect.Max.X-1)
			dy := minDistanceToEdge(y, rect.Min.Y, rect.Max.Y-1)
			if dx >= radius || dy >= radius || (radius-dx)*(radius-dx)+(radius-dy)*(radius-dy) <= radius*radius {
				dst.SetNRGBA(x, y, c)
			}
		}
	}
}

func minDistanceToEdge(value, low, high int) int {
	if value-low < high-value {
		return value - low
	}
	return high - value
}

func drawPolyline(dst *image.NRGBA, points []image.Point, c color.NRGBA, width int) {
	for i := 1; i < len(points); i++ {
		drawSegment(dst, points[i-1], points[i], c, width)
	}
}

func drawSegment(dst *image.NRGBA, from, to image.Point, c color.NRGBA, width int) {
	dx, dy := to.X-from.X, to.Y-from.Y
	steps := absInt(dx)
	if absInt(dy) > steps {
		steps = absInt(dy)
	}
	if steps == 0 {
		drawCircle(dst, from, width/2, c)
		return
	}
	for step := 0; step <= steps; step++ {
		x := from.X + dx*step/steps
		y := from.Y + dy*step/steps
		drawCircle(dst, image.Point{X: x, Y: y}, width/2, c)
	}
}

func drawCircle(dst *image.NRGBA, center image.Point, radius int, c color.NRGBA) {
	for y := center.Y - radius; y <= center.Y+radius; y++ {
		for x := center.X - radius; x <= center.X+radius; x++ {
			if dx, dy := x-center.X, y-center.Y; dx*dx+dy*dy <= radius*radius {
				dst.SetNRGBA(x, y, c)
			}
		}
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
