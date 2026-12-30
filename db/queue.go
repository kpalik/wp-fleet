package db

import (
	"encoding/json"
	"fmt"
	"strconv"
	"wp-fleet/internal/backup"
)

type Execution struct {
	Recipient string   `json:"recipient"`
	Health    string   `json:"health"`
	Marker    string   `json:"marker"`
	Selection string   `json:"selection,omitempty"`
	Excluded  []string `json:"excluded"`
	Approved  []string `json:"approved"`
	Night     bool     `json:"night"`
}

func (s *Store) Execution(id int64) (json.RawMessage, error) {
	q, e := s.scalar(fmt.Sprintf("SELECT json_object('recipient',recipient,'health',health_url,'marker',marker,'selection',selection,'excluded',json(excluded),'approved',json(approved),'night',json(CASE night WHEN 1 THEN 'true' ELSE 'false' END)) FROM execution WHERE site_id=%d", id))
	if q == "" {
		q = "{}"
	}
	return json.RawMessage(q), e
}
func (s *Store) Enable(id, version int64, b, u bool, profile string, hours int, x Execution) error {
	if x.Selection == "" {
		x.Selection = "include"
	}
	if x.Approved == nil {
		x.Approved = []string{}
	}
	if x.Excluded == nil {
		x.Excluded = []string{}
	}
	excluded, _ := json.Marshal(x.Excluded)
	data, _ := json.Marshal(x.Approved)
	night := 0
	if x.Night {
		night = 1
	}
	return s.transaction(func() error {
		if err := s.configure(id, version, b, u, profile, hours); err != nil {
			return err
		}
		if !b && !u {
			return nil
		}
		if x.Recipient == "" {
			return ErrPolicy
		}
		return s.exec(fmt.Sprintf(`INSERT INTO execution(site_id,recipient,health_url,marker,approved,night,selection,excluded) VALUES(%d,%s,%s,%s,%s,%d,%s,%s)
 ON CONFLICT(site_id) DO UPDATE SET recipient=excluded.recipient,health_url=excluded.health_url,marker=excluded.marker,approved=excluded.approved,selection=excluded.selection,excluded=excluded.excluded,night=excluded.night,security_due=0;
 UPDATE sites SET policy_version=%d WHERE id=%d;
 UPDATE jobs SET status='cancelled',finished_at=unixepoch() WHERE site_id=%d AND status='queued' AND policy_version IS NOT NULL`, id, lit(x.Recipient), lit(x.Health), lit(x.Marker), lit(string(data)), night, lit(x.Selection), lit(string(excluded)), version+1, id, id))
	})
}

func (s *Store) Recover() error {
	return s.exec(`UPDATE jobs SET status=CASE action WHEN 'inventory' THEN 'cancelled' ELSE 'unknown' END,finished_at=unixepoch(),lease_until=NULL WHERE status='running' AND policy_version IS NOT NULL`)
}
func (s *Store) Enqueue() error {
	return s.transaction(func() error {
		return s.exec(`
 INSERT INTO events(job_id,at,actor,step,outcome,code) SELECT id,unixepoch(),'scheduler','expire','skipped','manual_timeout'
 FROM jobs WHERE actor='operator' AND status='queued' AND due_at<unixepoch()-900 AND id IN (SELECT job_id FROM manual_runs);
 UPDATE jobs SET status='cancelled',finished_at=unixepoch() WHERE actor='operator' AND status='queued' AND due_at<unixepoch()-900 AND id IN (SELECT job_id FROM manual_runs);
 INSERT OR IGNORE INTO jobs(request_id,host_id,site_id,action,actor,due_at,policy_version)
 SELECT 'plan-'||d.site_id||'-'||d.action||'-'||d.next_due||'-'||d.policy_version,d.host_id,d.site_id,d.action,'scheduler',d.next_due,d.policy_version
 FROM due_automation d JOIN site_check c ON c.site_id=d.site_id AND c.reason='ready' JOIN execution e ON e.site_id=d.site_id
 WHERE NOT EXISTS(SELECT 1 FROM jobs WHERE site_id=d.site_id AND action=d.action AND status IN ('queued','running','unknown'))
 ORDER BY d.action;
 UPDATE schedules SET next_due=unixepoch()+interval_hours*3600 WHERE id IN (SELECT schedule_id FROM due_automation d JOIN site_check c ON c.site_id=d.site_id AND c.reason='ready') AND interval_hours IS NOT NULL;
 INSERT OR IGNORE INTO jobs(request_id,host_id,site_id,action,actor,due_at,policy_version)
 SELECT 'security-'||e.site_id||'-'||unixepoch()/3600||'-'||e.policy_version,e.host_id,e.site_id,'update','scheduler',unixepoch(),e.policy_version
 FROM eligible_actions e JOIN site_check c ON c.site_id=e.site_id AND c.reason='ready' JOIN execution x ON x.site_id=e.site_id
 WHERE e.maintenance=1 AND x.security_due<=unixepoch() AND NOT EXISTS(SELECT 1 FROM jobs WHERE site_id=e.site_id AND action='update' AND status IN ('queued','running','unknown'));
 UPDATE execution SET security_due=unixepoch()+3600 WHERE security_due<=unixepoch() AND site_id IN (SELECT e.site_id FROM eligible_actions e JOIN site_check c ON c.site_id=e.site_id AND c.reason='ready' WHERE maintenance=1);
 `)
	})
}

type Work struct {
	ID, Site, Version                                             int64
	Actor, Action, Layout, Path, WP, PHP, Launcher, Profile, Home string
	Host                                                          Monitor
	Execution
}

func (s *Store) Claim() (Work, []byte, error) {
	var w Work
	var key []byte
	err := s.transaction(func() error {
		raw, err := s.scalar(`SELECT json_object('id',j.id,'site',j.site_id,'version',j.policy_version,'action',j.action,'actor',j.actor,
 'home',(SELECT home FROM site_details WHERE site_id=s.id),'layout',s.layout,'path',s.path,'wp',s.wp_path,'php',s.php_path,'launcher',s.launcher,'profile',CASE j.action WHEN 'update' THEN 'full' ELSE x.profile END,
 'host',json_object('id',h.id,'address',h.address,'port',h.port,'login',h.login,'host_key',h.host_key),
 'recipient',x.recipient,'health',x.health_url,'marker',x.marker,'selection',x.selection,'excluded',json(x.excluded),'approved',json(x.approved),'night',json(CASE x.night WHEN 1 THEN 'true' ELSE 'false' END))
 FROM jobs j JOIN sites s ON j.site_id=s.id JOIN hosts h ON s.host_id=h.id JOIN run_settings x ON x.job_id=j.id
 JOIN eligible_actions e ON e.site_id=s.id AND e.policy_version=j.policy_version
 JOIN site_check c ON c.site_id=s.id AND c.reason='ready'
 WHERE j.status='queued' AND j.due_at<=unixepoch() AND j.actor IN ('scheduler','operator') AND (j.actor='scheduler' OR j.due_at>=unixepoch()-900)
 AND NOT EXISTS(SELECT 1 FROM jobs j2 WHERE j2.host_id=j.host_id AND j2.status IN ('running','unknown'))
 ORDER BY j.actor='operator' DESC,j.due_at,j.id LIMIT 1`)
		if err != nil || raw == "" {
			return err
		}
		if err = json.Unmarshal([]byte(raw), &w); err != nil {
			return err
		}
		key, err = s.identityBytes(w.Host.ID)
		if err != nil {
			return err
		}
		return s.exec(fmt.Sprintf("UPDATE jobs SET status='running',started_at=unixepoch(),lease_until=unixepoch()+7200 WHERE id=%d", w.ID))
	})
	return w, key, err
}
func (s *Store) StillAllowed(w Work) bool {
	return s.expect(fmt.Sprintf("SELECT count(*) FROM eligible_actions e JOIN jobs j ON e.site_id=j.site_id WHERE j.id=%d AND e.policy_version=%d AND j.status='running' AND j.lease_until>unixepoch()", w.ID, w.Version), "1") == nil
}
func (s *Store) Event(w Work, step, outcome, code string) error {
	return s.exec(fmt.Sprintf("INSERT INTO events(job_id,at,actor,step,outcome,code) VALUES(%d,unixepoch(),(SELECT actor FROM jobs WHERE id=%[1]d),%[2]s,%[3]s,%[4]s)", w.ID, lit(step), lit(outcome), lit(code)))
}
func (s *Store) Finish(w Work, status, code string) error { return s.FinishLogged(w, status, code, "") }
func (s *Store) FinishLogged(w Work, status, code, log string) error {
	return s.transaction(func() error {
		if err := s.Event(w, "finish", status, code); err != nil {
			return err
		}
		if status == "unknown" {
			if err := s.exec(fmt.Sprintf("UPDATE sites SET auto_update=0 WHERE id=%d", w.Site)); err != nil {
				return err
			}
		}
		return s.exec(fmt.Sprintf("UPDATE jobs SET diagnostic=%s,status=%s,finished_at=unixepoch(),lease_until=NULL WHERE id=%d AND status='running'", lit(log), lit(status), w.ID))
	})
}
func (s *Store) Backup(w Work, o backup.Object, scope string, paths []string) (int64, error) {
	data, _ := json.Marshal(paths)
	id, e := s.scalar(fmt.Sprintf(`INSERT INTO backups(job_id,site_id,object_ref,created_at,bytes,sha256,verified_at,scope,profile_name,paths_json)
 VALUES(%d,%d,%s,unixepoch(),%d,%s,unixepoch(),%s,%s,%s) RETURNING id`, w.ID, w.Site, lit(o.Ref), o.Bytes, lit(o.SHA256), lit(scope), lit(w.Profile), lit(string(data))))
	if e != nil {
		return 0, e
	}
	return strconv.ParseInt(id, 10, 64)
}
func (s *Store) Change(w Work, b int64, name, old, target string) error {
	return s.exec(fmt.Sprintf("INSERT INTO changes VALUES(%d,%d,%d,%s,%s,%s,NULL)", w.ID, w.Site, b, lit(name), lit(old), lit(target)))
}
func (s *Store) Applied(w Work, name string) error {
	return s.exec(fmt.Sprintf("UPDATE changes SET actual_version=target_version WHERE job_id=%d AND component=%s; UPDATE host_monitor SET next_check=unixepoch() WHERE host_id=%d", w.ID, lit(name), w.Host.ID))
}
func (s *Store) Queue() (json.RawMessage, error) {
	v, e := s.scalar(`SELECT json_group_array(json_object('id',id,'path',path,'actor',actor,'action',action,'status',status,'due',due_at,'code',code,'object',object_ref))
 FROM (SELECT j.*,s.path,(SELECT code FROM events WHERE job_id=j.id ORDER BY id DESC LIMIT 1) AS code,
 (SELECT object_ref FROM backups WHERE job_id=j.id LIMIT 1) AS object_ref FROM jobs j JOIN sites s ON j.site_id=s.id ORDER BY j.id DESC LIMIT 100)`)
	return json.RawMessage(v), e
}

func (s *Store) Archives(before, site int64) (json.RawMessage, error) {
	v, e := s.scalar(fmt.Sprintf(`SELECT json_group_array(json_object(
 'id',b.id,'job',b.job_id,'site',b.site_id,'home',d.home,'path',s.path,
 'object',b.object_ref,'created',b.created_at,'bytes',b.bytes,'sha256',b.sha256,
 'profile',b.profile_name,'scope',b.scope,'action',j.action))
 FROM (SELECT * FROM backups WHERE expired_at IS NULL AND (%d=0 OR id<%d) AND (%d=0 OR site_id=%d) ORDER BY id DESC LIMIT 100) b
 JOIN jobs j ON j.id=b.job_id JOIN sites s ON s.id=b.site_id LEFT JOIN site_details d ON d.site_id=b.site_id`, before, before, site, site))
	return json.RawMessage(v), e
}
