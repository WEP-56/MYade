package app

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestSettingsAboutReleasePage(t *testing.T) {
	// Plain go test carries no release metadata. When linked like a real
	// MyGo package, verify that version rather than overriding it.
	raw, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct{ Version string }
	if json.Unmarshal(raw, &cfg) != nil || cfg.Version == "" {
		t.Fatal("missing shared version")
	}
	if mygo.App.Version() == "" {
		if desktopVersionLabel() != "开发版" {
			t.Fatal("unpackaged run should not claim a release version")
		}
		mygo.App.SetVersion(cfg.Version)
		defer mygo.App.SetVersion("")
	}
	v := newLiveTestUI(t, t.TempDir())
	defer v.Close()
	v.Resize(960, 600)
	click := func(label string) {
		t.Helper()
		v.click(t, label)
		v.Advance(300 * time.Millisecond)
	}
	click("打开设置")
	click("关于")
	if !v.HasText("当前版本 · v"+cfg.Version) || v.HasText("MYade · 前端预览") || len(v.OpenedURLs()) != 0 {
		t.Fatal("unexpected About page", v.Texts(), v.OpenedURLs())
	}
	v.capture(t, "settings-about")
	click("检查更新")
	if !slices.Equal(v.OpenedURLs(), []string{"https://github.com/WEP-56/MYade/releases"}) || v.app.workspaceOpen.Peek() {
		t.Fatal("expected exactly one external release link", v.OpenedURLs())
	}
	click("外观")
	click("关于")
	click("关闭设置")
	if len(v.OpenedURLs()) != 1 || v.app.settingsOpen.Peek() {
		t.Fatal("settings navigation triggered an update check")
	}
}
