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
	"context"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/richardwilkes/toolbox/v2/xio"
	"github.com/richardwilkes/unison/updater"
	"golang.org/x/net/html"
)

const appUpdateSite = "https://gcs-down.putput.download/"

var appDownloadCredentials struct {
	sync.RWMutex
	username, password string
}

type appUpdateTransport struct{}

func (appUpdateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "gcs-down.putput.download" {
		return nil, errors.New("unexpected update host")
	}
	req = req.Clone(req.Context())
	appDownloadCredentials.RLock()
	req.SetBasicAuth(appDownloadCredentials.username, appDownloadCredentials.password)
	appDownloadCredentials.RUnlock()
	rsp, err := http.DefaultTransport.RoundTrip(req)
	if err == nil && rsp.StatusCode == http.StatusUnauthorized {
		clearUpdateCredentials()
	}
	return rsp, err
}

var appUpdateHTTPClient = &http.Client{Transport: appUpdateTransport{}, Timeout: 30 * time.Minute}

var currentAppBuildRevision = appBuildRevision

func appBuildRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return revisionOfBuild(info)
}

func revisionOfBuild(info *debug.BuildInfo) string {
	var revision string
	for _, setting := range info.Settings {
		if setting.Key == "vcs.modified" && setting.Value == "true" {
			return ""
		}
		if setting.Key == "vcs.revision" {
			revision = setting.Value
		}
	}
	if len(revision) < 7 {
		return ""
	}
	return revision[:7]
}

func verifyUpdateExecutable(path, version string) error {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return fmt.Errorf("unable to read the downloaded build identity: %w", err)
	}
	if revisionOfBuild(info) != version {
		return errors.New("the downloaded executable has a different build identity")
	}
	return nil
}

var updateAssetPath = regexp.MustCompile(`^([0-9a-f]{7,40})/(gcs-(?:windows|macos|linux)-(?:amd64|arm64)(?:\.exe)?)$`)

func fetchTestBuilds(ctx context.Context) ([]updater.Release, error) {
	return fetchTestBuildsFrom(ctx, appUpdateHTTPClient, appUpdateSite, runtime.GOOS, runtime.GOARCH, currentAppBuildRevision())
}

func fetchTestBuildsFrom(ctx context.Context, client *http.Client, site, goos, arch, current string) ([]updater.Release, error) {
	if current == "" {
		return nil, errors.New("the current build has no clean revision")
	}
	platform := goos
	if goos == "darwin" {
		platform = "macos"
	}
	filename := "gcs-" + platform + "-" + arch
	if goos == "windows" {
		filename += ".exe"
	}
	data, err := updateGet(ctx, client, site, 2<<20)
	if err != nil {
		return nil, err
	}
	z := html.NewTokenizer(strings.NewReader(string(data)))
	var latest string
	foundCurrent := false
	for {
		token := z.Next()
		if token == html.ErrorToken {
			if errors.Is(z.Err(), io.EOF) {
				break
			}
			return nil, z.Err()
		}
		if token != html.StartTagToken {
			continue
		}
		tag := z.Token()
		if tag.Data != "a" {
			continue
		}
		for _, attr := range tag.Attr {
			if attr.Key != "href" {
				continue
			}
			match := updateAssetPath.FindStringSubmatch(attr.Val)
			if len(match) != 3 || match[2] != filename {
				continue
			}
			if latest == "" {
				latest = match[1]
			}
			if strings.HasPrefix(match[1], current) || strings.HasPrefix(current, match[1]) {
				foundCurrent = true
			}
		}
	}
	if latest == "" {
		return nil, errors.New("no build is available for this platform")
	}
	if strings.HasPrefix(latest, current) || strings.HasPrefix(current, latest) {
		return nil, nil
	}
	if !foundCurrent {
		return nil, errors.New("the current build is not listed on the update site")
	}
	base, err := url.Parse(site)
	if err != nil {
		return nil, err
	}
	sumsURL := base.ResolveReference(&url.URL{Path: latest + "/SHA256SUMS"}).String()
	sums, err := updateGet(ctx, client, sumsURL, 1<<20)
	if err != nil {
		return nil, err
	}
	var digest string
	for line := range strings.SplitSeq(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != filename {
			continue
		}
		if digest != "" {
			return nil, errors.New("duplicate checksum")
		}
		if len(fields[0]) != 64 {
			return nil, errors.New("invalid checksum")
		}
		if _, decodeErr := hex.DecodeString(fields[0]); decodeErr != nil {
			return nil, errors.New("invalid checksum")
		}
		digest = fields[0]
	}
	if digest == "" {
		return nil, errors.New("no checksum for this build")
	}
	assetURL := base.ResolveReference(&url.URL{Path: latest + "/" + filename}).String()
	return []updater.Release{{Version: latest[:7], Notes: "Test build " + latest, Assets: []updater.Asset{{Name: filename, URL: assetURL, SHA256: digest}}}}, nil
}

func updateGet(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, err
	}
	rsp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer xio.CloseIgnoringErrors(rsp.Body)
	if rsp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update site returned %s", rsp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(rsp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("update response too large")
	}
	return data, nil
}
