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
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"strings"
	"testing"
)

func TestFetchTestBuilds(t *testing.T) {
	digest := strings.Repeat("a", 64)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<a href="ccccccc/gcs-android-arm64.apk">Android</a><a href="bbbbbbb1/gcs-linux-amd64">new</a><a href="aaaaaaa/gcs-linux-amd64">old</a>`)
	})
	mux.HandleFunc("/bbbbbbb1/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintf(w, "%s  gcs-linux-amd64\n", digest) })
	server := httptest.NewServer(mux)
	defer server.Close()
	tests := []struct {
		name, current string
		wantErr       bool
		wantVersion   string
	}{
		{"newer build", "aaaaaaa", false, "bbbbbbb"},
		{"already current", "bbbbbbb", false, ""},
		{"unknown current build", "ddddddd", true, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			releases, err := fetchTestBuildsFrom(context.Background(), server.Client(), server.URL+"/", "linux", "amd64", tc.current)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v", err)
			}
			if tc.wantVersion == "" {
				if len(releases) != 0 {
					t.Fatalf("unexpected releases: %v", releases)
				}
				return
			}
			if len(releases) != 1 || releases[0].Version != tc.wantVersion || len(releases[0].Assets) != 1 || releases[0].Assets[0].SHA256 != digest || releases[0].Assets[0].URL != server.URL+"/bbbbbbb1/gcs-linux-amd64" {
				t.Fatalf("unexpected releases: %+v", releases)
			}
		})
	}
}

func TestFetchTestBuildsRejectsMissingChecksum(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			fmt.Fprint(w, `<a href="bbbbbbb/gcs-linux-amd64">new</a><a href="aaaaaaa/gcs-linux-amd64">old</a>`)
			return
		}
		fmt.Fprint(w, "not a checksum")
	}))
	defer server.Close()
	if _, err := fetchTestBuildsFrom(context.Background(), server.Client(), server.URL+"/", "linux", "amd64", "aaaaaaa"); err == nil {
		t.Fatal("missing checksum accepted")
	}
}

func TestRevisionOfBuild(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings []debug.BuildSetting
		want     string
	}{
		{"clean", []debug.BuildSetting{{Key: "vcs.revision", Value: "abcdef012345"}, {Key: "vcs.modified", Value: "false"}}, "abcdef0"},
		{"dirty", []debug.BuildSetting{{Key: "vcs.revision", Value: "abcdef012345"}, {Key: "vcs.modified", Value: "true"}}, ""},
		{"missing revision", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := revisionOfBuild(&debug.BuildInfo{Settings: tc.settings}); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
