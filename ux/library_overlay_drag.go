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
	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/drag"
	"github.com/richardwilkes/unison/enums/mod"
	"github.com/richardwilkes/unison/enums/paintstyle"
)

// libraryEntryDrag is what is dragged from the pinned library's results: an item of a library list file.
type libraryEntryDrag struct {
	overlay *libraryOverlay
	result  *overlayResult
	doc     overlayDocument
}

// installResultDrag lets an item that can be added to a sheet be dragged from the results while the library is pinned
// beside the documents, where a sheet can be seen to drop it on.
func (o *libraryOverlay) installResultDrag() {
	orig := o.results.MouseDragCallback
	o.results.MouseDragCallback = func(where geom.Point, button int, mods mod.Modifiers) bool {
		if button == unison.ButtonLeft && panelDragData == nil && o.shell.pinned() && o.results.IsDragGesture(where) {
			if result := o.selected(); result != nil && !result.isFile() {
				if doc, err := o.document(result); err == nil && doc.canAdd(result.id) {
					o.startResultDrag(&libraryEntryDrag{overlay: o, result: result, doc: doc}, where)
					return true
				}
			}
		}
		return orig(where, button, mods)
	}
}

func (o *libraryOverlay) startResultDrag(entry *libraryEntryDrag, where geom.Point) {
	label := unison.NewLabel()
	label.SetTitle(entry.result.name)
	label.SetBorder(unison.NewEmptyBorder(unison.StdInsets()))
	_, size, _ := label.Sizes(geom.Size{})
	label.SetFrameRect(geom.Rect{Size: size})
	startPanelDrag(o.results.AsPanel(), libraryEntryDragKey, entry, size,
		geom.NewPoint(where.X-size.Width/2, where.Y-size.Height/2), func(gc *unison.Canvas, rect geom.Rect) {
			gc.DrawRect(rect, unison.ThemeBelowSurface.Paint(gc, rect, paintstyle.Fill))
			label.Draw(gc, rect)
		}, nil)
}

// installLibraryEntryDrop makes the panel of a character sheet or template take items dragged from the library,
// adding them as Add to sheet does, while leaving every other drag to the callbacks the panel already had.
func installLibraryEntryDrop(panel *unison.Panel, d FileBackedDockable) {
	canAccept := panel.CanAcceptDropCallback
	entered := panel.DragEnteredCallback
	updated := panel.DragUpdatedCallback
	exited := panel.DragExitedCallback
	dropped := panel.DropCallback
	drawOver := panel.DrawOverCallback
	hovering := false
	entryFor := func(di drag.Info) *libraryEntryDrag {
		if !di.HasDataType(libraryEntryDragKey.UTI) {
			return nil
		}
		entry, ok := panelDragData.(*libraryEntryDrag)
		if !ok {
			return nil
		}
		switch d.(type) {
		case *Sheet, *Template:
			return entry
		default:
			return nil
		}
	}
	setHovering := func(on bool) {
		if hovering != on {
			hovering = on
			flushDragFeedback(panel)
		}
	}
	over := func(fallback func(drag.Info, geom.Point, mod.Modifiers) drag.Op) func(drag.Info, geom.Point,
		mod.Modifiers) drag.Op {
		return func(di drag.Info, where geom.Point, mods mod.Modifiers) drag.Op {
			if entryFor(di) != nil {
				setHovering(true)
				return drag.Copy & di.SourceDragOpMask()
			}
			setHovering(false)
			if fallback == nil {
				return drag.None
			}
			return fallback(di, where, mods)
		}
	}
	panel.CanAcceptDropCallback = func(di drag.Info) bool {
		return entryFor(di) != nil || canAccept == nil || canAccept(di)
	}
	panel.DragEnteredCallback = over(entered)
	panel.DragUpdatedCallback = over(updated)
	panel.DragExitedCallback = func() {
		setHovering(false)
		if exited != nil {
			exited()
		}
	}
	panel.DropCallback = func(di drag.Info, where geom.Point, mods mod.Modifiers) bool {
		if entry := entryFor(di); entry != nil {
			setHovering(false)
			// Deferred, since adding may ask the user questions, which can't be done while the drop is being delivered.
			unison.InvokeTask(func() { entry.overlay.addItemTo(entry.result, entry.doc, d) })
			return true
		}
		return dropped != nil && dropped(di, where, mods)
	}
	panel.DrawOverCallback = func(gc *unison.Canvas, rect geom.Rect) {
		if drawOver != nil {
			drawOver(gc, rect)
		}
		if hovering {
			r := panel.ContentRect(true)
			paint := unison.ThemeWarning.Paint(gc, r, paintstyle.Fill)
			paint.SetColorFilter(unison.Alpha30Filter())
			gc.DrawRect(r, paint)
		}
	}
}
