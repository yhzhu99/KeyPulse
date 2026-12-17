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
	statistics     *store.Store
	dashboard      *uiapp.App
	collector      *collector.Collector
	window         *mygo.Window
	popover        *mygo.Window
	popoverClosing bool
	tray           *mygo.Tray
	lock           *os.File
	mu             sync.RWMutex
	lastRefreshNS  atomic.Int64
	syncMu         sync.Mutex
	quitting       bool
	stopPoll       chan struct{}
	voxtSignature  voxt.FileSignature
	lastVoxtSync   time.Time
	watcher        *rime.Watcher
	showTitle      atomic.Bool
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
	application.showTitle.Store(true)
	application.dashboard = uiapp.New(statistics)
	application.dashboard.OpenPermissions = collector.OpenPermissions
	application.dashboard.OnSync = application.syncMessage
	application.dashboard.Restart = application.restart
	application.watcher = rime.NewWatcher("", func(at time.Time, app string, zh, enWords, enChars int) {
		if !application.dashboard.IsPaused() {
			_ = statistics.AddRimeCommit(at, app, zh, enWords, enChars)
			application.refresh(true)
		}
	})
	_ = application.watcher.EnsureInstalled()
	application.watcher.Start()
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
	application.dashboard.VoxtStatus = func() string { return "正常" }
	sink := eventSink{
		statistics: application.statistics,
		dashboard:  application.dashboard,
		refresh:    func() { application.refresh(false) },
	}
	application.collector = collector.New(sink)
	application.collector.SetChineseMode(application.watcher.IsChineseMode)
	application.dashboard.KeyboardStatus = func() string {
		if application.collector.PermissionRequired() {
			return "待授权"
		}
		return "正常"
	}
	_ = application.collector.Start()
	_, _ = application.syncVoxt()
	application.voxtSignature = voxt.New("").Signature()
	application.lastVoxtSync = time.Now()

	mygo.App.SetName("KeyPulse")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		application.quitting = true
		close(application.stopPoll)
		application.collector.Stop()
		application.watcher.Stop()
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
		_ = sink.statistics.AddRimeCommit(time.Now(), event.App, 0, event.EnWords, event.EnChars)
	}
	if sink.refresh != nil {
		sink.refresh()
	}
}

func (sink eventSink) WordCounts(app string, counts collector.WordCounts) {
	if sink.dashboard.IsPaused() || counts.EnWords == 0 {
		return
	}
	_ = sink.statistics.AddRimeCommit(time.Now(), app, 0, counts.EnWords, counts.EnChars)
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

func (application *runtimeApp) syncVoxt() (voxt.Result, error) {
	application.syncMu.Lock()
	defer application.syncMu.Unlock()
	result, err := voxt.New("").Sync(context.Background(), application.statistics)
	signature := voxt.New("").Signature()
	application.mu.Lock()
	application.lastVoxtSync = time.Now()
	application.voxtSignature = signature
	application.mu.Unlock()
	application.refresh(true)
	return result, err
}

func (application *runtimeApp) syncMessage() (string, error) {
	result, err := application.syncVoxt()
	if err != nil {
		return "同步失败：" + err.Error(), err
	}
	return fmt.Sprintf("已同步 %d 条 Voxt 记录，新增 %d 条", result.Rows, result.Added), nil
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
	if !force {
		now := time.Now().UnixNano()
		last := application.lastRefreshNS.Load()
		if now-last < int64(100*time.Millisecond) {
			return
		}
		application.lastRefreshNS.Store(now)
	}
	application.mu.RLock()
	window := application.window
	popover := application.popover
	tray := application.tray
	application.mu.RUnlock()
	if window != nil {
		window.Invalidate()
	}
	if popover != nil {
		popover.Invalidate()
	}
	if tray != nil {
		today := application.statistics.Snapshot().Days[time.Now().Format("2006-01-02")]
		title := ""
		if application.showTitle.Load() {
			title = trayTitle(today.OutputTotal())
		}
		tray.SetTitle(title)
		tray.SetToolTip(fmt.Sprintf("今日产出 %d 字词 · 中文 %d · 英文 %d · 击键 %d", today.OutputTotal(), today.ZhTotal(), today.EnWordsTotal(), today.Keystrokes))
	}
}

func (application *runtimeApp) ready() {
	var err error
	application.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), IconIsTemplate: true, ToolTip: "KeyPulse"})
	if err != nil {
		log.Fatal(err)
	}
	application.mu.Lock()
	application.window = mygo.NewWindow(mygo.WindowOptions{
		Title:       "KeyPulse",
		Width:       960,
		Height:      680,
		MinWidth:    840,
		MinHeight:   600,
		Hidden:      true,
		Content:     ui.View(application.dashboard.View),
		SkipTaskbar: true,
	})
	window := application.window
	application.mu.Unlock()
	window.OnClose(func(event *mygo.CloseEvent) {
		if application.quitting {
			return
		}
		event.PreventDefault()
		window.Hide()
	})
	window.OnShow(func() { application.refresh(true) })
	application.tray.OnClick(application.togglePopover)
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开面板", Click: func(*mygo.MenuItem, *mygo.Window) {
			application.showDashboard()
		}},
		{Label: "暂停/恢复统计", Click: func(*mygo.MenuItem, *mygo.Window) {
			application.dashboard.SetPaused(!application.dashboard.IsPaused())
			application.refresh(true)
		}},
		{Label: "立即同步 Voxt", Click: func(*mygo.MenuItem, *mygo.Window) {
			_, _ = application.syncVoxt()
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
	go application.pollVoxt()
}

func (application *runtimeApp) showDashboard() {
	application.closePopover()
	application.mu.RLock()
	window := application.window
	application.mu.RUnlock()
	if window != nil {
		window.Show()
		window.Focus()
		application.refresh(true)
	}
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
		Paused:          func() bool { return application.dashboard.IsPaused() },
		OnPause: func() {
			application.dashboard.SetPaused(!application.dashboard.IsPaused())
			application.refresh(true)
		},
		OnSync:    application.syncMessage,
		OnQuit:    mygo.App.Quit,
		ShowTitle: application.showTitle.Load,
		SetShowTitle: func(value bool) {
			application.showTitle.Store(value)
			application.refresh(true)
		},
	}
	popover = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      application.tray,
		Placement: mygo.PlacementBottom,
		Gap:       4,
		Width:     360,
		Height:    430,
		Focusable: true,
		Shadow:    true,
		Popover:   true,
		Content:   ui.View(view.View),
	})
	application.mu.Lock()
	application.popover = popover
	application.popoverClosing = false
	application.mu.Unlock()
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

func (application *runtimeApp) pollVoxt() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			syncer := voxt.New("")
			signature := syncer.Signature()
			application.mu.RLock()
			lastSignature := application.voxtSignature
			lastSync := application.lastVoxtSync
			application.mu.RUnlock()
			if !signature.Equal(lastSignature) || time.Since(lastSync) >= 30*time.Second {
				_, _ = application.syncVoxt()
			}
		case <-application.stopPoll:
			return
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
