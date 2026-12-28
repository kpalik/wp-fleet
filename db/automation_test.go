package db

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestOperatorSelection(t *testing.T) {
	s, err := Init(filepath.Join(t.TempDir(), "test.db"), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	err = s.exec(`INSERT INTO clients VALUES(1,'lab');
 INSERT INTO ssh_identities VALUES('key',x'01','fake',1);
 INSERT INTO hosts(id,client_id,address,login,host_key,ssh_identity_ref,state) VALUES(1,1,'test.invalid','user','fake','key','verified');
 INSERT INTO sites(id,host_id,path,php_path,wp_path,launcher,last_seen,state,layout,uploads_path)
 VALUES(1,1,'/a','/php','/wp','direct',1,'active','classic',NULL),
 (2,1,'/b','/php','/wp','direct',1,'active','bedrock','/shared/uploads');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetAutomation(1, 1, false, true); err != nil {
		t.Fatal(err)
	}
	if s.SetAutomation(1, 1, true, true) != ErrPolicy {
		t.Fatal("stale policy accepted")
	}
	if s.SetAutomation(2, 1, true, true) != ErrPolicy {
		t.Fatal("bedrock update accepted")
	}
	if err = s.SetAutomation(2, 1, true, false); err != nil {
		t.Fatal(err)
	}
	raw, err := s.Sites()
	var rows []struct {
		Backup, Update bool
		Version        int
	}
	if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) != 2 || !rows[0].Update || rows[0].Backup || !rows[1].Backup || rows[1].Update || rows[1].Version != 2 {
		t.Fatal(string(raw), err)
	}
	if err = s.expect("SELECT count(*) FROM events WHERE step='automation'", "2"); err != nil {
		t.Fatal(err)
	}
	if s.SelectProfile(2, 2, true, false, "full") != ErrPolicy {
		t.Fatal("bedrock profile overridden")
	}
	if err = s.SelectProfile(1, 2, true, true, "media-themes"); err != nil {
		t.Fatal(err)
	}
	if err = s.expect("SELECT policy_version FROM sites WHERE id=1", "3"); err != nil {
		t.Fatal(err)
	}
	if err = s.expect("SELECT backup_profile FROM sites WHERE id=1", "media-themes"); err != nil {
		t.Fatal(err)
	}
}
