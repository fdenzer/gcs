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
	"strings"
	"testing"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/library"
	"github.com/richardwilkes/toolbox/v2/check"
)

// newTestOverlayFile returns the overlay's view of the list file at the path within the library.
func newTestOverlayFile(lib *library.Library, relPath, kindKey, kindTitle string) overlayFile {
	return overlayFile{
		Library: lib.Key(), Path: relPath,
		libTitle:  lib.Data().Title,
		fullPath:  filepath.Join(lib.Path(false), filepath.FromSlash(relPath)),
		kindKey:   kindKey,
		kindTitle: kindTitle,
	}
}

func TestOverlayIndexFindsNestedEntries(t *testing.T) {
	c := check.New(t)
	lib := newTestLibrary(t)
	folder := gurps.NewTrait(nil, nil, true)
	folder.Name = "Arcane Gifts"
	child := gurps.NewTrait(nil, folder, false)
	child.Name = "Night Vision"
	child.LocalNotes = "See in moonlight"
	child.Tags = []string{"Nocturnal"}
	child.PageRef = "B71"
	folder.Children = []*gurps.Trait{child}
	fileName := "powers" + gurps.TraitsExt
	c.NoError(gurps.SaveTraits([]*gurps.Trait{folder}, filepath.Join(lib.Path(false), fileName)))
	file := newTestOverlayFile(lib, fileName, gurps.ListFilterKeyForExtension(gurps.TraitsExt), "Traits")
	ix := &overlayIndex{files: []overlayFile{file}}
	ix.items = buildOverlayIndex(ix.files, nil, func() bool { return false })
	c.Equal(2, len(ix.items[file.fullPath].items))
	for _, query := range []string{"night", "moonlight", "nocturnal", "b71", "night powers"} {
		results, total := ix.search(query, overlayKindAll, nil)
		var items []*overlayResult
		for _, one := range results {
			if !one.isFile() {
				items = append(items, one)
			}
		}
		if len(items) != 1 || total != len(results) {
			t.Fatalf("%q: expected one item among %d results, got %d", query, len(results), len(items))
		}
		c.Equal("Night Vision", items[0].name)
		c.Equal("Arcane Gifts", items[0].breadcrumb)
		c.Equal(child.Kind(), items[0].kindLabel())
		c.Equal(lib.Data().Title+" / powers.adq / Arcane Gifts", items[0].sourcePath())
		c.Equal(child.ID(), items[0].id)
	}
	results, _ := ix.search("powers", overlayKindAll, nil)
	c.Equal(1, len(results), "a word that only names the file finds the file, not what is in it")
	c.True(results[0].isFile())
	_, total := ix.search("night", overlayKindAll, &gurps.LibrarySourceSet{
		Entries: []gurps.LibraryFile{{Library: "elsewhere"}},
	})
	c.Equal(0, total, "a source that doesn't cover the file hides what is in it")
	_, total = ix.search("night", "overlay.sheets", nil)
	c.Equal(0, total, "so does a kind that isn't the file's")
}

func TestNavigatorEntrySearchDoesNotAttributeChildTextToContainer(t *testing.T) {
	c := check.New(t)
	folder := gurps.NewTrait(nil, nil, true)
	folder.Name = "Container"
	child := gurps.NewTrait(nil, folder, false)
	child.Name = "Unique Child"
	folder.Children = []*gurps.Trait{child}
	var entries []navigatorSearchEntry
	prepareNavigatorEntries([]*gurps.Trait{folder}, &entries)
	c.Equal(2, len(entries))
	c.False(strings.Contains(entries[0].text, "unique"))
	c.True(strings.Contains(entries[1].text, "unique"))
	c.Equal("Container", entries[1].breadcrumb)
}

func TestOverlayIndexCapsResults(t *testing.T) {
	c := check.New(t)
	lib := newTestLibrary(t)
	traits := make([]*gurps.Trait, 0, maxOverlayResults+50)
	for i := range maxOverlayResults + 50 {
		trait := gurps.NewTrait(nil, nil, false)
		trait.Name = fmt.Sprintf("Match %d", i)
		traits = append(traits, trait)
	}
	fileName := "items" + gurps.TraitsExt
	c.NoError(gurps.SaveTraits(traits, filepath.Join(lib.Path(false), fileName)))
	file := newTestOverlayFile(lib, fileName, gurps.ListFilterKeyForExtension(gurps.TraitsExt), "Traits")
	ix := &overlayIndex{files: []overlayFile{file}}
	ix.items = buildOverlayIndex(ix.files, nil, func() bool { return false })
	results, total := ix.search("match", overlayKindAll, nil)
	c.Equal(maxOverlayResults, len(results))
	c.Equal(maxOverlayResults+50, total, "the total counts what was cut off")
}

func TestOverlayFindsTechniqueDefault(t *testing.T) {
	RegisterKnownFileTypes()
	c := check.New(t)
	lib := newTestLibrary(t)
	broad := gurps.NewTechnique(nil, nil, "Broadsword")
	broad.Name = "Dual-Weapon Attack"
	short := gurps.NewTechnique(nil, nil, "Shortsword")
	short.Name = broad.Name
	fileName := "skills" + gurps.SkillsExt
	c.NoError(gurps.SaveSkills([]*gurps.Skill{broad, short}, filepath.Join(lib.Path(false), fileName)))
	file := newTestOverlayFile(lib, fileName, gurps.ListFilterKeyForExtension(gurps.SkillsExt), "Skills")
	ix := &overlayIndex{files: []overlayFile{file}}
	ix.items = buildOverlayIndex(ix.files, nil, func() bool { return false })
	results, _ := ix.search("dual weapon shortsword", overlayKindAll, nil)
	c.Equal(1, len(results))
	if len(results) == 1 {
		c.Equal(short.ID(), results[0].id)
		c.True(strings.Contains(results[0].detail, "Shortsword"), results[0].detail)
	}
	results, _ = ix.search("dual weapon", overlayKindAll, nil)
	c.Equal(2, len(results))
	if len(results) == 2 {
		c.True(results[0].detail != results[1].detail)
	}
}
