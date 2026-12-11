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
	"path/filepath"
	"slices"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/toolbox/v2/i18n"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/drag"
	"github.com/richardwilkes/unison/enums/align"
	"github.com/richardwilkes/unison/enums/mod"
	"github.com/richardwilkes/unison/enums/paintstyle"
)

var workspaceStartMutedInk = unison.ThemeSurface.Derive(func(surface unison.ThemeColor) unison.ThemeColor {
	on := unison.DeriveOn(surface)
	return unison.ThemeColor{Light: on.Light.Blend(surface.Light, 0.35), Dark: on.Dark.Blend(surface.Dark, 0.35)}
})

type workspaceStart struct {
	unison.Panel
	shortcuts []*unison.Label
	recents   *unison.Panel
	paths     []string
}

func newWorkspaceStart(shell *workspaceShell) *workspaceStart {
	p := &workspaceStart{recents: unison.NewPanel()}
	p.Self = p
	p.SetLayout(&unison.FlexLayout{Columns: 1, VSpacing: 12})

	title := unison.NewLabel()
	title.HAlign = align.Middle
	title.OnBackgroundInk = workspaceStartMutedInk
	title.Font = unison.DeriveMarkdownHeadingFont(title.Font, 1).Font()
	title.SetTitle(i18n.Text("GURPS Character Sheet"))
	title.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.AddChild(title)

	actions := unison.NewPanel()
	actions.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 24, VSpacing: 4})
	actions.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	for i, action := range workspaceStartActions() {
		name := action.Title
		switch i {
		case 1:
			name = i18n.Text("Open File…")
		case 2:
			name = i18n.Text("Open Library")
		}
		button := workspaceActionButton(name, action)
		button.HideBase = true
		button.HAlign = align.Start
		button.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
		actions.AddChild(button)
		hint := unison.NewLabel()
		hint.OnBackgroundInk = workspaceStartMutedInk
		hint.SetLayoutData(&unison.FlexLayoutData{HAlign: align.End, VAlign: align.Middle})
		p.shortcuts = append(p.shortcuts, hint)
		actions.AddChild(hint)
	}
	p.AddChild(actions)
	p.refreshShortcuts()

	p.recents.SetLayout(&unison.FlexLayout{Columns: 1, VSpacing: 3})
	p.recents.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.recents.Hidden = true
	p.AddChild(p.recents)

	zone := unison.NewLabel()
	zone.SetTitle(i18n.Text("Drop character sheets or library files here"))
	zone.OnBackgroundInk = workspaceStartMutedInk
	zone.HAlign = align.Middle
	zone.SetBorder(unison.NewEmptyBorder(geom.NewSymmetricInsets(12, 16)))
	zone.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	zone.DrawOverCallback = func(gc *unison.Canvas, _ geom.Rect) {
		r := zone.ContentRect(true).Inset(geom.NewUniformInsets(1))
		ink := unison.ThemeSurfaceEdge
		if shell.fileDragOver {
			ink = unison.ThemeDeepFocus
		}
		paint := ink.Paint(gc, r, paintstyle.Stroke)
		paint.SetStrokeWidth(1)
		paint.SetPathEffect(unison.DashEffect())
		gc.DrawRoundedRect(r, geom.NewSize(8, 8), paint)
	}
	p.AddChild(zone)
	return p
}

func workspaceStartActions() [3]*unison.Action {
	return [3]*unison.Action{newCharacterSheetAction, openAction, libraryOverlayAction}
}

func workspaceActionButton(title string, action *unison.Action) *unison.Button {
	button := unison.NewButton()
	button.SetTitle(title)
	button.ClickCallback = func() { action.Execute(button) }
	return button
}

func (p *workspaceStart) refreshShortcuts() {
	for i, action := range workspaceStartActions() {
		p.shortcuts[i].SetTitle(action.KeyBinding.String())
	}
	p.MarkForLayoutRecursivelyUpward()
	p.MarkForRedraw()
}

func recordWorkspaceRecentFile(path string) {
	gurps.GlobalSettings().AddRecentFile(path)
	if Workspace.Shell != nil && !Workspace.Shell.start.Hidden {
		Workspace.DocumentDock.MarkForLayoutAndRedraw()
	}
}

func (p *workspaceStart) refreshRecents() {
	paths := gurps.GlobalSettings().ListRecentFiles()
	paths = paths[:min(5, len(paths))]
	if slices.Equal(p.paths, paths) {
		return
	}
	p.paths = paths
	p.recents.RemoveAllChildren()
	p.recents.Hidden = len(paths) == 0
	if p.recents.Hidden {
		return
	}
	heading := unison.NewLabel()
	heading.SetTitle(i18n.Text("Recent Files"))
	heading.OnBackgroundInk = workspaceStartMutedInk
	p.recents.AddChild(heading)
	for i, path := range paths {
		title := filepath.Base(path)
		button := workspaceActionButton(title, createOpenRecentFileAction(i, path, title))
		button.HideBase = true
		button.HAlign = align.Start
		button.Tooltip = newWrappedTooltip(path)
		button.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
		p.recents.AddChild(button)
	}
}

// workspaceStartLayout follows the dock's own layout cycle, including tabs closed or moved by Unison.
type workspaceStartLayout struct {
	unison.Layout
	start *workspaceStart
}

// PerformLayout implements unison.Layout.
func (l *workspaceStartLayout) PerformLayout(target *unison.Panel) {
	l.Layout.PerformLayout(target)
	l.start.Hidden = DefaultDockContainer() != nil
	if l.start.Hidden {
		return
	}
	l.start.refreshRecents()
	bounds := target.ContentRect(false)
	_, size, _ := l.start.Sizes(geom.Size{})
	size.Width = min(max(size.Width, 332), bounds.Width)
	size.Height = min(size.Height, bounds.Height)
	l.start.SetFrameRect(geom.NewRect(bounds.X+(bounds.Width-size.Width)/2, bounds.Y+(bounds.Height-size.Height)/2,
		size.Width, size.Height).Align())
}

func (s *workspaceShell) installFileDrop() {
	s.CanAcceptDropCallback = func(info drag.Info) bool {
		return info.HasFilePaths() && info.SourceDragOpMask()&drag.Copy != 0
	}
	s.DragEnteredCallback = func(_ drag.Info, _ geom.Point, _ mod.Modifiers) drag.Op {
		s.fileDragOver = true
		s.MarkForRedraw()
		return drag.Copy
	}
	s.DragExitedCallback = func() {
		s.fileDragOver = false
		s.MarkForRedraw()
	}
	s.DropCallback = func(info drag.Info, _ geom.Point, _ mod.Modifiers) bool {
		s.DragExitedCallback()
		paths := info.FilePaths()
		if len(paths) == 0 {
			return false
		}
		unison.InvokeTask(func() { OpenFiles(paths) })
		return true
	}
	s.DrawOverCallback = func(gc *unison.Canvas, _ geom.Rect) {
		if s.fileDragOver && (s.start.Hidden || (s.overlay != nil && !s.pinned())) {
			r := s.column.RectTo(Workspace.DocumentDock.FrameRect(), s.AsPanel()).Inset(geom.NewUniformInsets(2))
			paint := unison.ThemeDeepMutedFocus.Paint(gc, r, paintstyle.Stroke)
			paint.SetStrokeWidth(2)
			gc.DrawRect(r, paint)
		}
	}
}
