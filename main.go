// Command darner-dina is an unofficial external launcher for Darner.
//
// M0 spike: one MyGo native-UI window that proves the toolkit works on
// Windows without a webview.
package main

import (
	"log"
	"time"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"github.com/cycocyco/darner-dina/internal/ui"
	"github.com/egoist/mygo"
)

func main() {
	// First-run UI language follows the system (Chinese -> zh-CN,
	// everything else English); a persisted choice overrides in reload.
	i18n.Set(i18n.SystemDefault())
	mygo.App.SetName("darner-dina")
	mygo.App.SetVersion(core.LauncherVersion)
	// Fetch signed update manifests and archives through the proxy core
	// detects (proxy env vars, then common local proxy ports). The long
	// client timeout covers the archive download; the manifest check that
	// starts an install has its own shorter context.
	mygo.Updater.SetSource(core.NewProxyUpdateSource(core.ProxyHTTPClient(30 * time.Minute)))
	// Single instance: a later launch forwards its command line to the first
	// instance (which shows itself) and exits without opening a window.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	ui.RegisterFonts()

	var win *mygo.Window
	app := ui.NewAppWithOptions(nil, ui.Options{UpdateEnabled: mygo.Updater.Enabled})
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		app.ShowWindow()
	})

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(ui.WindowOptions(app))
		app.SetWindow(win)
		app.WatchProcesses()
		app.StartSilentUpdateCheck()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
