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
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/toolbox/v2/xos"
	"github.com/richardwilkes/unison"
)

// setCompact switches between the library page and the wide workspace layout.
func (s *workspaceShell) setCompact(compact bool) {
	if s.compact == compact {
		return
	}
	s.compact = compact
	s.refreshShortcutHints()
	if s.overlay != nil {
		s.overlay.pinnedChanged()
	}
	s.MarkForLayoutAndRedraw()
}

// SetAndroidWorkspaceWidth selects the compact workspace when there is too little space for side-by-side panes.
func SetAndroidWorkspaceWidth(width float32) {
	Workspace.Shell.setCompact(width < 900)
}

// SaveAndroidWorkspace records saved documents and preferences on the workspace thread before Android backgrounds it.
func SaveAndroidWorkspace() error {
	settings := gurps.GlobalSettings()
	if Workspace.Window != nil && Workspace.Window.IsValid() {
		settings.TopDockState = nil
		settings.DocDockState = unison.NewDockState(Workspace.DocumentDock.Dock, func(d unison.Dockable) string {
			if file, ok := d.(FileBackedDockable); ok && xos.FileExists(file.BackingFilePath()) {
				return collectDockKeys(d)
			}
			return ""
		})
		settings.FocusedDockKey = focusedDockKey()
	}
	return settings.Save()
}
