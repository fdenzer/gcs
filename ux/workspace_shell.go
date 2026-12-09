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
	"github.com/richardwilkes/gcs/v5/ux/svg"
	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/toolbox/v2/i18n"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/align"
)

// pinnedLibraryWidth is the width of the library when it is pinned beside the documents.
const pinnedLibraryWidth = 460

// workspaceShell is the content of the workspace window: a slim bar with the Library button above the document row,
// and, while it is open, the library overlay over both or, when pinned, beside them. The Library Explorer stays a child
// of the shell, hidden, while it isn't shown in the overlay, since it keeps the libraries listed and watched only while
// it is in the window.
type workspaceShell struct {
	unison.Panel
	column        *unison.Panel
	libraryButton *unison.Button
	openButton    *unison.Button
	libraryHint   *unison.Label
	start         *workspaceStart
	fileDragOver  bool
	compact       bool
	overlay       *libraryOverlay
	idle          *libraryOverlay // The overlay last closed, kept so that it reopens as it was left
}

func newWorkspaceShell() *workspaceShell {
	s := &workspaceShell{column: unison.NewPanel()}
	s.Self = s
	s.SetLayout(&shellLayout{shell: s})
	s.column.SetLayout(&unison.FlexLayout{Columns: 1})

	bar := NewToolbar()
	s.libraryButton = unison.NewButton()
	s.libraryButton.SetTitle(i18n.Text("Library"))
	s.libraryButton.Drawable = &unison.DrawableSVG{
		SVG:  svg.Database,
		Size: geom.NewSize(unison.DefaultButtonTheme.Font.Baseline(), unison.DefaultButtonTheme.Font.Baseline()).Ceil(),
	}
	s.libraryButton.Tooltip = newWrappedTooltip(i18n.Text("Search the libraries, and add what you find to the sheet"))
	s.libraryButton.ClickCallback = s.toggleLibrary
	bar.AddChild(s.libraryButton)
	s.libraryHint = unison.NewLabel()
	s.libraryHint.OnBackgroundInk = unison.ThemeOnSurface
	s.openButton = workspaceActionButton(openAction.Title, openAction)
	bar.AddChild(s.openButton)
	bar.AddChild(s.libraryHint)
	finishFlowToolbarLayout(bar, nil)
	s.refreshShortcutHints()
	s.installFileDrop()
	s.column.AddChild(bar)

	Workspace.DocumentDock.SetLayoutData(&unison.FlexLayoutData{
		HAlign: align.Fill,
		VAlign: align.Fill,
		HGrab:  true,
		VGrab:  true,
	})
	dock := Workspace.DocumentDock.Dock
	s.start = newWorkspaceStart(s)
	dock.AddChild(s.start)
	dock.SetLayout(&workspaceStartLayout{Layout: dock.Layout(), start: s.start})
	s.column.AddChild(Workspace.DocumentDock.Dock)
	s.AddChild(s.column)

	Workspace.Navigator.Hidden = true
	s.AddChild(Workspace.Navigator)
	return s
}

func (s *workspaceShell) refreshShortcutHints() {
	hint := ""
	if key := libraryOverlayAction.KeyBinding.String(); key != "" {
		hint = i18n.Text("%s opens the library", key)
	}
	s.libraryHint.SetTitle(hint)
	s.libraryHint.Hidden = s.compact || hint == ""
	s.libraryHint.MarkForLayoutRecursivelyUpward()
	if s.start != nil {
		s.start.refreshShortcuts()
	}
}

// libraryOverlayOpen returns true while the library overlay is showing.
func (s *workspaceShell) libraryOverlayOpen() bool {
	return s.overlay != nil
}

// toggleLibrary opens the library overlay, or closes it when it is open.
func (s *workspaceShell) toggleLibrary() {
	if s.overlay != nil {
		s.hideLibrary()
	} else {
		s.showLibrary()
	}
}

// libraryShortcut is what the library's key does: opens the library, focuses its search when it is pinned and the
// focus is elsewhere, and otherwise closes it.
func (s *workspaceShell) libraryShortcut() {
	if s.overlay != nil && s.pinned() && !s.overlay.hasFocus() {
		s.overlay.focusSearch()
		return
	}
	s.toggleLibrary()
}

// pinned returns true if the library shows beside the documents rather than over them.
func (s *workspaceShell) pinned() bool {
	return !s.compact && gurps.GlobalSettings().LibraryPinned
}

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

// setPinned docks the library beside the documents, or puts it back over them, remembering the choice for the next
// launch. The overlay is the same panel either way, so its query, filters, selection and scrolling are kept.
func (s *workspaceShell) setPinned(pinned bool) {
	gurps.GlobalSettings().LibraryPinned = pinned
	if s.overlay != nil {
		s.overlay.pinnedChanged()
		s.MarkForLayoutAndRedraw()
		s.ValidateLayout()
		s.overlay.focusSearch()
	}
}

// showLibrary opens the library overlay over the documents, or beside them when pinned, with the focus in its search
// field.
func (s *workspaceShell) showLibrary() *libraryOverlay {
	return s.openLibrary(true)
}

// openLibrary opens the library, giving its search field the focus when asked to.
func (s *workspaceShell) openLibrary(focus bool) *libraryOverlay {
	if s.overlay != nil {
		if focus {
			s.overlay.focusSearch()
		}
		return s.overlay
	}
	prior := Workspace.Window.Focus()
	if s.idle != nil {
		s.overlay, s.idle = s.idle, nil
		s.overlay.prior = prior
	} else {
		s.overlay = newLibraryOverlay(s, prior)
	}
	s.AddChildAtIndex(s.overlay, 0) // The first child is the topmost, for drawing and for the mouse
	s.overlay.pinnedChanged()
	s.MarkForLayoutAndRedraw()
	s.ValidateLayout()
	s.overlay.opened(focus)
	return s.overlay
}

// hideLibrary closes the library overlay and hands the focus back to where it was.
func (s *workspaceShell) hideLibrary() {
	o := s.overlay
	if o == nil {
		return
	}
	s.overlay = nil
	s.idle = o
	o.closing()
	o.RemoveFromParent()
	s.MarkForLayoutAndRedraw()
	if o.prior != nil && o.prior.Window() == Workspace.Window && !o.prior.Hidden {
		o.prior.RequestFocus()
	} else {
		s.focusDocuments()
	}
}

// makeRoomForDocuments closes the library overlay, unless it is pinned beside the documents, so that the document
// about to be brought forward can be seen.
func (s *workspaceShell) makeRoomForDocuments() {
	if !s.pinned() {
		s.hideLibrary()
	}
}

// parkNavigator hands the Library Explorer back to the shell, where it stays hidden.
func (s *workspaceShell) parkNavigator() {
	n := Workspace.Navigator
	if n.Parent() == s.AsPanel() {
		return
	}
	n.RemoveFromParent()
	n.Hidden = true
	s.AddChild(n)
}

// focusDocuments gives the focus to the front document, or to the Library button when there is none.
func (s *workspaceShell) focusDocuments() {
	if d := frontDocumentDockable(); d != nil {
		ActivateDockable(d)
		focusDockableContent(d)
		if unison.DockableHasFocus(d) {
			return
		}
	}
	s.libraryButton.RequestFocus()
}

// shellLayout lays every child of the shell out over the whole of it, the overlay above the rest, except for the
// parked Library Explorer, which has no room, and the pinned library, which takes a strip along the right edge from
// the documents.
type shellLayout struct {
	shell *workspaceShell
}

// LayoutSizes implements unison.Layout.
func (l *shellLayout) LayoutSizes(_ *unison.Panel, hint geom.Size) (minSize, prefSize, maxSize geom.Size) {
	return l.shell.column.Sizes(hint)
}

// PerformLayout implements unison.Layout.
func (l *shellLayout) PerformLayout(target *unison.Panel) {
	bounds := target.ContentRect(false)
	docs := bounds
	if o := l.shell.overlay; o != nil && l.shell.pinned() {
		width := min(float32(pinnedLibraryWidth), max(bounds.Width/2, bounds.Width-pinnedLibraryWidth))
		docs.Width -= width
		o.SetFrameRect(geom.NewRect(docs.Right(), bounds.Y, width, bounds.Height))
	}
	for _, child := range target.Children() {
		switch {
		case child.Hidden:
			child.SetFrameRect(geom.Rect{Point: bounds.Point})
		case l.shell.overlay != nil && child.Is(l.shell.overlay.AsPanel()):
			if !l.shell.pinned() {
				child.SetFrameRect(bounds)
			}
		default:
			child.SetFrameRect(docs)
		}
	}
}
