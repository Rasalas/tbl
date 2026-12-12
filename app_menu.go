package main

import (
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	appEventMenuOpen   = "tbl:menu-open"
	appEventMenuSave   = "tbl:menu-save"
	appEventMenuSaveAs = "tbl:menu-save-as"
	appEventMenuReload = "tbl:menu-reload"
	appEventMenuPrefs  = "tbl:menu-preferences"
)

func (a *App) emitFrontendEvent(eventName string) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, eventName)
}

func (a *App) applicationMenu() *menu.Menu {
	root := menu.NewMenu()
	root.Append(menu.AppMenu())

	fileMenu := root.AddSubmenu("Datei")
	fileMenu.AddText("Öffnen…", keys.CmdOrCtrl("o"), func(_ *menu.CallbackData) {
		a.emitFrontendEvent(appEventMenuOpen)
	})
	fileMenu.AddText("Speichern", keys.CmdOrCtrl("s"), func(_ *menu.CallbackData) {
		a.emitFrontendEvent(appEventMenuSave)
	})
	fileMenu.AddText("Speichern unter…", keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), func(_ *menu.CallbackData) {
		a.emitFrontendEvent(appEventMenuSaveAs)
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("Neu laden", keys.CmdOrCtrl("r"), func(_ *menu.CallbackData) {
		a.emitFrontendEvent(appEventMenuReload)
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("Einstellungen…", keys.CmdOrCtrl(","), func(_ *menu.CallbackData) {
		a.emitFrontendEvent(appEventMenuPrefs)
	})

	root.Append(menu.EditMenu())
	root.Append(menu.WindowMenu())

	return root
}
