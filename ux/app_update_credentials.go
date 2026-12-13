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
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/richardwilkes/toolbox/v2/errs"
	"github.com/richardwilkes/toolbox/v2/i18n"
	"github.com/richardwilkes/unison"
)

type updateCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

var loadUpdateCredentialsOnce sync.Once

func updateCredentialsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "GCS", "test-build-credentials.json")
}

func haveUpdateCredentials() bool {
	loadUpdateCredentialsOnce.Do(func() {
		data, err := os.ReadFile(updateCredentialsPath())
		if err == nil {
			var c updateCredentials
			if json.Unmarshal(data, &c) == nil {
				appDownloadCredentials.Lock()
				appDownloadCredentials.username, appDownloadCredentials.password = c.Username, c.Password
				appDownloadCredentials.Unlock()
			}
		}
	})
	appDownloadCredentials.RLock()
	defer appDownloadCredentials.RUnlock()
	return appDownloadCredentials.username != "" && appDownloadCredentials.password != ""
}

func askUpdateCredentials() bool {
	content := unison.NewPanel()
	content.SetLayout(&unison.FlexLayout{Columns: 1})
	label := unison.NewLabel()
	label.SetTitle(i18n.Text("Sign in to the test build download site. Credentials are saved unencrypted on this computer."))
	content.AddChild(label)
	content.AddChild(NewFieldLeadingLabel(i18n.Text("Username"), false))
	username := unison.NewField()
	username.SetMinimumTextWidthUsing("abcdefghijklmnopqrstuvwx")
	content.AddChild(username)
	content.AddChild(NewFieldLeadingLabel(i18n.Text("Password"), false))
	password := unison.NewField()
	password.ObscurementRune = '•'
	password.SetMinimumTextWidthUsing("abcdefghijklmnopqrstuvwx")
	content.AddChild(password)
	dialog, err := unison.NewDialog(nil, nil, content, []*unison.DialogButtonInfo{unison.NewCancelButtonInfo(), unison.NewOKButtonInfo()})
	if err != nil {
		reportUIError(i18n.Text("Unable to open sign in"), err)
		return false
	}
	if dialog.RunModal() != unison.ModalResponseOK || username.Text() == "" || password.Text() == "" {
		return false
	}
	c := updateCredentials{Username: username.Text(), Password: password.Text()}
	path := updateCredentialsPath()
	if path == "" {
		return false
	}
	data, err := json.Marshal(c) //nolint:gosec // The user is told these credentials are stored locally.
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o700)
	}
	if err == nil {
		err = os.WriteFile(path, data, 0o600)
	}
	if err != nil {
		reportUIError(i18n.Text("Unable to save sign in"), err)
		return false
	}
	appDownloadCredentials.Lock()
	appDownloadCredentials.username, appDownloadCredentials.password = c.Username, c.Password
	appDownloadCredentials.Unlock()
	return true
}

func clearUpdateCredentials() {
	appDownloadCredentials.Lock()
	appDownloadCredentials.username, appDownloadCredentials.password = "", ""
	appDownloadCredentials.Unlock()
	if path := updateCredentialsPath(); path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			errs.Log(err)
		}
	}
}
