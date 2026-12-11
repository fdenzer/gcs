// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

package ux

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/ux/uxtest"
	"github.com/richardwilkes/toolbox/v2/check"
	"github.com/richardwilkes/toolbox/v2/uti"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/drag"
)

func TestWorkspaceStartActions(t *testing.T) {
	c := check.New(t)
	uxtest.SwapForTest(t, &gurps.GlobalSettings().OpenInWindow, nil)
	uxtest.SwapForTest(t, &gurps.GlobalSettings().LibraryPinned, false)
	screen, wnd := uxtest.StartHeadlessWorkspace(t, c)
	dir := t.TempDir()
	path := filepath.Join(dir, "from-disk"+gurps.SheetExt)
	c.NoError(gurps.NewEntity().Save(path))
	var start *workspaceStart
	var topOpen *unison.Button
	var actions []*unison.Button
	screen.Do(func() {
		settings := gurps.GlobalSettings()
		settings.SetLastDir(gurps.DefaultLastDirKey, dir)
		settings.RecentFiles = nil
		start = Workspace.Shell.start
		topOpen = Workspace.Shell.openButton
		for _, child := range start.Children()[1].Children() {
			if button, ok := child.Self.(*unison.Button); ok {
				actions = append(actions, button)
			}
		}
		c.False(start.Hidden)
		c.True(start.recents.Hidden)
		c.Equal(wnd, topOpen.Window())
		c.Equal(openAction.Title, topOpen.Text.String())
		for i, action := range workspaceStartActions() {
			c.Equal(action.KeyBinding.String(), start.shortcuts[i].Text.String())
		}
	})
	c.Equal(3, len(actions))
	if len(actions) != 3 {
		return
	}

	screen.Click(screen.PanelCenter(actions[2]))
	screen.Do(func() {
		c.True(Workspace.Shell.libraryOverlayOpen())
		Workspace.Shell.hideLibrary()
	})
	screen.Click(screen.PanelCenter(actions[0]))
	screen.Do(func() {
		d, ok := frontDocumentDockable().(*Sheet)
		c.True(ok)
		c.True(start.Hidden)
		if ok {
			c.True(AttemptCloseForDockable(d))
		}
	})
	screen.Sync()
	screen.Do(func() { c.False(start.Hidden) })

	for _, button := range []*unison.Button{actions[1], topOpen} {
		at := screen.PanelCenter(button)
		c.True(screen.Post(func() { screen.Click(at) }))
		screen.Sync()
		dialogWnd, dialog := modalDialog(t, screen, wnd)
		fileList, rowCount := openDialogFileList(t, screen, dialogWnd)
		c.Equal(1, rowCount)
		screen.Click(fileListRowPoint(screen, dialogWnd, fileList, 0))
		var confirm *unison.Button
		screen.Do(func() { confirm = dialog.Button(unison.ModalResponseOK) })
		screen.Click(screen.PanelCenter(confirm))
		screen.Sync()
		screen.Do(func() {
			d := LocateFileBackedDockable(path)
			c.NotNil(d)
			c.True(start.Hidden)
			if d != nil {
				c.True(AttemptCloseForDockable(d))
			}
		})
		screen.Sync()
		screen.Do(func() { c.False(start.Hidden) })
	}
}

func TestWorkspaceStartRecents(t *testing.T) {
	c := check.New(t)
	uxtest.SwapForTest(t, &gurps.GlobalSettings().OpenInWindow, nil)
	uxtest.SwapForTest(t, &gurps.GlobalSettings().LibraryPinned, false)
	screen, _ := uxtest.StartHeadlessWorkspace(t, c)
	dir := t.TempDir()
	paths := make([]string, 0, 6)
	for i := range 6 {
		path := filepath.Join(dir, fmt.Sprintf("recent-%d%s", i, gurps.SheetExt))
		c.NoError(gurps.NewEntity().Save(path))
		paths = append(paths, path)
	}
	var first *unison.Button
	screen.Do(func() {
		settings := gurps.GlobalSettings()
		settings.RecentFiles = paths
		Workspace.DocumentDock.MarkForLayoutAndRedraw()
		Workspace.DocumentDock.ValidateLayout()
		recent := Workspace.Shell.start.recents
		c.False(recent.Hidden)
		buttons := recent.Children()[1:]
		c.Equal(5, len(buttons))
		for i, button := range buttons {
			recentButton, ok := button.Self.(*unison.Button)
			if ok {
				c.Equal(filepath.Base(paths[i]), recentButton.Text.String())
			}
			c.True(ok)
			if i == 0 {
				first = recentButton
			}
		}
	})
	screen.Click(screen.PanelCenter(first))
	screen.Do(func() { c.NotNil(LocateFileBackedDockable(paths[0])) })
}

func TestWorkspaceAcceptsExternalFileDrops(t *testing.T) {
	c := check.New(t)
	uxtest.SwapForTest(t, &gurps.GlobalSettings().OpenInWindow, nil)
	uxtest.SwapForTest(t, &gurps.GlobalSettings().LibraryPinned, false)
	screen, _ := uxtest.StartHeadlessWorkspace(t, c)
	dir := t.TempDir()
	paths := make([]string, 0, 4)
	for i := range 4 {
		path := filepath.Join(dir, fmt.Sprintf("drop-%d%s", i, gurps.SheetExt))
		c.NoError(gurps.NewEntity().Save(path))
		paths = append(paths, path)
	}
	for i, path := range paths {
		var target unison.Paneler
		screen.Do(func() {
			shell := Workspace.Shell
			switch i {
			case 0:
				target = shell.openButton
			case 1:
				if sheet, ok := frontDocumentDockable().(*Sheet); ok {
					target, _ = uxtest.FirstPanelOfType[*PortraitPanel](sheet.AsPanel())
				}
			case 2, 3:
				shell.setPinned(i == 3)
				target = shell.showLibrary().search
			}
		})
		if target == nil {
			t.Fatalf("no file drop target for case %d", i)
		}
		at := screen.PanelCenter(target)
		external := screen.BeginExternalDrag(at, drag.Copy, drag.Data{Type: uti.FileURL, Data: []byte(path)})
		screen.Do(func() { c.True(Workspace.Shell.fileDragOver) })
		external.Drop()
		screen.Sync()
		screen.Do(func() {
			c.False(Workspace.Shell.fileDragOver)
			c.NotNil(LocateFileBackedDockable(path))
		})
	}
}
