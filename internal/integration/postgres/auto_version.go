package postgres

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var mismatchServerMajor = regexp.MustCompile(`(?m)^pg_dump: error: server version: ([0-9]+)\.[0-9]+[^\r\n]*; pg_dump version: [0-9]+\.[0-9]+`)

func isVersionMismatch(stderr string) bool {
	return strings.Contains(stderr, "pg_dump: error: aborting because of server version mismatch") && mismatchServerMajor.MatchString(stderr)
}

func installedMismatchVersion(stderr string, current PGVersion) (PGVersion, error) {
	return mismatchVersion(stderr, current, PGVersions)
}

func mismatchVersion(stderr string, current PGVersion, available []PGVersion) (PGVersion, error) {
	if !isVersionMismatch(stderr) {
		return PGVersion{}, fmt.Errorf("not a PostgreSQL version mismatch")
	}
	major := mismatchServerMajor.FindStringSubmatch(stderr)[1]
	var next PGVersion
	found := false
	for _, candidate := range available {
		if candidate.Value.Version == major {
			next, found = candidate, true
			break
		}
	}
	if !found {
		return PGVersion{}, fmt.Errorf("server requires pg_dump %s; this version is not supported by this build", major)
	}
	want, _ := strconv.Atoi(major)
	have, _ := strconv.Atoi(current.Value.Version)
	if want <= have {
		return PGVersion{}, fmt.Errorf("refusing automatic downgrade from pg_dump %s to %s", current.Value.Version, major)
	}
	info, err := os.Stat(next.Value.PGDump)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return PGVersion{}, fmt.Errorf("server requires pg_dump %s; matching executable is not installed", major)
	}
	return next, nil
}

type dumpCountingWriter struct {
	io.Writer
	written int64
}

func (w *dumpCountingWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	w.written += int64(n)
	return n, err
}
