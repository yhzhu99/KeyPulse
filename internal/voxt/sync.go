package voxt

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yhzhu99/KeyPulse/internal/store"
)

var knownBundleNames = map[string]string{
	"com.microsoft.edgemac":       "Microsoft Edge",
	"com.tencent.xinwechat":       "WeChat",
	"dev.zed.zed":                 "Zed",
	"abnerworks.typora":           "Typora",
	"com.apple.mobilesms":         "Messages",
	"com.apple.systempreferences": "System Settings",
	"com.apple.finder":            "Finder",
	"com.apple.safari":            "Safari",
	"com.apple.terminal":          "Terminal",
	"com.google.chrome":           "Google Chrome",
	"com.openai.chat":             "ChatGPT",
}

func normalizeAppName(appName, appBundle string) string {
	name := strings.TrimSpace(appName)
	if name != "" && name != "未知应用" && name != "未命名应用" {
		return name
	}
	bundle := strings.TrimSpace(appBundle)
	if bundle != "" {
		if mapped, ok := knownBundleNames[strings.ToLower(bundle)]; ok {
			return mapped
		}
		if idx := strings.LastIndex(bundle, "."); idx >= 0 && idx+1 < len(bundle) {
			segment := strings.TrimSpace(bundle[idx+1:])
			if segment != "" {
				return segment
			}
		}
		return bundle
	}
	return store.AppSourceVoxt
}

type Syncer struct {
	Path string
}

type Result struct {
	Rows       int
	Added      int
	Characters int
	AudioMS    int64
}

func DefaultPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "VoxtNew", "voxtnew.db")
}

func New(path string) *Syncer {
	if path == "" {
		path = DefaultPath()
	}
	return &Syncer{Path: path}
}

func (syncer *Syncer) Sync(ctx context.Context, destination *store.Store) (Result, error) {
	if _, err := os.Stat(syncer.Path); err != nil {
		return Result{}, err
	}
	return syncSQLite(ctx, syncer.Path, destination)
}

func (syncer *Syncer) String() string {
	return fmt.Sprintf("VoxtNew: %s", syncer.Path)
}
