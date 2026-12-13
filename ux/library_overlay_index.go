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
	"cmp"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/model/library"
	"github.com/richardwilkes/toolbox/v2/i18n"
	"github.com/richardwilkes/toolbox/v2/tid"
)

// The kinds the library overlay's Kind filter offers beyond the library list types, which go by their own keys.
const (
	overlayKindAll       = ""
	overlayKindTemplates = "overlay.templates"
	overlayKindSheets    = "overlay.sheets"
	overlayKindOther     = "overlay.other"
)

// maxOverlayResults is the most results the overlay lists; the status line says how many more there were.
const maxOverlayResults = 300

// overlayFile is a file of a library, as the overlay searches and lists them: any file at all, so that templates,
// characters and the rest can be opened from it too.
type overlayFile struct {
	libraryFilterFile
	kindKey   string
	kindTitle string
}

// overlayResult is one thing the overlay lists: a file, when id is empty, or an item within a list file.
type overlayResult struct {
	file       overlayFile
	id         tid.TID
	name       string
	detail     string
	itemKind   string // What the item is, such as "Trait"; empty for a file
	breadcrumb string // The names of the containers above an item, from the top down
	text       string // What a query is matched against, lowercased
	rank       int
}

// isFile returns true if the result is a file rather than an item within one.
func (r *overlayResult) isFile() bool {
	return r.id == ""
}

// kindLabel returns what to tell the user the result is.
func (r *overlayResult) kindLabel() string {
	if r.isFile() {
		return r.file.kindTitle
	}
	return r.itemKind
}

// sourcePath returns where the result is: its library, its file and, for an item, the containers above it.
func (r *overlayResult) sourcePath() string {
	var parts []string
	parts = append(parts, r.file.libTitle)
	if dir := path.Dir(r.file.Path); dir != "." {
		parts = append(parts, strings.Split(dir, "/")...)
	}
	parts = append(parts, path.Base(r.file.Path))
	if r.breadcrumb != "" {
		parts = append(parts, r.breadcrumb)
	}
	return strings.Join(parts, " / ")
}

// overlayIndexedFile is what the overlay knows of the items within one list file, valid for as long as the file keeps
// the modification time and size it had when it was read.
type overlayIndexedFile struct {
	modTime time.Time
	size    int64
	items   []navigatorSearchEntry
}

// overlayIndex is the files of the libraries and the items within those that are list files.
type overlayIndex struct {
	files []overlayFile
	items map[string]*overlayIndexedFile // By the file's full path
}

// overlayKinds returns the title the overlay's Kind filter gives each key, in the order they are offered.
func overlayKinds() []struct{ key, title string } {
	var kinds []struct{ key, title string }
	for _, kind := range libraryFilterKinds() {
		kinds = append(kinds, struct{ key, title string }{kind.key, kind.title})
	}
	return append(kinds,
		struct{ key, title string }{overlayKindTemplates, i18n.Text("Templates")},
		struct{ key, title string }{overlayKindSheets, i18n.Text("Characters")},
		struct{ key, title string }{overlayKindOther, i18n.Text("Other files")},
	)
}

// listOverlayFiles returns the files of every library in the listing, in listing order by library and natural path
// order within one. Libraries no longer registered are skipped.
func listOverlayFiles(listing *navigatorListing, libs *library.Libraries) []overlayFile {
	if listing == nil {
		return nil
	}
	byExt := make(map[string]struct{ key, title string })
	for _, kind := range libraryFilterKinds() {
		byExt[strings.ToLower(kind.ext)] = struct{ key, title string }{kind.key, kind.title}
	}
	byExt[strings.ToLower(gurps.TemplatesExt)] = struct{ key, title string }{overlayKindTemplates, i18n.Text("Template")}
	byExt[strings.ToLower(gurps.SheetExt)] = struct{ key, title string }{overlayKindSheets, i18n.Text("Character")}
	var files []overlayFile
	for _, one := range listing.libraries {
		lib := one.library
		if libs.Lookup(lib.Key()) != lib {
			continue
		}
		title := lib.Data().Title
		root := lib.Path(false)
		start := len(files)
		var walk func(entries []*navigatorEntry)
		walk = func(entries []*navigatorEntry) {
			for _, entry := range entries {
				if entry.isDir {
					walk(entry.entries)
					continue
				}
				kind, ok := byExt[strings.ToLower(path.Ext(entry.path))]
				if !ok {
					kind.key, kind.title = overlayKindOther, i18n.Text("File")
				}
				files = append(files, overlayFile{
					Library: lib.Key(), Path: entry.path,
					libTitle:  title,
					fullPath:  filepath.Join(root, filepath.FromSlash(entry.path)),
					kindKey:   kind.key,
					kindTitle: kind.title,
				})
			}
		}
		walk(one.entries)
		slices.SortStableFunc(files[start:], func(a, b overlayFile) int {
			return cmp.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path))
		})
	}
	return files
}

// isListKind returns true if the key is that of a library list type, whose files hold items.
func isListKind(key string) bool {
	return key != overlayKindTemplates && key != overlayKindSheets && key != overlayKindOther
}

// buildOverlayIndex reads the items of the list files, reusing what previous holds for a file that hasn't changed since,
// and returns what it knows of each. It reads on several goroutines and stops early, leaving the rest out, once
// canceled says to. It may be called on any goroutine.
func buildOverlayIndex(files []overlayFile, previous map[string]*overlayIndexedFile,
	canceled func() bool,
) map[string]*overlayIndexedFile {
	result := make(map[string]*overlayIndexedFile, len(files))
	var lock sync.Mutex
	jobs := make(chan *overlayFile)
	var wg sync.WaitGroup
	for range max(1, min(runtime.NumCPU(), 4)) {
		wg.Go(func() {
			for file := range jobs {
				if canceled() {
					continue
				}
				indexed := readOverlayFile(file.fullPath, previous[file.fullPath])
				lock.Lock()
				result[file.fullPath] = indexed
				lock.Unlock()
			}
		})
	}
	for i := range files {
		if isListKind(files[i].kindKey) {
			jobs <- &files[i]
		}
	}
	close(jobs)
	wg.Wait()
	return result
}

// readOverlayFile returns what the file at the path holds, which is what was known before when the file hasn't changed
// since.
func readOverlayFile(fullPath string, known *overlayIndexedFile) *overlayIndexedFile {
	fi, err := os.Stat(fullPath)
	if err != nil {
		return &overlayIndexedFile{}
	}
	if known != nil && known.size == fi.Size() && known.modTime.Equal(fi.ModTime()) {
		return known
	}
	entry := loadContentCacheEntry(fullPath)
	return &overlayIndexedFile{modTime: fi.ModTime(), size: fi.Size(), items: entry.items}
}

// search returns the files and items matching the query that the kind and source admit, best first, and how many
// matched in all, which may be more than were returned. Every word of the query must be found; an item is found by its
// name, notes, tags and page reference, and also by the file and library it is in, though never by those alone. A
// query with no words lists the files the kind and source admit.
func (ix *overlayIndex) search(query, kindKey string, source *gurps.LibrarySourceSet) (results []*overlayResult, total int) {
	words := strings.Fields(strings.ToLower(query))
	full := strings.ToLower(strings.TrimSpace(query))
	for i := range ix.files {
		file := &ix.files[i]
		if (kindKey != overlayKindAll && file.kindKey != kindKey) || !source.Covers(file.LibraryFile) {
			continue
		}
		hay := strings.ToLower(file.libTitle + "\n" + file.Path)
		name := strings.TrimSuffix(path.Base(file.Path), path.Ext(file.Path))
		if len(words) == 0 || containsAll(hay, words) {
			total++
			if len(results) < maxOverlayResults*2 {
				rank := 4
				if strings.Contains(strings.ToLower(name), full) {
					rank = 3
				}
				results = append(results, &overlayResult{file: *file, name: name, text: hay, rank: rank})
			}
		}
		if len(words) == 0 {
			continue
		}
		indexed := ix.items[file.fullPath]
		if indexed == nil {
			continue
		}
		for _, item := range indexed.items {
			context := item.text + "\n" + hay + "\n" + strings.ToLower(item.breadcrumb)
			matched := containsAny(item.text, words) && containsAll(context, words)
			fuzzyRank := 0
			if !matched {
				fuzzyRank = overlayFuzzyTextRank(item.text, words)
				if fuzzyRank == 0 {
					continue
				}
			}
			total++
			if len(results) >= maxOverlayResults*2 {
				continue
			}
			rank := 2
			lower := strings.ToLower(item.name)
			switch {
			case lower == full:
				rank = 0
			case strings.HasPrefix(lower, full):
				rank = 1
			case fuzzyRank > 0:
				rank = 2 + fuzzyRank
			}
			results = append(results, &overlayResult{
				file: *file, id: item.id, name: item.name, itemKind: item.kind, detail: item.detail, breadcrumb: item.breadcrumb,
				text: item.text, rank: rank,
			})
		}
	}
	slices.SortStableFunc(results, func(a, b *overlayResult) int { return cmp.Compare(a.rank, b.rank) })
	if len(results) > maxOverlayResults {
		results = results[:maxOverlayResults]
	}
	return results, total
}

// overlayFuzzyTextRank reports a low-priority match when each query word is close to a searchable text word.
func overlayFuzzyTextRank(text string, queryWords []string) int {
	textWords := strings.Fields(text)
	if len(textWords) == 0 || len(queryWords) == 0 {
		return 0
	}
	for _, queryWord := range queryWords {
		best := 0.0
		for _, textWord := range textWords {
			score := overlayNormalizedSimilarity(queryWord, textWord)
			if score > best {
				best = score
			}
		}
		if best < 0.72 {
			return 0
		}
	}
	return 1
}

func overlayNormalizedSimilarity(left, right string) float64 {
	if left == right {
		return 1
	}
	leftRunes, rightRunes := []rune(left), []rune(right)
	if len(leftRunes) == 0 || len(rightRunes) == 0 {
		return 0
	}
	previous, current := make([]int, len(rightRunes)+1), make([]int, len(rightRunes)+1)
	for j := range previous {
		previous[j] = j
	}
	for i, leftRune := range leftRunes {
		current[0] = i + 1
		for j, rightRune := range rightRunes {
			cost := 0
			if leftRune != rightRune {
				cost = 1
			}
			current[j+1] = min(current[j]+1, previous[j+1]+1, previous[j]+cost)
		}
		previous, current = current, previous
	}
	return 1 - float64(previous[len(rightRunes)])/float64(max(len(leftRunes), len(rightRunes)))
}

func containsAll(text string, words []string) bool {
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func containsAny(text string, words []string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}
