// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// This Source Code Form is "Incompatible With Secondary Licenses", as
// defined by the Mozilla Public License, version 2.0.

// The Android activity hosts the same workspace as the desktop executable.

package main

/*
#cgo LDFLAGS: -ljnigraphics -llog
#include <stdlib.h>
#include <android/log.h>
*/
import "C"

import (
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/richardwilkes/gcs/v5/early"
	"github.com/richardwilkes/gcs/v5/model/gurps"
	"github.com/richardwilkes/gcs/v5/ux"
	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/toolbox/v2/xos"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/mod"
	"github.com/zeebo/xxh3"
)

const maxWorkspaceDimension = 1440

var (
	screen    *unison.HeadlessScreen
	lastFrame xxh3.Uint128
)

func main() {}

type androidLog struct{}

func (androidLog) Write(data []byte) (int, error) {
	message := C.CString(string(data))
	tag := C.CString("GCS")
	C.__android_log_write(C.ANDROID_LOG_INFO, tag, message)
	C.free(unsafe.Pointer(message))
	C.free(unsafe.Pointer(tag))
	return len(data), nil
}

//export gcsStart
func gcsStart(home *C.char, width, height C.int) C.int {
	if screen != nil && screen.Running() {
		return gcsResize(width, height)
	}
	workDir := C.GoString(home)
	slog.SetDefault(slog.New(slog.NewTextHandler(androidLog{}, nil)))
	for key, path := range map[string]string{
		"HOME":          workDir,
		"XDG_DATA_HOME": filepath.Join(workDir, "data"),
		"TMPDIR":        filepath.Join(workDir, "tmp"),
	} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			slog.Error("Creating application directory", "error", err)
			return 0
		}
		if err := os.Setenv(key, path); err != nil {
			slog.Error("Setting application directory", "error", err)
			return 0
		}
	}
	early.Configure()
	ux.LoadLanguageSetting()
	gurps.SettingsPath = filepath.Join(xos.AppDataDir(true), "gcs_prefs.json")
	ux.RegisterKnownFileTypes()
	if err := os.MkdirAll(filepath.Dir(gurps.SettingsPath), 0o700); err != nil {
		slog.Error("Creating settings directory", "error", err)
		return 0
	}
	settings := gurps.GlobalSettings()
	settings.WorkspaceFrame = nil
	options := ux.StartOptions(nil, ux.DefaultHeadlessGCSStartupConfig())
	options = append(options, unison.NoPlatformFileDialogs())
	var err error
	screen, err = unison.StartHeadless(unison.HeadlessConfig{
		Width: maxWorkspaceDimension, Height: maxWorkspaceDimension, SyncTimeout: 250 * time.Millisecond,
	}, options...)
	if err != nil {
		slog.Error("Starting workspace", "error", err)
		return 0
	}
	lastFrame = xxh3.Uint128{}
	return gcsResize(width, height)
}

//export gcsResize
func gcsResize(width, height C.int) C.int {
	if width < 1 || height < 1 || width > maxWorkspaceDimension || height > maxWorkspaceDimension {
		return 0
	}
	if !screen.Do(func() {
		bounds := geom.NewRect(0, 0, float32(width), float32(height))
		if display := unison.PrimaryDisplay(); display != nil {
			display.Frame = bounds
			display.Usable = bounds
		}
		ux.SetAndroidWorkspaceWidth(bounds.Width)
		ux.Workspace.Window.SetContentRect(bounds)
		for _, window := range unison.Windows() {
			if window != ux.Workspace.Window {
				window.EnsureOnDisplay()
			}
		}
	}) {
		return 0
	}
	return 1
}

//export gcsCopyFrame
func gcsCopyFrame(pixels unsafe.Pointer, width, height, stride, force C.int) C.int {
	if screen == nil || !screen.Running() {
		return -1
	}
	frame := screen.Capture()
	bounds := image.Rect(0, 0, int(width), int(height))
	if frame == nil || !bounds.In(frame.Bounds()) {
		return 0
	}
	var frameHash xxh3.Hasher
	rowBytes := int(width) * 4
	for y := range int(height) {
		offset := y * frame.Stride
		_, _ = frameHash.Write(frame.Pix[offset : offset+rowBytes])
	}
	hash := frameHash.Sum128()
	if force == 0 && hash == lastFrame {
		return 0
	}
	dst := unsafe.Slice((*byte)(pixels), int(stride)*int(height))
	for y := range int(height) {
		from := y * frame.Stride
		to := y * int(stride)
		copy(dst[to:to+rowBytes], frame.Pix[from:from+rowBytes])
	}
	lastFrame = hash
	return 1
}

//export gcsPointer
func gcsPointer(action C.int, x, y, dx, dy C.float, buttons, modifiers C.int) {
	if screen == nil {
		return
	}
	point := geom.NewPoint(float32(x), float32(y))
	mods := mod.Modifiers(modifiers)
	button := unison.ButtonLeft
	if buttons == 2 {
		button = unison.ButtonRight
	}
	switch action {
	case 0:
		screen.MouseMove(point, mods)
	case 1:
		screen.MouseDown(point, button, mods)
	case 2:
		screen.MouseUp(point, button, mods)
	case 3:
		screen.MouseDown(point, button, mods)
		screen.MouseUp(point, button, mods)
	case 4:
		screen.Wheel(point, geom.NewPoint(float32(dx), float32(dy)), mods)
	}
}

//export gcsKey
func gcsKey(code, modifiers C.int) {
	if screen != nil {
		screen.KeyPress(unison.KeyCode(code), mod.Modifiers(modifiers))
	}
}

//export gcsText
func gcsText(data *C.char, size C.int) {
	if screen != nil {
		screen.Type(C.GoStringN(data, size))
	}
}

//export gcsOpen
func gcsOpen(path *C.char) {
	if screen != nil {
		filePath := C.GoString(path)
		screen.Post(func() { ux.OpenFiles([]string{filePath}) })
	}
}

//export gcsExportSheet
func gcsExportSheet(path *C.char) C.int {
	if screen == nil {
		return 0
	}
	target := C.GoString(path)
	saved := false
	screen.Do(func() {
		sheet, ok := ux.ActiveDockable().(*ux.Sheet)
		if !ok {
			return
		}
		if err := sheet.Entity().Save(target); err != nil {
			slog.Warn("Exporting character sheet", "error", err)
			return
		}
		saved = true
	})
	if saved {
		return 1
	}
	return 0
}

//export gcsSaveSettings
func gcsSaveSettings() {
	if screen != nil {
		screen.Post(func() {
			if err := ux.SaveAndroidWorkspace(); err != nil {
				slog.Error("Saving settings", "error", err)
			}
		})
	}
}
