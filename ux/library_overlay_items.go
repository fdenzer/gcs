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
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/toolbox/v2/errs"
	"github.com/richardwilkes/toolbox/v2/i18n"
	"github.com/richardwilkes/toolbox/v2/tid"
	"github.com/richardwilkes/unison"
)

// overlayDetails is what the overlay's details pane says of an item.
type overlayDetails struct {
	name      string
	kind      string
	notes     string
	tags      []string
	pageRef   string
	highlight string
	values    [][2]string // Label and value pairs
	children  int
}

// overlayDocument is a loaded library list file, as the overlay's actions see it, whatever type of item it holds.
type overlayDocument interface {
	// details describes the item with the ID, or reports false if the file has none.
	details(id tid.TID) (overlayDetails, bool)
	// canAdd returns true if the item can be added to a character sheet or template.
	canAdd(id tid.TID) bool
	// addTo adds the item, with whatever it holds, to the destination, which is a *Sheet or a *Template, and reports
	// whether it was added.
	addTo(id tid.TID, destination FileBackedDockable) bool
	// showEditor selects the item in the list, if the dockable is the list of the file's type, and opens its editor.
	showEditor(d unison.Dockable, id tid.TID) bool
}

// typedOverlayDocument is an overlayDocument holding items of type T.
type typedOverlayDocument[T gurps.Node[T]] struct {
	source gurps.LibraryFile
	byID   map[tid.TID]T
}

func newTypedOverlayDocument[T gurps.Node[T]](load func(fs.FS, string) ([]T, error), fullPath string,
	source gurps.LibraryFile,
) (overlayDocument, error) {
	data, err := load(os.DirFS(filepath.Dir(fullPath)), filepath.Base(fullPath))
	if err != nil {
		return nil, err
	}
	d := &typedOverlayDocument[T]{source: source, byID: make(map[tid.TID]T)}
	gurps.Traverse(func(item T) bool {
		d.byID[item.ID()] = item
		return false
	}, false, false, data...)
	return d, nil
}

// loadOverlayDocument reads the library list file of the type with the key.
func loadOverlayDocument(kindKey, fullPath string, source gurps.LibraryFile) (overlayDocument, error) {
	switch kindKey {
	case gurps.ListFilterKeyForExtension(gurps.TraitsExt):
		return newTypedOverlayDocument(gurps.NewTraitsFromFile, fullPath, source)
	case gurps.ListFilterKeyForExtension(gurps.TraitModifiersExt):
		return newTypedOverlayDocument(gurps.NewTraitModifiersFromFile, fullPath, source)
	case gurps.ListFilterKeyForExtension(gurps.SkillsExt):
		return newTypedOverlayDocument(gurps.NewSkillsFromFile, fullPath, source)
	case gurps.ListFilterKeyForExtension(gurps.SpellsExt):
		return newTypedOverlayDocument(gurps.NewSpellsFromFile, fullPath, source)
	case gurps.ListFilterKeyForExtension(gurps.EquipmentExt):
		return newTypedOverlayDocument(gurps.NewEquipmentFromFile, fullPath, source)
	case gurps.ListFilterKeyForExtension(gurps.EquipmentModifiersExt):
		return newTypedOverlayDocument(gurps.NewEquipmentModifiersFromFile, fullPath, source)
	case gurps.ListFilterKeyForExtension(gurps.NotesExt):
		return newTypedOverlayDocument(gurps.NewNotesFromFile, fullPath, source)
	default:
		return nil, errs.New(i18n.Text("not a library list"))
	}
}

func (d *typedOverlayDocument[T]) details(id tid.TID) (overlayDetails, bool) {
	item, ok := d.byID[id]
	if !ok {
		return overlayDetails{}, false
	}
	details := overlayDetails{name: item.String(), kind: item.Kind(), children: len(item.NodeChildren())}
	if notes, ok2 := any(item).(interface{ LocalNotesWithReplacements() string }); ok2 {
		details.notes = notes.LocalNotesWithReplacements()
	}
	if tags, ok2 := any(item).(interface{ TagList() []string }); ok2 {
		details.tags = tags.TagList()
	}
	add := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" {
			details.values = append(details.values, [2]string{label, value})
		}
	}
	switch one := any(item).(type) {
	case *gurps.Trait:
		details.pageRef, details.highlight = one.PageRef, one.PageRefHighlight
		if !one.Container() {
			add(i18n.Text("Base points"), one.BasePoints.String())
			add(i18n.Text("Points per level"), one.PointsPerLevel.String())
			add(i18n.Text("Max levels"), one.MaxLevels)
		}
	case *gurps.TraitModifier:
		details.pageRef, details.highlight = one.PageRef, one.PageRefHighlight
	case *gurps.Skill:
		details.pageRef, details.highlight = one.PageRef, one.PageRefHighlight
		if !one.Container() {
			add(i18n.Text("Specialization"), one.Specialization)
			add(i18n.Text("Difficulty"), one.Difficulty.Description(nil))
		}
	case *gurps.Spell:
		details.pageRef, details.highlight = one.PageRef, one.PageRefHighlight
		if !one.Container() {
			add(i18n.Text("Colleges"), strings.Join(one.College, ", "))
			add(i18n.Text("Class"), one.Class)
			add(i18n.Text("Casting cost"), one.CastingCost)
			add(i18n.Text("Casting time"), one.CastingTime)
			add(i18n.Text("Duration"), one.Duration)
			add(i18n.Text("Resist"), one.Resist)
		}
	case *gurps.Equipment:
		details.pageRef, details.highlight = one.PageRef, one.PageRefHighlight
		add(i18n.Text("Tech level"), one.TechLevel)
		add(i18n.Text("Legality class"), one.LegalityClass)
		add(i18n.Text("Value"), one.BaseValue)
		add(i18n.Text("Weight"), one.BaseWeight)
	case *gurps.EquipmentModifier:
		details.pageRef, details.highlight = one.PageRef, one.PageRefHighlight
	case *gurps.Note:
		details.pageRef, details.highlight = one.PageRef, one.PageRefHighlight
	}
	return details, true
}

func (d *typedOverlayDocument[T]) canAdd(id tid.TID) bool {
	item, ok := d.byID[id]
	return ok && blockKeyForRow(item) != ""
}

func (d *typedOverlayDocument[T]) addTo(id tid.TID, destination FileBackedDockable) bool {
	item, ok := d.byID[id]
	if !ok {
		return false
	}
	switch target := destination.(type) {
	case *Sheet:
		return addOverlayItem(target, item, d.source)
	case *Template:
		return addOverlayItem(target, item, d.source)
	default:
		return false
	}
}

func (d *typedOverlayDocument[T]) showEditor(dockable unison.Dockable, id tid.TID) bool {
	list, ok := dockable.(*TableDockable[T])
	if !ok || list.selectRowsByID(map[tid.TID]bool{id: true}) != 1 {
		return false
	}
	list.table.PerformCmd(nil, OpenEditorItemID)
	return true
}

// addOverlayItem adds a copy of the item, with whatever it holds, to the destination's list for its type, applying it
// there the way any rows arriving in that destination are (see applyTransfer), and reports whether it was added.
func addOverlayItem[T gurps.Node[T], D copyDestination](destination D, item T, source gurps.LibraryFile) bool {
	target, ok := destination.list(blockKeyForRow(item)).(*PageList[T])
	if !ok || target == nil {
		return false
	}
	op := promptOperation{
		name:        i18n.Text("Add"),
		description: i18n.Text("Adding %s to %s", shortNames(item.String(), destination.Title())...),
	}
	part := newLibraryAppendPart(target.Table, []T{item}, source)
	return applyTransfer(target.Table, newApplyParts(part), applyOptionsFor(nil, target.Table), op,
		i18n.Text("Insert %s", item.Kind()))
}

// newLibraryAppendPart returns a part holding clones of the items of the library file, to be placed after the table's
// last top-level row, as newAppendPart does for the rows of a table.
func newLibraryAppendPart[T gurps.Node[T]](table *unison.Table[*Node[T]], items []T, source gurps.LibraryFile,
) applyPart[T] {
	var owner gurps.DataOwner
	provider := DetermineDataOwnerProvider(table)
	if provider != nil {
		owner = provider.DataOwner()
	}
	var none T
	clones := make([]T, 0, len(items))
	for _, item := range items {
		clone := item.Clone(source, owner, none, gurps.Reference)
		if list, isList := provider.(interface{ attachNode(node T) }); isList {
			list.attachNode(clone)
		}
		clones = append(clones, clone)
	}
	return applyPart[T]{table: table, rows: clones, index: -1}
}
