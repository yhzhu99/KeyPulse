package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/collector"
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
	application := &runtimeApp{
		statistics: statistics,
		lock:       lock,
		stopPoll:   make(chan struct{}),
	}
	application.dashboard = uiapp.New(statistics)
	application.dashboard.OpenPermissions = collector.OpenPermissions
	application.dashboard.OnSync = application.syncMessage
	sink := eventSink{
		statistics: application.statistics,
		dashboard:  application.dashboard,
		refresh:    func() { application.refresh(false) },
	}
	application.collector = collector.New(sink)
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
	if sink.dashboard.Paused || sink.dashboard.IsPaused() || event.Secure {
		return
	}
	_ = sink.statistics.AddKeyboard(time.Now(), event.App, event.Estimated+collector.Estimate(event))
	if sink.refresh != nil {
		sink.refresh()
	}
}

func (sink eventSink) Shortcut(event collector.ShortcutEvent) {
	if sink.dashboard.Paused || sink.dashboard.IsPaused() || event.Secure {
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
	application.mu.RUnlock()
	if window != nil {
		window.Invalidate()
	}
	if popover != nil {
		popover.Invalidate()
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
		OpenDashboard:   application.showDashboard,
		Paused:          func() bool { return application.dashboard.IsPaused() },
		OnPause: func() {
			application.dashboard.SetPaused(!application.dashboard.IsPaused())
			application.refresh(true)
		},
		OnSync: application.syncMessage,
		OnQuit: mygo.App.Quit,
	}
	popover = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      application.tray,
		Placement: mygo.PlacementBottom,
		Gap:       4,
		Width:     340,
		Height:    390,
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

func trayIcon() []byte {
	canvas := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{A: 255}
	draw.Draw(canvas, image.Rect(5, 4, 27, 7), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(5, 25, 27, 28), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(5, 7, 8, 25), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(24, 7, 27, 25), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	for x := 10; x < 23; x++ {
		y := 16 + int(4*float64(x-10)/13)
		draw.Draw(canvas, image.Rect(x, y, x+2, y+2), &image.Uniform{C: ink}, image.Point{}, draw.Src)
	}
	var output bytes.Buffer
	_ = png.Encode(&output, canvas)
	return output.Bytes()
}
