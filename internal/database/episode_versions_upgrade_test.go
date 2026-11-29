package database

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestEpisodeVersionsUpgradePreservesLinksAndMetadataTriggers(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/*.sql")
	for _, name := range names {
		if filepath.Base(name) >= "117_" {
			continue
		}
		body, readErr := fs.ReadFile(migrationFiles, name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	if err = migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO media_items(id,kind,tmdb_id,title) VALUES(1,'series',100,'Versioned show')`,
		`INSERT INTO series_details(media_id) VALUES(1)`,
		`INSERT INTO seasons(id,series_id,tmdb_id,number,title,overview,air_date,episode_count,loaded_at) VALUES(2,1,200,1,'Season 1','','',1,'loaded')`,
		`INSERT INTO episodes(id,season_id,tmdb_id,number,title,overview,air_date) VALUES(3,2,300,1,'Pilot','','')`,
		`INSERT INTO media_files(id,series_id,relative_path,size_bytes,sha256,probe_json,imported_at,origin) VALUES(10,1,'TV/Versioned/show-1080p.mkv',100,'first','{"width":1920,"height":1080}',1,'existing'),(11,1,'TV/Versioned/show-720p.mkv',80,'second','{"width":1280,"height":720}',2,'existing')`,
		`INSERT INTO episode_files(episode_id,media_file_id) VALUES(3,10)`,
		`INSERT INTO library_scans(id,kind,media_root,resolved_root,folder,state,created_at,updated_at) VALUES('scan','series','/media','/media','TV','completed',1,1)`,
		`INSERT INTO library_scan_files(id,scan_id,relative_path,size_bytes,mtime,file_identity,state,updated_at) VALUES('file','scan','TV/Versioned/show-720p.mkv',80,1,'1:2','review',1)`,
	} {
		if _, err = db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var linked int
	if err = db.QueryRow(`SELECT COUNT(*) FROM episode_files WHERE episode_id=3 AND media_file_id=10`).Scan(&linked); err != nil || linked != 1 {
		t.Fatalf("existing episode link was not preserved: %d %v", linked, err)
	}
	if _, err = db.Exec(`INSERT INTO episode_files(episode_id,media_file_id) VALUES(3,11)`); err != nil {
		t.Fatalf("a distinct episode version was rejected: %v", err)
	}
	if _, err = db.Exec(`INSERT INTO episode_files(episode_id,media_file_id) VALUES(3,11)`); err == nil {
		t.Fatal("the same episode/file pair was inserted twice")
	}
	var episodes int
	if err = db.QueryRow(`SELECT COUNT(*) FROM episodes WHERE id=3`).Scan(&episodes); err != nil || episodes != 1 {
		t.Fatalf("version links changed the canonical episode: %d %v", episodes, err)
	}
	if _, err = db.Exec(`DELETE FROM video_title_updates; UPDATE episodes SET title='Pilot corrected' WHERE id=3`); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM video_title_updates WHERE media_file_id IN (10,11)`).Scan(&linked); err != nil || linked != 2 {
		t.Fatalf("episode metadata did not refresh every version: %d %v", linked, err)
	}
	var allow, pending int
	var stage, keep string
	var episode int64
	if err = db.QueryRow(`SELECT allow_versions,deletion_pending,deletion_stage,deletion_keep_id,deletion_episode_id FROM library_scan_files WHERE id='file'`).Scan(&allow, &pending, &stage, &keep, &episode); err != nil || allow != 0 || pending != 0 || stage != "" || keep != "" || episode != 0 {
		t.Fatalf("scan defaults changed during upgrade: %d %d %q %q %d %v", allow, pending, stage, keep, episode, err)
	}
	if err = Migrate(ctx, db); err != nil {
		t.Fatalf("episode-version migration is not idempotent: %v", err)
	}
}
