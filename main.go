// Command darner-dina is an unofficial external launcher for Darner.
//
// M0 spike: one MyGo native-UI window that proves the toolkit works on
// Windows without a webview.
package main

import (
	"log"

	"github.com/cycocyco/darner-dina/internal/ui"
	"github.com/egoist/mygo"
)

func main() {
	mygo.App.SetName("darner-dina")
	ui.RegisterFonts()

	var win *mygo.Window
	app := ui.NewApp(nil)

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(ui.WindowOptions(app))
		app.SetWindow(win)
		app.WatchProcesses()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
