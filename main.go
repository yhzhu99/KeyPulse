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
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yhzhu99/KeyPulse/internal/collector"
	"github.com/yhzhu99/KeyPulse/internal/store"
	"github.com/yhzhu99/KeyPulse/internal/uiapp"
	"github.com/yhzhu99/KeyPulse/internal/voxt"
)

type runtimeApp struct {
	statistics *store.Store
	dashboard  *uiapp.App
	collector  *collector.Collector
	window     *mygo.Window
	tray       *mygo.Tray
	lock       *os.File
	mu         sync.Mutex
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
	application := &runtimeApp{statistics: statistics, lock: lock}
	application.dashboard = uiapp.New(statistics)
	application.dashboard.OpenPermissions = collector.OpenPermissions
	sink := eventSink{statistics: statistics, dashboard: application.dashboard}
	application.collector = collector.New(sink)
	_ = application.collector.Start()
	application.syncVoxt()

	mygo.App.SetName("KeyPulse")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		application.collector.Stop()
		_ = application.statistics.Close()
	})
	mygo.App.WhenReady(application.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

type eventSink struct {
	statistics *store.Store
	dashboard  *uiapp.App
}

func (sink eventSink) PermissionRequired(required bool) {
	sink.dashboard.SetPermissionRequired(required)
}

func (sink eventSink) Keyboard(event collector.KeyEvent) {
	if sink.dashboard.Paused || sink.dashboard.IsPaused() || event.Secure {
		return
	}
	_ = sink.statistics.AddKeyboard(time.Now(), event.App, event.Estimated+collector.Estimate(event))
}

func (sink eventSink) Shortcut(event collector.ShortcutEvent) {
	if sink.dashboard.Paused || sink.dashboard.IsPaused() || event.Secure {
		return
	}
	if event.Secure {
		return
	}
	_ = sink.statistics.AddShortcut(time.Now(), event.App, collector.NormalizeShortcut(event))
}

func (application *runtimeApp) syncVoxt() {
	_, _ = voxt.New("").Sync(context.Background(), application.statistics)
}

func (application *runtimeApp) ready() {
	var err error
	application.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), IconIsTemplate: true, ToolTip: "KeyPulse"})
	if err != nil {
		log.Fatal(err)
	}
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
	application.window.OnClose(func(event *mygo.CloseEvent) {
		event.PreventDefault()
		application.window.Hide()
	})
	application.tray.OnClick(func() {
		if application.window.IsVisible() {
			application.window.Hide()
		} else {
			application.window.Show()
		}
	})
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开面板", Click: func(*mygo.MenuItem, *mygo.Window) { application.window.Show() }},
		{Label: "暂停/恢复统计", Click: func(*mygo.MenuItem, *mygo.Window) { application.dashboard.SetPaused(!application.dashboard.IsPaused()) }},
		{Label: "立即同步 Voxt", Click: func(*mygo.MenuItem, *mygo.Window) { application.syncVoxt() }},
		mygo.Separator(),
		{Label: "退出 KeyPulse", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	application.tray.OnRightClick(func() {
		application.tray.SetMenu(menu)
		application.tray.PopUpMenu()
		application.tray.SetMenu(nil)
	})
	go application.pollVoxt()
}

func (application *runtimeApp) pollVoxt() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		application.syncVoxt()
	}
}

func acquireLock() (*os.File, error) {
	home, _ := os.UserHomeDir()
	directory := filepath.Join(home, "Library", "Application Support", "KeyPulse")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(directory, "keypulse.lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("KeyPulse 已在运行: %w", err)
	}
	return file, nil
}

func releaseLock(file *os.File) {
	if file == nil {
		return
	}
	path := file.Name()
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
