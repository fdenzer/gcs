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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/ux/uxtest"
	"github.com/richardwilkes/toolbox/v2/check"
	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/mod"
)

// overlayFixture is the library files the overlay tests search.
type overlayFixture struct {
	weapons string // The Ninja Weapons equipment list
	skills  string // The Ninja Skills list
	traits  string // The Gifts trait list, in the user library
}

// newOverlayFixture writes a few list files into the libraries, has the Library Explorer list them, and returns where
// they are.
func newOverlayFixture(t *testing.T, c check.Checker, screen *unison.HeadlessScreen) overlayFixture {
	t.Helper()
	var n *Navigator
	screen.Do(func() { n = Workspace.Navigator })
	stopNavigatorWatches(t, screen, n)
	libs := gurps.GlobalSettings().Libraries
	master := libs.Master().Path(false)
	f := overlayFixture{
		weapons: filepath.Join(master, "Ninja Weapons"+gurps.EquipmentExt),
		skills:  filepath.Join(master, "Ninja Skills"+gurps.SkillsExt),
		traits:  filepath.Join(libs.User().Path(false), "Gifts"+gurps.TraitsExt),
	}
	katana := gurps.NewEquipment(nil, nil, false)
	katana.Name = "Katana"
	katana.LocalNotes = "A curved sword"
	katana.PageRef = "B271"
	katana.BaseValue = "600"
	shuriken := gurps.NewEquipment(nil, nil, false)
	shuriken.Name = "Shuriken"
	bundle := gurps.NewEquipment(nil, nil, true)
	bundle.Name = "Weapons Bundle"
	bomb := gurps.NewEquipment(nil, bundle, false)
	bomb.Name = "Smoke Bomb"
	bundle.Children = []*gurps.Equipment{bomb}
	c.NoError(gurps.SaveEquipment([]*gurps.Equipment{katana, shuriken, bundle}, f.weapons))
	stealth := gurps.NewSkill(nil, nil, false)
	stealth.Name = "Stealth"
	c.NoError(gurps.SaveSkills([]*gurps.Skill{stealth}, f.skills))
	gifts := gurps.NewTrait(nil, nil, true)
	gifts.Name = "Arcane Gifts"
	vision := gurps.NewTrait(nil, gifts, false)
	vision.Name = "Night Vision"
	vision.LocalNotes = "See in moonlight"
	gifts.Children = []*gurps.Trait{vision}
	c.NoError(gurps.SaveTraits([]*gurps.Trait{gifts}, f.traits))
	reloadNavigator(t, screen, n)
	return f
}

// openOverlay opens the library overlay with the keyboard and waits for its index to be built.
func openOverlay(t *testing.T, screen *unison.HeadlessScreen) *libraryOverlay {
	t.Helper()
	screen.KeyPress(unison.KeyK, mod.OSMenuCommand())
	var o *libraryOverlay
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ready bool
		screen.Do(func() {
			o = currentLibraryOverlay()
			ready = o != nil && !o.indexing
		})
		if ready {
			return o
		}
		if time.Now().After(deadline) {
			t.Fatal("the library overlay never opened and indexed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// awaitOverlayIndexed waits for the overlay's index to be built.
func awaitOverlayIndexed(t *testing.T, screen *unison.HeadlessScreen, o *libraryOverlay) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var indexing bool
		screen.Do(func() { indexing = o.indexing })
		if !indexing {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the library overlay never finished indexing")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// searchOverlay sets the overlay's query and returns the names of what it listed.
func searchOverlay(screen *unison.HeadlessScreen, o *libraryOverlay, query string) []string {
	var names []string
	screen.Do(func() {
		o.search.SetText(query)
		for _, one := range o.matches {
			names = append(names, one.name)
		}
	})
	return names
}

func chooseOverlayKind(screen *unison.HeadlessScreen, o *libraryOverlay, title string) {
	screen.Do(func() {
		for i := range o.kindPopup.ItemCount() {
			if item, ok := o.kindPopup.ItemAt(i); ok && item.title == title {
				o.kindPopup.SelectIndex(i)
			}
		}
		o.runSearch()
	})
}

func chooseOverlaySource(screen *unison.HeadlessScreen, o *libraryOverlay, title string) {
	screen.Do(func() {
		for i := range o.sourcePopup.ItemCount() {
			if item, ok := o.sourcePopup.ItemAt(i); ok && item != nil && item.title == title {
				o.sourcePopup.SelectIndex(i)
			}
		}
		o.runSearch()
	})
}

// TestLibraryOverlayOpensAndCloses verifies that the sheet fills the workspace until the library is summoned, that the
// overlay opens with Ctrl/Cmd+K or the Library button with the focus in its search field, and that Esc, a click outside
// the card, and the toggle each dismiss it, handing the focus back to the sheet.
func TestLibraryOverlayOpensAndCloses(t *testing.T) {
	c := check.New(t)
	screen, wnd := uxtest.StartHeadlessWorkspace(t, c)
	sheet, ok := uxtest.OpenedByAction(t, screen, newCharacterSheetAction).(*Sheet)
	if !ok {
		t.Fatal("New Character Sheet must open a character sheet")
	}
	var docked, containers int
	var open bool
	screen.Do(func() {
		docked = len(AllDockables())
		containers = dockContainerCount()
		open = Workspace.Shell.libraryOverlayOpen()
		c.True(Workspace.Navigator.Hidden, "the Library Explorer is parked until the overlay shows it")
		c.Nil(unison.Ancestor[*unison.DockContainer](Workspace.Navigator), "and is never a docked column")
		c.NotNil(Workspace.Navigator.Window(), "though it stays in the window, which keeps the libraries listed")
		wnd.ValidateLayout()
		sheetFrame := sheet.AsPanel().FrameRect()
		c.True(sheetFrame.Width > wnd.ContentRect().Width*0.9, "the sheet takes the width of the window")
	})
	c.Equal(1, docked)
	c.Equal(1, containers)
	c.False(open, "the overlay starts closed")
	uxtest.CaptureScreen(t, c, screen, "library_overlay_closed_sheet_full_width")

	// Ctrl/Cmd+K opens it, with the focus in the search field.
	o := openOverlay(t, screen)
	screen.Do(func() {
		c.True(o.search.AsPanel() == wnd.CurrentFocus(), "the search field has the focus")
		c.False(o.card.Hidden)
		card := o.card.FrameRect()
		c.True(card.Width < wnd.ContentRect().Width && card.Width > wnd.ContentRect().Width/2,
			"the card is a large panel centered over the workspace")
	})
	// Esc closes it, and the sheet gets the focus back.
	screen.KeyPress(unison.KeyEscape, 0)
	screen.Do(func() {
		c.False(Workspace.Shell.libraryOverlayOpen(), "Esc closes the overlay")
		c.NotNil(unison.Ancestor[*Sheet](wnd.CurrentFocus()), "the focus returns to the sheet")
	})
	// The Library button opens it, and a click outside the card closes it.
	screen.Click(screen.PanelCenter(Workspace.Shell.libraryButton))
	screen.Do(func() {
		o = currentLibraryOverlay()
		c.NotNil(o, "the Library button opens the overlay")
	})
	screen.Click(screen.PanelPoint(o, geom.NewPoint(3, 3)))
	screen.Do(func() { c.False(Workspace.Shell.libraryOverlayOpen(), "a click outside the card closes it") })
	// The key toggles it shut again.
	openOverlay(t, screen)
	screen.KeyPress(unison.KeyK, mod.OSMenuCommand())
	screen.Do(func() {
		c.False(Workspace.Shell.libraryOverlayOpen(), "the shortcut toggles it closed")
		sheet.markUnmodified()
	})
	uxtest.CloseEditorWithoutPrompt(t, screen, sheet)
}

// TestLibraryOverlaySearchesEntriesWithFilters verifies that the search finds files and the items within list files,
// including nested ones, with where each is, and that the Kind and Source filters narrow the results and combine.
func TestLibraryOverlaySearchesEntriesWithFilters(t *testing.T) {
	c := check.New(t)
	screen, _ := uxtest.StartHeadlessWorkspace(t, c)
	newOverlayFixture(t, c, screen)
	sheet, ok := uxtest.OpenedByAction(t, screen, newCharacterSheetAction).(*Sheet)
	if !ok {
		t.Fatal("New Character Sheet must open a character sheet")
	}
	o := openOverlay(t, screen)

	var results []*overlayResult
	find := func(query string) []string {
		names := searchOverlay(screen, o, query)
		screen.Do(func() { results = slices.Clone(o.matches) })
		return names
	}
	c.True(slices.Contains(find("katana"), "Katana"), "an item inside a list file is found")
	var katana *overlayResult
	for _, one := range results {
		if one.name == "Katana" {
			katana = one
		}
	}
	if katana == nil {
		t.Fatal("expected a Katana result")
	}
	c.False(katana.isFile())
	c.Equal("Equipment", katana.kindLabel())
	c.True(strings.HasSuffix(katana.sourcePath(), "Ninja Weapons.eqp"), "the row says which file it is in: %s",
		katana.sourcePath())
	c.True(strings.HasPrefix(katana.sourcePath(), "Master Library"), "and which library: %s", katana.sourcePath())

	c.True(slices.Contains(find("moonlight"), "Night Vision"), "an item is found by its notes")
	c.True(slices.Contains(find("b271"), "Katana"), "and by its page reference")
	smoke := find("smoke bomb")
	c.True(slices.Contains(smoke, "Smoke Bomb"), "a nested item is found")
	for _, one := range results {
		if one.name == "Smoke Bomb" {
			c.Equal("Weapons Bundle", one.breadcrumb, "and says which container holds it")
			c.True(strings.HasSuffix(one.sourcePath(), "Ninja Weapons.eqp / Weapons Bundle"), one.sourcePath())
		}
	}
	c.True(slices.Contains(find("ninja"), "Ninja Weapons"), "a file is found by its name")

	// A kind narrows what is listed, and the kind filter accepts nothing it doesn't hold.
	find("ninja")
	chooseOverlayKind(screen, o, "Skills")
	names := find("ninja")
	c.Equal([]string{"Ninja Skills"}, names, "only the skills file matches when the kind is skills")
	chooseOverlayKind(screen, o, "All kinds")
	names = find("stealth")
	c.True(slices.Contains(names, "Stealth"))
	chooseOverlayKind(screen, o, "Equipment")
	c.False(slices.Contains(find("stealth"), "Stealth"), "the kind filter hides a skill when equipment is chosen")

	// A source narrows it too, and the two combine.
	chooseOverlayKind(screen, o, "All kinds")
	chooseOverlaySource(screen, o, "User Library")
	c.False(slices.Contains(find("katana"), "Katana"), "an item in the master library is hidden by the user source")
	c.True(slices.Contains(find("moonlight"), "Night Vision"), "while one in the user library shows")
	chooseOverlaySource(screen, o, "Master Library")
	c.True(slices.Contains(find("katana"), "Katana"))
	c.False(slices.Contains(find("moonlight"), "Night Vision"))
	chooseOverlayKind(screen, o, "Skills")
	c.Equal(0, len(find("katana")), "kind and source combine: a skills-only filter finds no equipment")
	chooseOverlayKind(screen, o, "All kinds")
	chooseOverlaySource(screen, o, "All sources")

	// The details pane reads the selected item.
	find("katana")
	uxtest.CaptureScreen(t, c, screen, "library_overlay_entry_result")
	screen.Do(func() {
		c.NotNil(o.selected())
		c.NotNil(o.details.current)
		c.False(o.details.refButton.Hidden, "the page reference is a link to open")
		c.Equal("B271", o.details.pageRef)
	})
	screen.KeyPress(unison.KeyEscape, 0)
	screen.Do(func() { sheet.markUnmodified() })
	uxtest.CloseEditorWithoutPrompt(t, screen, sheet)
}

// TestLibraryOverlayAddsToSheetAndStaysOpen verifies that Add to sheet puts the item, and a container with its
// children, on the sheet in front, and leaves the overlay open with its query so that another can be found at once.
func TestLibraryOverlayAddsToSheetAndStaysOpen(t *testing.T) {
	c := check.New(t)
	screen, _ := uxtest.StartHeadlessWorkspace(t, c)
	newOverlayFixture(t, c, screen)
	sheet, ok := uxtest.OpenedByAction(t, screen, newCharacterSheetAction).(*Sheet)
	if !ok {
		t.Fatal("New Character Sheet must open a character sheet")
	}
	o := openOverlay(t, screen)
	searchOverlay(screen, o, "katana")
	screen.Do(func() {
		c.True(o.details.addButton.Enabled(), "an item can be added to the sheet")
	})
	screen.Click(screen.PanelCenter(o.details.addButton))
	var names []string
	var query, status string
	var open bool
	screen.Do(func() {
		for _, one := range sheet.entity.CarriedEquipment {
			names = append(names, one.Name)
		}
		query = o.search.Text()
		status = strings.Join(uxtest.LabelTexts(o.status.AsPanel()), "\n")
		open = Workspace.Shell.libraryOverlayOpen()
	})
	c.Equal([]string{"Katana"}, names, "the item is added to the sheet")
	c.True(open, "the overlay stays open")
	c.Equal("katana", query, "with its query")
	c.True(strings.Contains(status, "Added"), "and says what it did: %s", status)

	// The libraries being listed and indexed again in the background keep that message.
	screen.Do(func() { o.librariesListed() })
	awaitOverlayIndexed(t, screen, o)
	screen.Do(func() { status = strings.Join(uxtest.LabelTexts(o.status.AsPanel()), "\n") })
	c.True(strings.Contains(status, "Added"), "a background refresh keeps the message: %s", status)

	// A second item is found and added at once, a container with the item it holds.
	searchOverlay(screen, o, "weapons bundle")
	screen.Do(func() { c.Equal("Weapons Bundle", o.selected().name) })
	screen.KeyPress(unison.KeyReturn, 0)
	screen.Do(func() {
		names = nil
		for _, one := range sheet.entity.CarriedEquipment {
			names = append(names, one.Name)
			for _, child := range one.Children {
				names = append(names, one.Name+"/"+child.Name)
			}
		}
		open = Workspace.Shell.libraryOverlayOpen()
	})
	c.Equal([]string{"Katana", "Weapons Bundle", "Weapons Bundle/Smoke Bomb"}, names,
		"a container is added with what it holds")
	c.True(open, "the overlay is still open")
	screen.KeyPress(unison.KeyEscape, 0)
	screen.Do(func() { sheet.markUnmodified() })
	uxtest.CloseEditorWithoutPrompt(t, screen, sheet)
}

// TestLibraryOverlayOpensFilesAndEditorsAsTabs verifies that opening a list file, or an item's editor, from the overlay
// adds a tab to the one document row rather than a column, and that the overlay closes so the tab shows.
func TestLibraryOverlayOpensFilesAndEditorsAsTabs(t *testing.T) {
	c := check.New(t)
	screen, _ := uxtest.StartHeadlessWorkspace(t, c)
	f := newOverlayFixture(t, c, screen)
	sheet, ok := uxtest.OpenedByAction(t, screen, newCharacterSheetAction).(*Sheet)
	if !ok {
		t.Fatal("New Character Sheet must open a character sheet")
	}
	o := openOverlay(t, screen)
	searchOverlay(screen, o, "ninja weapons")
	screen.Click(screen.PanelCenter(o.details.openButton))
	var containers, tabs int
	var open bool
	var list unison.Dockable
	screen.Do(func() {
		open = Workspace.Shell.libraryOverlayOpen()
		containers = dockContainerCount()
		tabs = len(AllDockables())
		list = LocateFileBackedDockable(f.weapons)
	})
	c.False(open, "opening a file closes the overlay")
	c.NotNil(list, "the file is open")
	c.Equal(1, containers, "the list is a tab of the same row")
	c.Equal(2, tabs)

	// The editor of an item opens as a tab of the same row too.
	o = openOverlay(t, screen)
	searchOverlay(screen, o, "shuriken")
	screen.Click(screen.PanelCenter(o.details.editButton))
	screen.Do(func() {
		open = Workspace.Shell.libraryOverlayOpen()
		containers = dockContainerCount()
		tabs = len(AllDockables())
	})
	c.False(open, "editing closes the overlay")
	c.Equal(1, containers, "an editor never makes a column of its own")
	c.Equal(4, tabs, "the User Library copy of the list and its editor are added: sheet, list, copy and editor")

	// A Master Library item is edited in the User Library's copy of its file, which matches the original.
	userCopy := filepath.Join(gurps.GlobalSettings().Libraries.User().Path(false), filepath.Base(f.weapons))
	var copyOpen bool
	screen.Do(func() { copyOpen = LocateFileBackedDockable(userCopy) != nil })
	c.True(copyOpen, "the User Library copy is open")
	original, err := os.ReadFile(f.weapons)
	c.NoError(err)
	copied, err := os.ReadFile(userCopy)
	c.NoError(err)
	c.Equal(string(original), string(copied))
	for _, d := range AllDockables() {
		if fbd, isFile := d.(FileBackedDockable); isFile {
			uxtest.CloseEditorWithoutPrompt(t, screen, fbd)
		}
	}
	screen.Do(func() {
		for _, d := range AllDockables() {
			if tc, isCloser := d.(unison.TabCloser); isCloser {
				tc.AttemptClose()
			}
		}
		sheet.markUnmodified()
	})
}

// TestLibraryOverlaySourceTree verifies that the source tree mode shows the Library Explorer inside the overlay and
// that closing the overlay parks it again, so that it is never a docked column.
func TestLibraryOverlaySourceTree(t *testing.T) {
	c := check.New(t)
	screen, _ := uxtest.StartHeadlessWorkspace(t, c)
	newOverlayFixture(t, c, screen)
	o := openOverlay(t, screen)
	screen.Click(screen.PanelCenter(o.treeButton))
	screen.Do(func() {
		n := Workspace.Navigator
		c.True(o.treeMode)
		c.False(n.Hidden)
		c.True(unison.AncestorIs(n, o), "the tree is inside the overlay")
		c.True(o.searchBody.Parent() == nil, "and takes the search's place")
		c.True(n.FrameRect().Width > 300 && n.FrameRect().Height > 100, "and has room")
		c.True(n.table.RootRows() != nil)
	})
	screen.Click(screen.PanelCenter(o.searchButton))
	screen.Do(func() {
		c.False(o.treeMode)
		c.True(Workspace.Navigator.Hidden, "going back to the search parks the tree")
	})
	screen.Click(screen.PanelCenter(o.treeButton))
	screen.KeyPress(unison.KeyEscape, 0)
	screen.Do(func() {
		c.False(Workspace.Shell.libraryOverlayOpen())
		c.True(Workspace.Navigator.Hidden)
		c.True(Workspace.Navigator.Parent() == Workspace.Shell.AsPanel(), "closing hands the tree back to the shell")
	})
}

// TestLibraryOverlayPinKeepsStateAndPersists checks that pinning docks the same overlay beside the sheet with its query,
// filters, selection and scrolling intact, that an item can then be dragged onto the sheet, that opening a file
// leaves it pinned and adds no column, and that unpinning, and the pinned state across a launch, keep it all too.
func TestLibraryOverlayPinKeepsStateAndPersists(t *testing.T) {
	c := check.New(t)
	screen, _ := uxtest.StartHeadlessWorkspace(t, c)
	uxtest.SwapForTest(t, &gurps.GlobalSettings().LibraryPinned, false)
	uxtest.SwapForTest(t, &Workspace.ErrorHandler, Workspace.ErrorHandler)
	gear := make([]*gurps.Equipment, 0, 60)
	for i := range 60 {
		one := gurps.NewEquipment(nil, nil, false)
		one.Name = fmt.Sprintf("Gear Item %02d", i+1)
		gear = append(gear, one)
	}
	c.NoError(gurps.SaveEquipment(gear,
		filepath.Join(gurps.GlobalSettings().Libraries.Master().Path(false), "Ninja Gear"+gurps.EquipmentExt)))
	newOverlayFixture(t, c, screen)
	sheet, ok := uxtest.OpenedByAction(t, screen, newCharacterSheetAction).(*Sheet)
	if !ok {
		t.Fatal("New Character Sheet must open a character sheet")
	}
	o := openOverlay(t, screen)
	searchOverlay(screen, o, "gear")
	chooseOverlayKind(screen, o, "Equipment")
	chooseOverlaySource(screen, o, "Master Library")

	type overlayState struct {
		query, kind, source, selected string
		scrollX, scrollY              float32
	}
	state := func() overlayState {
		var s overlayState
		screen.Do(func() {
			s.query = o.search.Text()
			kind, _ := o.kindPopup.Selected()
			s.kind = kind.title
			if source, has := o.sourcePopup.Selected(); has {
				s.source = source.title
			}
			if result := o.selected(); result != nil {
				s.selected = result.name
			}
			s.scrollX, s.scrollY = o.resultScroll.Position()
		})
		return s
	}
	screen.Do(func() {
		for i, one := range o.matches {
			if one.name == "Gear Item 40" {
				o.results.Select(false, i)
				o.selectionChanged()
			}
		}
		o.resultScroll.SetPosition(0, 300)
	})
	screen.Sync()
	before := state()
	c.Equal("Gear Item 40", before.selected)
	c.Equal(float32(300), before.scrollY, "the results are scrolled")

	// Pinned, the same overlay sits in a strip beside the sheet, which is no longer covered.
	screen.Click(screen.PanelCenter(o.pinButton))
	screen.Sync()
	screen.Do(func() {
		c.True(gurps.GlobalSettings().LibraryPinned, "the pinned state is saved in the settings")
		c.True(currentLibraryOverlay() == o, "the overlay is the same panel")
		shell := Workspace.Shell
		c.Equal(shell.column.FrameRect().Right(), o.FrameRect().X, "the library is beside the documents")
		c.True(o.FrameRect().Width <= pinnedLibraryWidth, "at a fixed width")
		c.True(shell.column.FrameRect().Width > 0, "the documents keep the rest")
		c.Equal(o.resultScroll.ContentView().FrameRect().Width, o.results.FrameRect().Width,
			"the results fit the narrower strip, so long paths never need horizontal scrolling")
	})
	c.Equal(before, state(), "pinning keeps the query, filters, selection and scrolling")

	// An item dragged from the results onto the sheet is added to it, and the library stays.
	var from, to geom.Point
	screen.Do(func() {
		for i, one := range o.matches {
			if one.name == "Gear Item 40" {
				o.resultScroll.ScrollRectIntoView(o.results.RowRect(i))
				o.resultScroll.ValidateLayout()
				r := o.results.RowRect(i)
				from = o.results.PointToRoot(geom.NewPoint(r.X+20, r.CenterY())).Add(Workspace.Window.ContentRect().Point)
			}
		}
	})
	to = screen.PanelCenter(sheet)
	screen.Drag(from, to, 10)
	screen.Sync()
	var names []string
	screen.Do(func() {
		for _, one := range sheet.entity.CarriedEquipment {
			names = append(names, one.Name)
		}
		c.True(currentLibraryOverlay() == o, "the library stays open after a drop")
	})
	c.Equal([]string{"Gear Item 40"}, names, "the dragged item is added to the sheet")
	uxtest.CaptureScreen(t, c, screen, "library_pinned_beside_sheet")

	// Opening a file leaves the pinned library open, and the file joins the sheet's row of tabs.
	screen.Do(func() { selectOverlayResult(o, "Ninja Gear") })
	screen.Click(screen.PanelCenter(o.details.openButton))
	screen.Do(func() {
		c.True(currentLibraryOverlay() == o, "the pinned library stays open when a file is opened")
		front := frontDocumentDockable()
		c.True(front != nil && front != unison.Dockable(sheet), "the file is opened")
		c.True(unison.Ancestor[*unison.DockContainer](front) == unison.Ancestor[*unison.DockContainer](sheet),
			"as a tab beside the sheet, not a new column")
		selectOverlayResult(o, "Gear Item 40")
		o.resultScroll.SetPosition(0, 300)
	})
	screen.Sync()
	before = state()

	// Unpinned, it is back over the documents, as it was.
	screen.Click(screen.PanelCenter(o.pinButton))
	screen.Sync()
	screen.Do(func() {
		c.False(gurps.GlobalSettings().LibraryPinned)
		c.Equal(Workspace.Shell.FrameRect().Size, o.FrameRect().Size, "the overlay covers the documents again")
	})
	c.Equal(before, state(), "unpinning keeps the query, filters, selection and scrolling")

	// The pinned state is saved, and a launch with it opens the library pinned without taking the focus.
	screen.Click(screen.PanelCenter(o.pinButton))
	screen.Do(func() {
		Workspace.Shell.hideLibrary()
		c.NoError(gurps.GlobalSettings().Save())
	})
	data, err := os.ReadFile(gurps.SettingsPath)
	c.NoError(err)
	c.True(strings.Contains(string(data), `"library_pinned": true`), "the settings file records the pinned state")
	screen.Do(func() {
		finishInit()
		c.True(currentLibraryOverlay() == o, "the library opens pinned at launch")
		c.False(o.hasFocus(), "without taking the focus from the documents")
		c.Equal("gear", o.search.Text(), "with its query")
	})
	screen.Do(func() {
		Workspace.Shell.hideLibrary()
		sheet.markUnmodified()
	})
	uxtest.CloseEditorWithoutPrompt(t, screen, sheet)
}

// selectOverlayResult selects the first result with the name.
func selectOverlayResult(o *libraryOverlay, name string) {
	for i, one := range o.matches {
		if one.name == name {
			o.results.Select(false, i)
			o.selectionChanged()
			return
		}
	}
}

// TestFitText checks that text too wide for its space is shortened with an ellipsis at the chosen end, and that text
// which fits is left alone.
func TestFitText(t *testing.T) {
	c := check.New(t)
	font := unison.LabelFont
	text := "Master Library / Some Folder / Another Folder / Ninja Weapons.eqp"
	c.Equal(text, fitText(font, text, font.SimpleWidth(text), true))
	width := font.SimpleWidth(text) / 2
	tail := fitText(font, text, width, true)
	c.True(strings.HasPrefix(tail, "…") && strings.HasSuffix(tail, "Ninja Weapons.eqp"), tail)
	c.True(font.SimpleWidth(tail) <= width)
	head := fitText(font, text, width, false)
	c.True(strings.HasPrefix(head, "Master Library") && strings.HasSuffix(head, "…"), head)
	c.True(font.SimpleWidth(head) <= width)
	c.Equal("…", fitText(font, text, 0, true), "nothing at all fits")
}
