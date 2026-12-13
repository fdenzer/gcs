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
	"strings"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/toolbox/v2/tid"
)

// navigatorSearchEntry is what the search knows of one item within a list file: its in-file ID, name and kind, the
// names of the containers above it, and its lowercased searchable text.
type navigatorSearchEntry struct {
	id         tid.TID
	name       string
	kind       string
	detail     string
	breadcrumb string
	text       string
}

// prepareNavigatorEntries is prepareNavigatorEntriesWith, labeling each item by its String().
func prepareNavigatorEntries[T gurps.Node[T]](data []T, entries *[]navigatorSearchEntry) string {
	return prepareNavigatorEntriesWith(data, entries, func(one T) string { return one.String() })
}

// prepareNavigatorEntriesWith returns the searchable text of the items, at any depth, and appends an entry for each to
// entries, if it isn't nil. Only text is kept, not the items themselves.
func prepareNavigatorEntriesWith[T gurps.Node[T]](data []T, entries *[]navigatorSearchEntry, label func(T) string) string {
	var content strings.Builder
	var walk func([]T, string)
	walk = func(nodes []T, breadcrumb string) {
		for _, node := range nodes {
			name := label(node)
			detail := ""
			parts := []string{name}
			if notes, ok := any(node).(interface{ LocalNotesWithReplacements() string }); ok {
				parts = append(parts, notes.LocalNotesWithReplacements())
			}
			if tags, ok := any(node).(interface{ TagList() []string }); ok {
				parts = append(parts, tags.TagList()...)
			}
			switch one := any(node).(type) {
			case *gurps.Trait:
				parts = append(parts, one.PageRef, one.UserDesc)
			case *gurps.TraitModifier:
				parts = append(parts, one.PageRef)
			case *gurps.Equipment:
				parts = append(parts, one.PageRef)
			case *gurps.EquipmentModifier:
				parts = append(parts, one.PageRef)
			case *gurps.Skill:
				if one.IsTechnique() {
					detail = one.ModifierNotes()
				}
				parts = append(parts, one.PageRef, detail)
			case *gurps.Spell:
				parts = append(parts, one.PageRef)
			case *gurps.Note:
				parts = append(parts, one.PageRef)
			}
			text := strings.ToLower(strings.Join(parts, "\n"))
			content.WriteString(text)
			content.WriteByte('\n')
			if entries != nil {
				*entries = append(*entries, navigatorSearchEntry{
					id: node.ID(), name: name, kind: node.Kind(), detail: detail, breadcrumb: breadcrumb, text: text,
				})
			}
			next := name
			if breadcrumb != "" {
				next = breadcrumb + " / " + name
			}
			walk(node.NodeChildren(), next)
		}
	}
	walk(data, "")
	return content.String()
}
