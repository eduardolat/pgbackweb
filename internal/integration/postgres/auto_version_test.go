package postgres

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const mismatch16 = "pg_dump: error: server version: 16.16; pg_dump version: 13.23 (Debian)\npg_dump: error: aborting because of server version mismatch\n"

func fakeDump(t *testing.T, major, script string) PGVersion {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake pg_dump uses a POSIX shell")
	}
	p := filepath.Join(t.TempDir(), "pg_dump")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	return PGVersion{version{Version: major, PGDump: p}}
}

func TestDumpAutoVersionRetry(t *testing.T) {
	for _, tc := range []struct {
		name, first, second, want, errPart string
		resolves, callbacks                int
	}{
		{"mismatch retries once", "printf '%s' '" + mismatch16 + "' >&2; exit 1", "printf 'valid SQL'", "valid SQL", "", 1, 1},
		{"normal success", "printf 'valid SQL'", "exit 1", "valid SQL", "", 0, 0},
		{"auth error never retries", "echo 'password authentication failed' >&2; exit 1", "printf 'wrong'", "", "password authentication failed", 0, 0},
		{"network error never retries", "echo 'connection refused' >&2; exit 1", "printf 'wrong'", "", "connection refused", 0, 0},
		{"partial dump never retries", "printf 'partial SQL'; printf '%s' '" + mismatch16 + "' >&2; exit 1", "printf 'wrong'", "partial SQL", "version mismatch", 0, 0},
		{"retry failure remains failure", "printf '%s' '" + mismatch16 + "' >&2; exit 1", "printf '%s' '" + mismatch16 + "' >&2; exit 1", "", "version mismatch", 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, next := fakeDump(t, "13", tc.first), fakeDump(t, "16", tc.second)
			resolves, callbacks := 0, 0
			r := dumpWithVersionResolver(first, "test-db", func(stderr string, old PGVersion) (PGVersion, error) {
				resolves++
				if !isVersionMismatch(stderr) || old.Value.Version != "13" {
					t.Fatal("wrong mismatch")
				}
				return next, nil
			}, DumpParams{OnVersionChange: func(v string) {
				callbacks++
				if v != "16" {
					t.Error(v)
				}
			}})
			data, err := io.ReadAll(r)
			if string(data) != tc.want || resolves != tc.resolves || callbacks != tc.callbacks {
				t.Fatalf("data=%q resolves=%d callbacks=%d", data, resolves, callbacks)
			}
			if tc.errPart == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.errPart) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestDumpAutoVersionUnavailable(t *testing.T) {
	first := fakeDump(t, "13", "printf '%s' '"+mismatch16+"' >&2; exit 1")
	r := dumpWithVersionResolver(first, "test-db", func(string, PGVersion) (PGVersion, error) { return PGVersion{}, fmt.Errorf("not installed") }, DumpParams{OnVersionChange: func(string) { t.Error("saved failed version") }})
	_, err := io.ReadAll(r)
	if err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatal(err)
	}
}

func TestVersionMismatchSelection(t *testing.T) {
	for _, text := range []string{"password authentication failed", "server version mismatch", strings.ReplaceAll(mismatch16, "pg_dump: error: aborting because of server version mismatch", "")} {
		if isVersionMismatch(text) {
			t.Fatalf("false positive: %q", text)
		}
	}
	if !isVersionMismatch(mismatch16) {
		t.Fatal("missed mismatch")
	}
	if _, err := installedMismatchVersion(strings.Replace(mismatch16, "16.16", "19.1", 1), PG13); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unsupported version: %v", err)
	}
	if _, err := installedMismatchVersion(mismatch16, PG17); err == nil || !strings.Contains(err.Error(), "downgrade") {
		t.Fatalf("downgrade: %v", err)
	}
	next, err := mismatchVersion(mismatch16, PG13, []PGVersion{fakeDump(t, "16", "exit 0")})
	if err != nil || next.Value.Version != "16" {
		t.Fatalf("installed selection: %v", err)
	}
}
