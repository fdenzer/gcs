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

	"github.com/richardwilkes/gcs/v5/model/fonts"
	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/toolbox/v2/i18n"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/align"
	"github.com/richardwilkes/unison/enums/behavior"
)

// overlayCellFactory makes the rows of the overlay's results: the name and kind of a result above where it is.
type overlayCellFactory struct {
	height float32
}

// CellHeight implements unison.CellFactory.
func (f *overlayCellFactory) CellHeight() float32 {
	return f.height
}

// CreateCell implements unison.CellFactory.
func (f *overlayCellFactory) CreateCell(_ unison.Paneler, element any, _ int, foreground, _ unison.Ink, _, _ bool,
) unison.Paneler {
	result, ok := element.(*overlayResult)
	if !ok {
		return unison.NewLabel()
	}
	cell := unison.NewPanel()
	cell.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: unison.StdHSpacing})
	cell.SetBorder(unison.NewEmptyBorder(geom.Insets{
		Top:    unison.StdVSpacing,
		Left:   unison.StdHSpacing,
		Bottom: unison.StdVSpacing,
		Right:  unison.StdHSpacing,
	}))
	nameText := result.name
	if result.detail != "" {
		nameText += " — " + result.detail
	}
	name := newFittedLabel(nameText, false)
	name.OnBackgroundInk = foreground
	name.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, MinSize: geom.NewSize(20, 0)})
	cell.AddChild(name)
	kind := unison.NewLabel()
	kind.OnBackgroundInk = foreground
	kind.Font = fonts.FieldSecondary
	kind.SetTitle(result.kindLabel())
	cell.AddChild(kind)
	source := newFittedLabel(result.sourcePath(), true)
	source.OnBackgroundInk = foreground
	source.Font = fonts.FieldSecondary
	source.SetLayoutData(&unison.FlexLayoutData{HSpan: 2, HAlign: align.Fill, HGrab: true, MinSize: geom.NewSize(20, 0)})
	cell.AddChild(source)
	return cell
}

// newFittedLabel returns a label that asks for no more width than it is given and, when its text doesn't fit, shortens
// it with an ellipsis: at the start when keepEnd is true, so that the end of a path stays visible, otherwise at the end.
func newFittedLabel(text string, keepEnd bool) *unison.Label {
	label := unison.NewLabel()
	label.SetTitle(text)
	label.SetSizer(func(hint geom.Size) (minSize, prefSize, maxSize geom.Size) {
		minSize, prefSize, maxSize = label.DefaultSizes(hint)
		minSize.Width, prefSize.Width = 0, 0
		return minSize, prefSize, maxSize
	})
	label.DrawCallback = func(canvas *unison.Canvas, _ geom.Rect) {
		rect := label.ContentRect(false)
		fitted := unison.NewText(fitText(label.Font, text, rect.Width, keepEnd), &label.TextDecoration)
		unison.DrawLabel(canvas, rect, label.HAlign, label.VAlign, label.Font, fitted, label.OnBackgroundInk,
			label.BackgroundInk, label.Drawable, label.Side, label.Gap, !label.Enabled())
	}
	return label
}

// fitText returns text, or as much of it as fits within width with an ellipsis in place of the rest.
func fitText(font unison.Font, text string, width float32, keepEnd bool) string {
	if font.SimpleWidth(text) <= width {
		return text
	}
	runes := []rune(text)
	candidate := func(keep int) string {
		if keepEnd {
			return "…" + string(runes[len(runes)-keep:])
		}
		return string(runes[:keep]) + "…"
	}
	lo, hi := 0, len(runes)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if font.SimpleWidth(candidate(mid)) <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return candidate(lo)
}

// overlayDetailsPane describes the selected result and offers what can be done with it.
type overlayDetailsPane struct {
	unison.Panel
	overlay    *libraryOverlay
	text       *unison.Markdown
	scroll     *unison.ScrollPanel
	refButton  *unison.Button
	addButton  *unison.Button
	editButton *unison.Button
	openButton *unison.Button
	current    *overlayResult
	pageRef    string
	highlight  string
}

func newOverlayDetailsPane(o *libraryOverlay) *overlayDetailsPane {
	p := &overlayDetailsPane{overlay: o}
	p.Self = p
	p.SetLayout(&unison.FlexLayout{
		Columns:  1,
		VSpacing: unison.StdVSpacing,
		HAlign:   align.Fill,
		VAlign:   align.Fill,
	})
	p.SetLayoutData(&unison.FlexLayoutData{
		HAlign:   align.Fill,
		VAlign:   align.Fill,
		HGrab:    true,
		VGrab:    true,
		SizeHint: geom.NewSize(380, 300),
		MinSize:  geom.NewSize(240, 120),
	})
	p.SetBorder(unison.NewLineBorder(unison.ThemeSurfaceEdge, geom.Size{}, geom.Insets{Left: 1}, false))

	p.text = unison.NewMarkdown(false)
	p.text.Accessibility.Name = i18n.Text("Details of the selected result")
	p.text.SetBorder(unison.NewEmptyBorder(unison.StdInsets()))
	p.scroll = unison.NewScrollPanel()
	p.scroll.SetContent(p.text, behavior.Fill, behavior.Fill)
	p.scroll.SetLayoutData(&unison.FlexLayoutData{
		HAlign:  align.Fill,
		VAlign:  align.Fill,
		HGrab:   true,
		VGrab:   true,
		MinSize: geom.NewSize(0, 80),
	})
	wrapMarkdownToView(p.scroll, p.text)
	p.AddChild(p.scroll)

	p.refButton = unison.NewButton()
	p.refButton.ClickCallback = func() { OpenPageReference(p.pageRef, p.highlight, nil) }
	p.refButton.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Start})
	p.AddChild(p.refButton)

	buttons := unison.NewPanel()
	buttons.SetLayout(&unison.FlexLayout{Columns: 3, HSpacing: unison.StdHSpacing})
	buttons.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.addButton = unison.NewButton()
	p.addButton.SetTitle(i18n.Text("Add to sheet"))
	p.addButton.Tooltip = newWrappedTooltip(i18n.Text("Add this to the character sheet or template in front, with whatever it holds. The library stays open."))
	p.addButton.ClickCallback = func() { o.addToSheet(p.current) }
	buttons.AddChild(p.addButton)
	p.editButton = unison.NewButton()
	p.editButton.SetTitle(i18n.Text("Edit…"))
	p.editButton.Tooltip = newWrappedTooltip(i18n.Text("Edit this item as a tab, in the User Library’s copy of its file, so library updates keep your changes."))
	p.editButton.ClickCallback = func() { o.editItem(p.current) }
	buttons.AddChild(p.editButton)
	p.openButton = unison.NewButton()
	p.openButton.SetTitle(i18n.Text("Open file"))
	p.openButton.Tooltip = newWrappedTooltip(i18n.Text("Open the whole file as a tab"))
	p.openButton.ClickCallback = func() { o.openFile(p.current) }
	buttons.AddChild(p.openButton)
	p.AddChild(buttons)

	p.show(nil)
	return p
}

// show describes the result, or invites the user to pick one when there is none.
func (p *overlayDetailsPane) show(result *overlayResult) {
	p.current = result
	p.pageRef, p.highlight = "", ""
	p.refButton.Hidden = true
	p.addButton.SetEnabled(false)
	p.editButton.SetEnabled(false)
	p.openButton.SetEnabled(result != nil)
	var content string
	switch {
	case result == nil:
		content = i18n.Text("Select a result to read about it here.")
	case result.isFile():
		content = strings.Join([]string{
			"## " + escapeOverlayText(result.name),
			escapeOverlayText(result.file.kindTitle),
			escapeOverlayText(result.sourcePath()),
		}, "\n\n")
	default:
		content = p.describeItem(result)
	}
	p.text.SetContent(content, 0)
	rewrapMarkdownToView(p.scroll, p.text)
	p.scroll.SetPosition(0, 0)
	p.MarkForLayoutRecursively()
	p.MarkForRedraw()
}

// describeItem reads the item's file and returns the Markdown that describes the item, enabling the buttons that apply.
func (p *overlayDetailsPane) describeItem(result *overlayResult) string {
	parts := []string{
		"## " + escapeOverlayText(result.name), escapeOverlayText(result.kindLabel()),
		escapeOverlayText(result.sourcePath()),
	}
	doc, err := p.overlay.document(result)
	if err != nil {
		return strings.Join(append(parts, escapeOverlayText(i18n.Text("This file could not be read."))), "\n\n")
	}
	details, ok := doc.details(result.id)
	if !ok {
		return strings.Join(append(parts, escapeOverlayText(i18n.Text("This item is no longer in its file."))), "\n\n")
	}
	p.addButton.SetEnabled(doc.canAdd(result.id))
	p.editButton.SetEnabled(true)
	if details.children > 0 {
		parts = append(parts, escapeOverlayText(i18n.Text("Holds %d items, which are added with it.",
			details.children)))
	}
	if details.notes != "" {
		parts = append(parts, escapeOverlayText(details.notes))
	}
	if len(details.tags) != 0 {
		parts = append(parts, escapeOverlayText(i18n.Text("Tags: %s", strings.Join(details.tags, ", "))))
	}
	for _, value := range details.values {
		parts = append(parts, escapeOverlayText(value[0]+": "+value[1]))
	}
	if details.pageRef != "" {
		p.pageRef, p.highlight = details.pageRef, details.highlight
		p.refButton.SetTitle(i18n.Text("Open reference %s", details.pageRef))
		p.refButton.Hidden = false
	}
	return strings.Join(parts, "\n\n")
}

// escapeOverlayText escapes the text so that Markdown shows it as written.
func escapeOverlayText(text string) string {
	return strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "#", "\\#", "<", "&lt;",
		">", "&gt;", "`", "\\`").Replace(text)
}
