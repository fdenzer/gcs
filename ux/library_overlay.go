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
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/toolbox/v2/i18n"
	"github.com/richardwilkes/toolbox/v2/xstrings"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/align"
	"github.com/richardwilkes/unison/enums/behavior"
	"github.com/richardwilkes/unison/enums/mod"
	"github.com/richardwilkes/unison/enums/paintstyle"
)

// overlayKindChoice is an entry of the overlay's Kind popup.
type overlayKindChoice struct {
	key   string
	title string
}

// String implements fmt.Stringer.
func (c overlayKindChoice) String() string { return c.title }

// overlaySourceChoice is an entry of the overlay's Source popup: all sources, a library, a folder of one, or a saved
// source set.
type overlaySourceChoice struct {
	title string
	set   *gurps.LibrarySourceSet // nil for all sources
}

// String implements fmt.Stringer.
func (c *overlaySourceChoice) String() string { return c.title }

// overlayCachedDocument is a library list file the overlay read to describe or act on one of its items.
type overlayCachedDocument struct {
	doc     overlayDocument
	modTime time.Time
	size    int64
}

// libraryOverlay is the library, shown over the document row: a search over the files of the libraries and the items
// within them that can be narrowed by kind and source, or, instead, the Library Explorer's tree. It is the scrim that
// dims the workspace behind the card holding everything, so that a click outside the card dismisses it. Pinned, it is
// instead a strip beside the documents, with no scrim, from which items can be dragged onto a sheet.
type libraryOverlay struct {
	unison.Panel
	shell           *workspaceShell
	prior           *unison.Panel // Where the focus was when the overlay opened
	card            *unison.Panel
	controls        *unison.Panel
	searchData      *unison.FlexLayoutData
	pinButton       *unison.Button
	header          *unison.Panel
	documentsButton *unison.Button
	searchTabs      *unison.Panel
	showingDetails  bool
	closeButton     *unison.Button
	body            *unison.Panel
	searchBody      *unison.Panel
	treeBody        *unison.Panel
	search          *unison.Field
	kindPopup       *unison.PopupMenu[overlayKindChoice]
	sourcePopup     *unison.PopupMenu[*overlaySourceChoice]
	searchButton    *unison.Button
	treeButton      *unison.Button
	results         *unison.List[*overlayResult]
	resultScroll    *unison.ScrollPanel
	details         *overlayDetailsPane
	status          *unison.Label
	message         string
	note            *unison.Label
	index           *overlayIndex
	documents       map[string]*overlayCachedDocument
	matches         []*overlayResult
	total           int
	generation      int
	indexing        bool
	treeMode        bool
	listingSeen     bool
}

// libraryOverlay is the overlay that is showing, or nil.
func currentLibraryOverlay() *libraryOverlay {
	if Workspace.Shell == nil {
		return nil
	}
	return Workspace.Shell.overlay
}

// ShowLibraryOverlay opens the library overlay, or closes it when it is open. When pinned and open without the focus,
// it focuses its search field instead.
func ShowLibraryOverlay() {
	Workspace.Shell.libraryShortcut()
}

func newLibraryOverlay(shell *workspaceShell, prior *unison.Panel) *libraryOverlay {
	o := &libraryOverlay{
		shell:     shell,
		prior:     prior,
		documents: make(map[string]*overlayCachedDocument),
		index:     &overlayIndex{items: make(map[string]*overlayIndexedFile)},
	}
	o.Self = o
	o.SetLayout(&overlayLayout{overlay: o})
	o.DrawCallback = func(canvas *unison.Canvas, rect geom.Rect) {
		if !o.shell.pinned() {
			canvas.DrawRect(rect, unison.ARGB(0.45, 0, 0, 0).Paint(canvas, rect, paintstyle.Fill))
		}
	}
	o.MouseDownCallback = func(where geom.Point, _, _ int, _ mod.Modifiers) bool {
		if !o.shell.pinned() && !where.In(o.card.FrameRect()) {
			o.shell.hideLibrary()
		}
		return true
	}
	o.KeyDownCallback = func(keyCode unison.KeyCode, _ mod.Modifiers, _ bool) bool {
		if keyCode == unison.KeyEscape {
			if o.shell.pinned() {
				o.shell.focusDocuments()
			} else {
				o.shell.hideLibrary()
			}
			return true
		}
		return false
	}
	o.Accessibility.Name = i18n.Text("Library")

	o.card = unison.NewPanel()
	o.card.SetLayout(&unison.FlexLayout{
		Columns:  1,
		VSpacing: unison.StdVSpacing,
		HAlign:   align.Fill,
		VAlign:   align.Fill,
	})
	o.card.DrawCallback = func(canvas *unison.Canvas, rect geom.Rect) {
		canvas.DrawRect(rect, unison.ThemeSurface.Paint(canvas, rect, paintstyle.Fill))
	}
	// A press the card's contents don't use must not fall through to the scrim, which would dismiss the overlay.
	o.card.MouseDownCallback = func(geom.Point, int, int, mod.Modifiers) bool { return true }
	o.AddChild(o.card)

	o.header = o.createHeader()
	o.card.AddChild(o.header)
	o.createControls()
	o.card.AddChild(o.controls)
	o.createBody()
	o.card.AddChild(o.body)
	o.status = unison.NewLabel()
	o.status.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	o.status.Accessibility.Name = i18n.Text("Library search status")
	o.card.AddChild(o.status)
	return o
}

// createHeader returns the card's title row: the title, the mode switch and the close button.
func (o *libraryOverlay) createHeader() *unison.Panel {
	header := unison.NewPanel()
	header.SetLayout(&unison.FlexLayout{Columns: 6, HSpacing: unison.StdHSpacing})
	header.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	title := unison.NewLabel()
	title.SetTitle(i18n.Text("Library"))
	title.Font = unison.EmphasizedSystemFont
	title.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Middle, HGrab: true})
	header.AddChild(title)
	o.note = unison.NewLabel()
	o.note.SetLayoutData(&unison.FlexLayoutData{VAlign: align.Middle})
	header.AddChild(o.note)
	o.searchButton = unison.NewButton()
	o.searchButton.SetTitle(i18n.Text("Search"))
	o.searchButton.Tooltip = newWrappedTooltip(i18n.Text("Search the files and items of every library"))
	o.searchButton.ClickCallback = func() { o.setTreeMode(false) }
	header.AddChild(o.searchButton)
	o.treeButton = unison.NewButton()
	o.treeButton.SetTitle(i18n.Text("Source tree"))
	o.treeButton.Tooltip = newWrappedTooltip(i18n.Text("Browse the libraries by where their files are"))
	o.treeButton.ClickCallback = func() { o.setTreeMode(true) }
	header.AddChild(o.treeButton)
	o.pinButton = unison.NewButton()
	o.pinButton.ClickCallback = func() { o.shell.setPinned(!o.shell.pinned()) }
	header.AddChild(o.pinButton)
	o.documentsButton = unison.NewButton()
	o.documentsButton.SetTitle(i18n.Text("Documents"))
	o.documentsButton.ClickCallback = o.shell.hideLibrary
	o.closeButton = unison.NewSVGButton(unison.CircledXSVG)
	o.closeButton.Tooltip = newWrappedTooltip(i18n.Text("Close the library (Esc)"))
	o.closeButton.ClickCallback = o.shell.hideLibrary
	header.AddChild(o.closeButton)
	return header
}

// createControls builds the row holding the search field and the Kind and Source filters.
func (o *libraryOverlay) createControls() {
	o.controls = unison.NewPanel()
	o.controls.SetLayout(&unison.FlexLayout{Columns: 5, HSpacing: unison.StdHSpacing})
	o.controls.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	o.search = NewSearchField(i18n.Text("Search files and entries in every library…"),
		func(_, _ *unison.FieldState) { o.queryChanged() })
	o.searchData = &unison.FlexLayoutData{
		HAlign:  align.Fill,
		VAlign:  align.Middle,
		HGrab:   true,
		MinSize: geom.NewSize(200, 0),
	}
	o.search.SetLayoutData(o.searchData)
	defaultKeyDown := o.search.KeyDownCallback
	o.search.KeyDownCallback = func(keyCode unison.KeyCode, mods mod.Modifiers, repeat bool) bool {
		if mods == 0 {
			switch keyCode {
			case unison.KeyDown:
				o.moveSelection(1)
				return true
			case unison.KeyUp:
				o.moveSelection(-1)
				return true
			case unison.KeyReturn, unison.KeyNumPadEnter:
				o.performDefaultAction()
				return true
			}
		}
		return defaultKeyDown(keyCode, mods, repeat)
	}
	o.controls.AddChild(o.search)

	kindLabel := unison.NewLabel()
	kindLabel.SetTitle(i18n.Text("Kind"))
	o.controls.AddChild(kindLabel)
	o.kindPopup = unison.NewPopupMenu[overlayKindChoice]()
	o.kindPopup.AddItem(overlayKindChoice{key: overlayKindAll, title: i18n.Text("All kinds")})
	for _, kind := range overlayKinds() {
		o.kindPopup.AddItem(overlayKindChoice{key: kind.key, title: kind.title})
	}
	o.kindPopup.SelectIndex(0)
	o.kindPopup.Tooltip = newWrappedTooltip(i18n.Text("Show only this kind of file or item"))
	o.kindPopup.SelectionChangedCallback = func(_ *unison.PopupMenu[overlayKindChoice]) { o.queryChanged() }
	o.kindPopup.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, MinSize: geom.NewSize(60, 0)})
	o.controls.AddChild(o.kindPopup)

	sourceLabel := unison.NewLabel()
	sourceLabel.SetTitle(i18n.Text("Source"))
	o.controls.AddChild(sourceLabel)
	o.sourcePopup = unison.NewPopupMenu[*overlaySourceChoice]()
	o.sourcePopup.Tooltip = newWrappedTooltip(i18n.Text("Show only what is in this library, folder or source set"))
	o.sourcePopup.SelectionChangedCallback = func(_ *unison.PopupMenu[*overlaySourceChoice]) { o.queryChanged() }
	o.fillSourcePopup()
	o.sourcePopup.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, MinSize: geom.NewSize(60, 0)})
	o.controls.AddChild(o.sourcePopup)
}

// fillSourcePopup lists the sources the Source filter offers: every source, each library and each top-level folder of
// one, then the saved source sets. The source chosen before stays chosen when it is still on offer.
func (o *libraryOverlay) fillSourcePopup() {
	var chosen *overlaySourceChoice
	if current, ok := o.sourcePopup.Selected(); ok {
		chosen = current
	}
	o.sourcePopup.RemoveAllItems()
	all := &overlaySourceChoice{title: i18n.Text("All sources")}
	o.sourcePopup.AddItem(all)
	selected := all
	choose := func(choice *overlaySourceChoice) {
		o.sourcePopup.AddItem(choice)
		if chosen != nil && chosen.title == choice.title {
			selected = choice
		}
	}
	if listing := libraryFilterListing(); listing != nil {
		libs := gurps.GlobalSettings().Libraries
		o.sourcePopup.AddSeparator()
		for _, one := range listing.libraries {
			lib := one.library
			if libs.Lookup(lib.Key()) != lib {
				continue
			}
			title := lib.Data().Title
			choose(&overlaySourceChoice{
				title: title,
				set:   &gurps.LibrarySourceSet{Entries: []gurps.LibraryFile{{Library: lib.Key()}}},
			})
			for _, entry := range one.entries {
				if entry.isDir {
					choose(&overlaySourceChoice{
						title: title + " / " + path.Base(entry.path),
						set: &gurps.LibrarySourceSet{
							Entries: []gurps.LibraryFile{{Library: lib.Key(), Path: entry.path}},
						},
					})
				}
			}
		}
	}
	seen := make(map[string]bool)
	first := true
	for _, kind := range libraryFilterKinds() {
		for _, set := range gurps.GlobalSettings().LibrarySourceSetsFor(kind.key) {
			if seen[set.Name] {
				continue
			}
			seen[set.Name] = true
			if first {
				o.sourcePopup.AddSeparator()
				first = false
			}
			choose(&overlaySourceChoice{title: i18n.Text("Source set: %s", set.Name), set: set})
		}
	}
	callback := o.sourcePopup.SelectionChangedCallback
	o.sourcePopup.SelectionChangedCallback = nil // Choosing the same source again is no change by the user
	o.sourcePopup.Select(selected)
	o.sourcePopup.SelectionChangedCallback = callback
}

// createBody builds the area under the controls, which shows the results with the details of the selected one, or the
// Library Explorer in its place.
func (o *libraryOverlay) createBody() {
	o.body = unison.NewPanel()
	o.body.SetLayout(&unison.FlexLayout{Columns: 1, HAlign: align.Fill, VAlign: align.Fill})
	o.body.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})

	o.searchBody = unison.NewPanel()
	o.searchBody.SetLayout(&unison.FlexLayout{
		Columns:  2,
		HSpacing: unison.StdHSpacing * 2,
		HAlign:   align.Fill,
		VAlign:   align.Fill,
	})
	o.searchBody.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})

	o.results = unison.NewList[*overlayResult]()
	o.results.SetAllowMultipleSelection(false)
	o.results.Factory = &overlayCellFactory{height: unison.LabelFont.LineHeight()*2 + unison.StdVSpacing*3}
	o.results.NewSelectionCallback = o.selectionChanged
	o.results.DoubleClickCallback = o.performDefaultAction
	o.results.Accessibility.Name = i18n.Text("Library search results")
	o.installResultDrag()
	o.resultScroll = unison.NewScrollPanel()
	o.resultScroll.SetContent(o.results, behavior.Follow, behavior.Fill)
	o.resultScroll.SetLayoutData(&unison.FlexLayoutData{
		HAlign:   align.Fill,
		VAlign:   align.Fill,
		HGrab:    true,
		VGrab:    true,
		SizeHint: geom.NewSize(520, 300),
		MinSize:  geom.NewSize(260, 120),
	})
	o.searchBody.AddChild(o.resultScroll)

	o.details = newOverlayDetailsPane(o)
	o.searchBody.AddChild(o.details)
	o.searchTabs = NewToolbar()
	o.searchTabs.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	for _, tab := range []struct {
		title   string
		details bool
	}{
		{title: i18n.Text("Results")},
		{title: i18n.Text("Details"), details: true},
	} {
		button := unison.NewButton()
		button.SetTitle(tab.title)
		button.ClickCallback = func() {
			o.showingDetails = tab.details
			o.updateSearchTabs()
		}
		o.searchTabs.AddChild(button)
	}
	finishFlowToolbarLayout(o.searchTabs, nil)
	o.body.AddChild(o.searchBody)

	o.treeBody = unison.NewPanel()
	o.treeBody.SetLayout(&unison.FlexLayout{Columns: 1, HAlign: align.Fill, VAlign: align.Fill})
	o.treeBody.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
}

// opened is called once the overlay is in the window: it reads the libraries into the index and, when asked to,
// focuses the search field.
func (o *libraryOverlay) opened(focus bool) {
	if o.treeMode {
		n := Workspace.Navigator
		n.RemoveFromParent()
		n.Hidden = false
		o.treeBody.AddChild(n)
	}
	o.syncModeButtons()
	o.refreshIndex()
	o.runSearch()
	if focus {
		o.focusSearch()
	}
}

// pinnedChanged arranges the overlay for where it now is: a card over the documents, or a narrower strip beside them
// with the results above the details.
func (o *libraryOverlay) pinnedChanged() {
	pinned := o.shell.pinned()
	compact := o.shell.compact
	if compact && o.documentsButton.Parent() == nil {
		o.pinButton.RemoveFromParent()
		o.closeButton.RemoveFromParent()
		o.header.AddChildAtIndex(o.documentsButton, 0)
		finishFlowToolbarLayout(o.header, nil)
	} else if !compact && o.documentsButton.Parent() != nil {
		o.documentsButton.RemoveFromParent()
		o.header.AddChild(o.pinButton)
		o.header.AddChild(o.closeButton)
		o.header.SetLayout(&unison.FlexLayout{Columns: 6, HSpacing: unison.StdHSpacing})
		o.header.Children()[0].SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Middle, HGrab: true})
		o.note.SetLayoutData(&unison.FlexLayoutData{VAlign: align.Middle})
	}
	if data, ok := o.resultScroll.LayoutData().(*unison.FlexLayoutData); ok {
		data.MinSize = geom.NewSize(260, 120)
		if compact {
			data.MinSize = geom.Size{}
		}
	}
	o.updateSearchTabs()
	if pinned {
		o.pinButton.SetTitle(i18n.Text("Unpin"))
		o.pinButton.Tooltip = newWrappedTooltip(i18n.Text("Show the library over the documents again"))
		o.card.SetBorder(unison.NewCompoundBorder(
			unison.NewLineBorder(unison.ThemeSurfaceEdge, geom.Size{}, geom.Insets{Left: 1}, false),
			unison.NewEmptyBorder(geom.NewUniformInsets(unison.StdHSpacing)),
		))
	} else {
		o.pinButton.SetTitle(i18n.Text("Pin"))
		o.pinButton.Tooltip = newWrappedTooltip(i18n.Text(
			"Keep the library open beside the documents, where items can be dragged onto a sheet",
		))
		o.card.SetBorder(unison.NewCompoundBorder(
			unison.NewLineBorder(unison.ThemeSurfaceEdge, geom.Size{}, geom.NewUniformInsets(1), false),
			unison.NewEmptyBorder(geom.NewUniformInsets(unison.StdHSpacing*2)),
		))
	}
	// In narrow layouts, the search and results each get the full available width.
	if pinned || compact {
		o.searchData.HSpan = 4
		o.details.SetBorder(unison.NewLineBorder(unison.ThemeSurfaceEdge, geom.Size{}, geom.Insets{Top: 1}, false))
	} else {
		o.searchData.HSpan = 1
		o.details.SetBorder(unison.NewLineBorder(unison.ThemeSurfaceEdge, geom.Size{}, geom.Insets{Left: 1}, false))
	}
	if layout, ok := o.searchBody.Layout().(*unison.FlexLayout); ok {
		layout.Columns = 2
		layout.VSpacing = 0
		if pinned || compact {
			layout.Columns = 1
			layout.VSpacing = unison.StdVSpacing
		}
	}
	if layout, ok := o.controls.Layout().(*unison.FlexLayout); ok {
		layout.Columns = 5
		layout.VSpacing = 0
		if pinned || compact {
			layout.Columns = 4
			layout.VSpacing = unison.StdVSpacing
		}
	}
	if o.treeMode {
		o.status.SetTitle(o.treeStatus())
	} else {
		o.updateStatus("")
	}
	o.MarkForLayoutAndRedraw()
}

// updateSearchTabs shows one search pane at a time in the compact library.
func (o *libraryOverlay) updateSearchTabs() {
	compact := o.shell.compact
	if compact {
		if o.searchTabs.Parent() == nil {
			o.searchBody.AddChildAtIndex(o.searchTabs, 0)
		}
		active, inactive := o.resultScroll.AsPanel(), o.details.AsPanel()
		if o.showingDetails {
			active, inactive = inactive, active
		}
		inactive.RemoveFromParent()
		if active.Parent() == nil {
			o.searchBody.AddChild(active)
		}
		o.searchTabs.Children()[0].SetEnabled(o.showingDetails)
		o.searchTabs.Children()[1].SetEnabled(!o.showingDetails)
	} else if o.searchTabs.Parent() != nil {
		o.searchTabs.RemoveFromParent()
		if o.resultScroll.Parent() == nil {
			o.searchBody.AddChildAtIndex(o.resultScroll, 0)
		}
		if o.details.Parent() == nil {
			o.searchBody.AddChild(o.details)
		}
	}
	o.searchBody.MarkForLayoutAndRedraw()
}

// hasFocus returns true if the focus is within the overlay.
func (o *libraryOverlay) hasFocus() bool {
	for p := Workspace.Window.Focus(); p != nil; p = p.Parent() {
		if p.Is(o) {
			return true
		}
	}
	return false
}

// closing is called as the overlay is dismissed, to give the Library Explorer back.
func (o *libraryOverlay) closing() {
	o.generation++ // Discards an index build still in flight
	o.shell.parkNavigator()
}

// focusSearch gives the search field the focus, with its text selected so that typing replaces the last query.
func (o *libraryOverlay) focusSearch() {
	if o.treeMode {
		Workspace.Navigator.InitialFocus()
		return
	}
	o.search.RequestFocus()
	o.search.SelectAll()
}

// setTreeMode switches between the search and the Library Explorer's tree.
func (o *libraryOverlay) setTreeMode(tree bool) {
	if o.treeMode == tree {
		return
	}
	o.treeMode = tree
	n := Workspace.Navigator
	o.controls.Hidden = tree
	o.body.RemoveAllChildren() // Only the one being shown is a child, since a hidden one would still be given room
	if tree {
		o.body.AddChild(o.treeBody)
		n.RemoveFromParent()
		n.Hidden = false
		n.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
		o.treeBody.AddChild(n)
	} else {
		o.shell.parkNavigator()
		o.body.AddChild(o.searchBody)
	}
	o.syncModeButtons()
	o.card.MarkForLayoutAndRedraw()
	o.card.ValidateLayout()
	o.focusSearch()
}

func (o *libraryOverlay) syncModeButtons() {
	o.searchButton.SetEnabled(o.treeMode)
	o.treeButton.SetEnabled(!o.treeMode)
	if o.treeMode {
		o.status.SetTitle(o.treeStatus())
	} else {
		o.updateStatus("")
	}
}

func (o *libraryOverlay) treeStatus() string {
	return i18n.Text("Double-click a file to open it as a tab.")
}

// refreshIndex lists the libraries' files and reads, in the background, the items within the list files among them,
// which is what a search is run over. It is called when the overlay opens and again when the libraries are listed anew.
func (o *libraryOverlay) refreshIndex() {
	listing := libraryFilterListing()
	if listing == nil {
		o.indexing = true
		o.updateStatus("")
		return
	}
	o.listingSeen = true
	o.generation++
	generation := o.generation
	o.index.files = listOverlayFiles(listing, gurps.GlobalSettings().Libraries)
	o.fillSourcePopup()
	files := o.index.files
	previous := o.index.items
	o.indexing = true
	gurps.SyncScriptExecTimeLimit()
	gurps.SyncGlobalSheetSettings()
	go func() {
		items := buildOverlayIndex(files, previous, func() bool { return false })
		unison.InvokeTask(func() {
			if o.generation != generation || o.shell.overlay != o {
				return
			}
			o.index.items = items
			o.indexing = false
			o.runSearch()
		})
	}()
	o.runSearch()
}

// librariesListed is told that the Library Explorer has listed the libraries anew.
func (o *libraryOverlay) librariesListed() {
	o.refreshIndex()
}

// queryChanged runs the search the user changed the query or a filter for, dropping the message of what was last done.
func (o *libraryOverlay) queryChanged() {
	if o.shell.compact && o.showingDetails {
		o.showingDetails = false
		o.updateSearchTabs()
	}
	o.message = ""
	o.runSearch()
}

// runSearch finds what the query and the filters ask for and lists it, keeping the selected result when it is still
// among them.
func (o *libraryOverlay) runSearch() {
	if o.results == nil || o.treeMode {
		return
	}
	var keep *overlayResult
	if i := o.results.Selection.FirstSet(); i >= 0 {
		keep = o.results.DataAtIndex(i)
	}
	kind, _ := o.kindPopup.Selected()
	var set *gurps.LibrarySourceSet
	if source, ok := o.sourcePopup.Selected(); ok && source != nil {
		set = source.set
	}
	o.matches, o.total = o.index.search(o.search.Text(), kind.key, set)
	o.results.Clear()
	o.results.Append(o.matches...)
	selected := -1
	for i, one := range o.matches {
		if keep != nil && one.file.fullPath == keep.file.fullPath && one.id == keep.id {
			selected = i
			break
		}
	}
	if selected == -1 && len(o.matches) > 0 {
		selected = 0
	}
	if selected >= 0 {
		o.results.Select(false, selected)
	}
	o.results.MarkForLayoutAndRedraw()
	o.resultScroll.MarkForLayoutAndRedraw()
	o.selectionChanged()
	o.updateStatus("")
}

// selectionChanged shows the selected result's details.
func (o *libraryOverlay) selectionChanged() {
	o.details.show(o.selected())
}

// selected returns the result that is selected, or nil.
func (o *libraryOverlay) selected() *overlayResult {
	if i := o.results.Selection.FirstSet(); i >= 0 {
		return o.results.DataAtIndex(i)
	}
	return nil
}

// moveSelection moves the selected result by the delta, staying within the results.
func (o *libraryOverlay) moveSelection(delta int) {
	count := o.results.Count()
	if count == 0 {
		return
	}
	i := o.results.Selection.FirstSet() + delta
	if o.results.Selection.FirstSet() < 0 {
		i = 0
	}
	i = max(0, min(count-1, i))
	o.results.Select(false, i)
	o.resultScroll.ScrollRectIntoView(o.results.RowRect(i))
	o.selectionChanged()
}

// updateStatus tells how many results there are, after the message when given one. The message is kept until the
// query or a filter is changed, so that the libraries being indexed again in the background does not drop it.
func (o *libraryOverlay) updateStatus(message string) {
	if message != "" {
		o.message = message
	}
	message = o.message
	var text string
	switch {
	case o.indexing && !o.listingSeen:
		text = i18n.Text("Reading the libraries…")
	case strings.TrimSpace(o.search.Text()) == "":
		text = i18n.Text("%d files. Type to search the files and entries of every library.", len(o.matches))
	case o.total > len(o.matches):
		text = i18n.Text("Showing the first %d of %d results", len(o.matches), o.total)
	case len(o.matches) == 1:
		text = i18n.Text("1 result")
	default:
		text = i18n.Text("%d results", len(o.matches))
	}
	if o.indexing && o.listingSeen {
		text += " · " + i18n.Text("indexing entries…")
	}
	if o.shell.pinned() && message == "" && len(o.matches) > 0 && strings.TrimSpace(o.search.Text()) != "" {
		text += " · " + i18n.Text("drag an item onto a sheet to add it")
	}
	if message != "" {
		text = message + " · " + text
	}
	o.status.SetTitle(text)
}

// performDefaultAction does what Return does: adds the selected item to the sheet, or opens the selected file.
func (o *libraryOverlay) performDefaultAction() {
	result := o.selected()
	switch {
	case result == nil:
	case result.isFile():
		o.openFile(result)
	default:
		o.addToSheet(result)
	}
}

// document returns the library list file the result is in, read now unless it has been read and not changed since.
func (o *libraryOverlay) document(result *overlayResult) (overlayDocument, error) {
	fi, err := os.Stat(result.file.fullPath)
	if err != nil {
		return nil, err
	}
	if cached := o.documents[result.file.fullPath]; cached != nil && cached.size == fi.Size() &&
		cached.modTime.Equal(fi.ModTime()) {
		return cached.doc, nil
	}
	doc, err := loadOverlayDocument(result.file.kindKey, result.file.fullPath, result.file.LibraryFile)
	if err != nil {
		return nil, err
	}
	o.documents[result.file.fullPath] = &overlayCachedDocument{doc: doc, modTime: fi.ModTime(), size: fi.Size()}
	return doc, nil
}

// destination returns the character sheet or template that Add to sheet adds to: the one in front when a sheet or
// template is, otherwise the only one open, otherwise the one the user picks. It is nil when there is none.
func (o *libraryOverlay) destination() FileBackedDockable {
	if dc := DefaultDockContainer(); dc != nil {
		switch front := dc.CurrentDockable().(type) {
		case *Sheet:
			return front
		case *Template:
			return front
		}
	}
	var choices []FileBackedDockable
	for _, sheet := range OpenSheets(nil) {
		choices = append(choices, sheet)
	}
	for _, template := range OpenTemplates(nil) {
		choices = append(choices, template)
	}
	choice, ok := promptForSingleDestination(promptOperation{
		name:        i18n.Text("Add"),
		description: i18n.Text("Adding to a character sheet"),
	}, choices)
	if !ok {
		return nil
	}
	return choice
}

// addToSheet adds the item to the character sheet or template in front, with whatever it holds. The overlay stays open
// with its query, so that the next item can be found at once.
func (o *libraryOverlay) addToSheet(result *overlayResult) {
	if result == nil || result.isFile() {
		return
	}
	doc, err := o.document(result)
	if err != nil {
		o.updateStatus(i18n.Text("Unable to read %s", path.Base(result.file.Path)))
		return
	}
	if !doc.canAdd(result.id) {
		o.updateStatus(i18n.Text("A %s can't be added to a sheet on its own", strings.ToLower(result.itemKind)))
		return
	}
	dest := o.destination()
	if dest == nil {
		o.updateStatus(i18n.Text("Open a character sheet or template first"))
		return
	}
	o.addItemTo(result, doc, dest)
	o.focusSearch()
}

// addItemTo adds the item, with whatever it holds, to the destination and says whether it was added.
func (o *libraryOverlay) addItemTo(result *overlayResult, doc overlayDocument, dest FileBackedDockable) bool {
	if !doc.addTo(result.id, dest) {
		o.updateStatus(i18n.Text("Nothing was added"))
		return false
	}
	o.updateStatus(i18n.Text("Added “%s” to %s", xstrings.Truncate(result.name, 40, true), dest.Title()))
	return true
}

// openFile opens the result's file as a tab and closes the overlay, unless it is pinned.
func (o *libraryOverlay) openFile(result *overlayResult) {
	if result == nil {
		return
	}
	o.shell.makeRoomForDocuments()
	OpenFile(result.file.fullPath, gurps.PageInfo{})
}

// editItem opens the item in the editor of its list file, as a tab, and closes the overlay, unless it is pinned. An item
// from any library but the User Library is edited in the User Library's copy of its file, made at the same relative
// path when there is none yet, so that the changes survive library updates.
func (o *libraryOverlay) editItem(result *overlayResult) {
	if result == nil || result.isFile() {
		return
	}
	fullPath, copied, err := userLibraryCopy(&result.file)
	if err != nil {
		o.updateStatus(i18n.Text("Unable to copy %s to the User Library", path.Base(result.file.Path)))
		return
	}
	doc, err := loadOverlayDocument(result.file.kindKey, fullPath, result.file.LibraryFile)
	if err != nil {
		o.updateStatus(i18n.Text("Unable to read %s", path.Base(fullPath)))
		return
	}
	o.shell.makeRoomForDocuments()
	d, _ := OpenFile(fullPath, gurps.PageInfo{})
	if d == nil {
		return
	}
	switch {
	case !doc.showEditor(d, result.id):
		o.updateStatus(i18n.Text("The User Library copy of %s has no “%s”", path.Base(fullPath),
			xstrings.Truncate(result.name, 40, true)))
	case copied:
		o.updateStatus(i18n.Text("Copied %s to the User Library to edit it", path.Base(fullPath)))
	}
}

// userLibraryCopy returns the path of the file to edit the library file in: the file itself when it is in the User
// Library, otherwise the User Library's copy at the same relative path, copying the file there when there is none yet.
// copied is true if it made the copy.
func userLibraryCopy(file *overlayFile) (fullPath string, copied bool, err error) {
	libs := gurps.GlobalSettings().Libraries
	user := libs.User()
	if lib := libs.Lookup(file.Library); lib == nil || lib == user {
		return file.fullPath, false, nil
	}
	fullPath = filepath.Join(user.Path(true), filepath.FromSlash(file.Path))
	if _, err = os.Stat(fullPath); err == nil {
		return fullPath, false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", false, err
	}
	var data []byte
	if data, err = os.ReadFile(file.fullPath); err != nil {
		return "", false, err
	}
	if err = os.MkdirAll(filepath.Dir(fullPath), 0o750); err != nil {
		return "", false, err
	}
	if err = os.WriteFile(fullPath, data, 0o640); err != nil { //nolint:gosec // G703: a library-relative path in the User Library
		return "", false, err
	}
	return fullPath, true, nil
}

// overlayLayout puts the card in the middle of the scrim, taking most of the window.
type overlayLayout struct {
	overlay *libraryOverlay
}

// LayoutSizes implements unison.Layout.
func (l *overlayLayout) LayoutSizes(_ *unison.Panel, _ geom.Size) (minSize, prefSize, maxSize geom.Size) {
	return geom.Size{}, geom.NewSize(900, 600), unison.MaxSize(geom.Size{})
}

// PerformLayout implements unison.Layout.
func (l *overlayLayout) PerformLayout(target *unison.Panel) {
	bounds := target.ContentRect(false)
	if l.overlay.shell.pinned() || l.overlay.shell.compact {
		l.overlay.card.SetFrameRect(bounds)
		return
	}
	margin := float32(24)
	width := min(max(bounds.Width*0.86, 640), 1240)
	height := min(max(bounds.Height*0.86, 420), 820)
	width = min(width, bounds.Width-margin)
	height = min(height, bounds.Height-margin)
	l.overlay.card.SetFrameRect(geom.NewRect(bounds.X+(bounds.Width-width)/2, bounds.Y+(bounds.Height-height)/2,
		width, height))
}
