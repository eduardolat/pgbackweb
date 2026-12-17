package executions

import (
	"archive/zip"
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eduardolat/pgbackweb/internal/config"
	"github.com/eduardolat/pgbackweb/internal/database/dbgen"
	"github.com/eduardolat/pgbackweb/internal/integration"
	"github.com/eduardolat/pgbackweb/internal/service/webhooks"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

// PBW_TEST_POSTGRES_URI must point to a disposable database with migrations applied.
func autoVersionTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	uri := os.Getenv("PBW_TEST_POSTGRES_URI")
	if uri == "" {
		t.Skip("set PBW_TEST_POSTGRES_URI to run PostgreSQL integration tests")
	}
	db, err := sql.Open("postgres", uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, uri
}

func TestAutoUpdateDatabasePGVersionPreservesEdits(t *testing.T) {
	db, _ := autoVersionTestDB(t)
	for _, kind := range []string{"unchanged", "version", "connection", "backup target"} {
		t.Run(kind, func(t *testing.T) {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			ctx := context.Background()
			did, bid := uuid.New(), uuid.New()
			for _, stmt := range []string{
				"CREATE TEMP TABLE databases(id UUID PRIMARY KEY,pg_version TEXT,connection_string BYTEA) ON COMMIT DROP",
				"CREATE TEMP TABLE backups(id UUID PRIMARY KEY,database_id UUID) ON COMMIT DROP",
			} {
				if _, err := tx.Exec(stmt); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := tx.Exec("INSERT INTO databases VALUES($1,'13',pgp_sym_encrypt('test-uri','test-key'))", did); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec("INSERT INTO backups VALUES($1,$2)", bid, did); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "version":
				_, err = tx.Exec("UPDATE databases SET pg_version='17'")
			case "connection":
				_, err = tx.Exec("UPDATE databases SET connection_string=pgp_sym_encrypt('edited-uri','test-key')")
			case "backup target":
				_, err = tx.Exec("UPDATE backups SET database_id=$1", uuid.New())
			}
			if err != nil {
				t.Fatal(err)
			}
			s := &Service{dbgen: dbgen.New(tx)}
			changed, err := s.autoUpdateDatabasePGVersion(ctx, dbgen.ExecutionsServiceAutoUpdateDatabasePGVersionParams{
				DatabaseID: did, BackupID: bid, OldVersion: "13", NewVersion: "16", ConnectionString: "test-uri", EncryptionKey: "test-key",
			})
			if err != nil || changed != (kind == "unchanged") {
				t.Fatalf("changed=%v error=%v", changed, err)
			}
			var version string
			if err := tx.QueryRow("SELECT pg_version FROM databases").Scan(&version); err != nil {
				t.Fatal(err)
			}
			want := "13"
			if kind == "unchanged" {
				want = "16"
			}
			if kind == "version" {
				want = "17"
			}
			if version != want {
				t.Fatalf("version=%s want=%s", version, want)
			}
		})
	}
}

func TestRunExecutionAutoVersionIntegration(t *testing.T) {
	db, uri := autoVersionTestDB(t)
	ctx := context.Background()
	var serverMajor string
	if err := db.QueryRow("SELECT (current_setting('server_version_num')::integer / 10000)::text").Scan(&serverMajor); err != nil {
		t.Fatal(err)
	}
	if serverMajor == "13" {
		t.Skip("requires a server newer than pg_dump 13")
	}
	ints := integration.New()
	if _, err := ints.PGClient.ParseVersion(serverMajor); err != nil {
		t.Skip("server major is not supported by this build")
	}
	did, bid := uuid.New(), uuid.New()
	key := "auto-version-integration-test-key"
	if _, err := db.Exec("INSERT INTO databases(id,name,pg_version,connection_string) VALUES($1,$2,'13',pgp_sym_encrypt($3,$4))", did, "auto-version-"+did.String(), uri, key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DELETE FROM databases WHERE id=$1", did) })
	dir := "auto-version-test-" + bid.String()
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Join("/backups", dir)) })
	if _, err := db.Exec("INSERT INTO backups(id,database_id,is_local,name,cron_expression,time_zone,dest_dir) VALUES($1,$2,true,'auto-version test','0 0 * * *','UTC',$3)", bid, did, dir); err != nil {
		t.Fatal(err)
	}
	q := dbgen.New(db)
	s := New(config.Env{PBW_ENCRYPTION_KEY: key}, q, ints, webhooks.New(q))
	for run := 1; run <= 2; run++ {
		if err := s.RunExecution(ctx, bid); err != nil {
			t.Fatal(err)
		}
		var count int
		var status, path, version string
		if err := db.QueryRow("SELECT count(*) FROM executions WHERE backup_id=$1", bid).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow("SELECT status,path FROM executions WHERE backup_id=$1 ORDER BY started_at DESC LIMIT 1", bid).Scan(&status, &path); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow("SELECT pg_version FROM databases WHERE id=$1", did).Scan(&version); err != nil {
			t.Fatal(err)
		}
		if count != run || status != "success" || version != serverMajor {
			t.Fatalf("run=%d executions=%d status=%s version=%s", run, count, status, version)
		}
		z, err := zip.OpenReader(ints.StorageClient.LocalGetFullPath(path))
		if err != nil {
			t.Fatal(err)
		}
		if len(z.File) != 1 || z.File[0].Name != "dump.sql" {
			_ = z.Close()
			t.Fatal("unexpected ZIP entries")
		}
		f, err := z.File[0].Open()
		if err != nil {
			_ = z.Close()
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		_ = f.Close()
		_ = z.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "Dumped by pg_dump version "+serverMajor+".") {
			t.Fatal("wrong pg_dump major in SQL header")
		}
	}
}
