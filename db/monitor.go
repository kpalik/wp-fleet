package db

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"wp-fleet/internal/inventory"
)

type ScanIssue struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type Monitor struct {
	Manual   bool     `json:"manual,omitempty"`
	ID       int64    `json:"id"`
	Client   string   `json:"client"`
	Address  string   `json:"address"`
	Port     int      `json:"port"`
	Login    string   `json:"login"`
	HostKey  string   `json:"host_key"`
	Identity string   `json:"identity"`
	Roots    []string `json:"roots"`
	Argv     []string `json:"argv"`
	Metadata bool     `json:"read_metadata"`
}

// Encode all external text as hex literals. No raw remote response in SQL or logs.
func lit(s string) string { return fmt.Sprintf("CAST(X'%x' AS TEXT)", []byte(s)) }
func (s *Store) transaction(fn func() error) error {
	if err := s.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer func() { _ = s.exec("ROLLBACK") }()
	if err := fn(); err != nil {
		return err
	}
	return s.exec("COMMIT")
}
func (s *Store) AddMonitor(m Monitor) (int64, error) {
	var id int64
	err := s.transaction(func() error {
		def, read := 0, 0
		if m.Metadata {
			read = 1
		}
		if m.Identity == "default" {
			m.Identity = ""
			def = 1
		}
		if err := s.exec("INSERT INTO clients(label) VALUES(" + lit(m.Client) + ") ON CONFLICT(label) DO NOTHING"); err != nil {
			return err
		}
		keyCheck := "ref=" + lit(m.Identity)
		if def == 1 {
			keyCheck = "ref=(SELECT identity_ref FROM ssh_defaults WHERE id=1)"
		}
		if s.expect("SELECT count(*) FROM ssh_identities WHERE "+keyCheck, "1") != nil {
			return ErrPolicy
		}
		raw, err := s.scalar(fmt.Sprintf(`INSERT INTO hosts(client_id,address,port,login,host_key,ssh_identity_ref,use_default)
 VALUES((SELECT id FROM clients WHERE label=%s),%s,%d,%s,%s,%s,%d)
 ON CONFLICT(address,port,login) DO NOTHING RETURNING id`,
			lit(m.Client), lit(m.Address), m.Port, lit(m.Login), lit(m.HostKey), lit(m.Identity), def))
		if err != nil || raw == "" {
			return ErrPolicy
		}
		id, err = strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return err
		}
		for _, root := range m.Roots {
			if err = s.exec("INSERT INTO scan_roots VALUES(" + raw + "," + lit(root) + ")"); err != nil {
				return err
			}
		}
		argv, _ := json.Marshal(m.Argv)
		return s.exec(fmt.Sprintf(`INSERT INTO host_monitor(host_id,argv,read_metadata,next_check)
 VALUES(%d,%s,%d,unixepoch());
 INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'operator','monitor','ok','HOST_%d')`, id, lit(string(argv)), read, id))
	})
	return id, err
}

// Only scan settings and the client label can change on an existing SSH account.
type MonitorEdit struct {
	ID       int64    `json:"id"`
	Version  int64    `json:"config_version"`
	Client   string   `json:"client"`
	Roots    []string `json:"roots"`
	Argv     []string `json:"argv"`
	Metadata *bool    `json:"read_metadata"`
}

func (m MonitorEdit) Valid() bool {
	if m.ID <= 0 || m.Version <= 0 || m.Metadata == nil || strings.TrimSpace(m.Client) == "" || len(m.Client) > 100 || strings.ContainsAny(m.Client, "\x00\n\r") || !inventory.ValidLauncher(m.Argv) || len(m.Roots) < 1 || len(m.Roots) > 12 {
		return false
	}
	seen := map[string]bool{}
	for _, root := range m.Roots {
		if seen[root] || !inventory.ValidRoot(root) {
			return false
		}
		seen[root] = true
	}
	return true
}

func (s *Store) EditMonitor(m MonitorEdit) error {
	if !m.Valid() {
		return ErrPolicy
	}
	return s.transaction(func() error {
		n := strconv.FormatInt(m.ID, 10)
		if s.expect(fmt.Sprintf(`SELECT count(*) FROM host_monitor m JOIN hosts h ON h.id=m.host_id
 WHERE h.id=%d AND m.config_version=%d AND h.state<>'blocked'
 AND NOT EXISTS(SELECT 1 FROM jobs j WHERE j.host_id=h.id AND j.status IN ('running','unknown'))`, m.ID, m.Version), "1") != nil {
			return ErrPolicy
		}
		// Reassign only this account. Other accounts may share the previous label.
		if err := s.exec("INSERT INTO clients(label) VALUES(" + lit(m.Client) + ") ON CONFLICT(label) DO NOTHING; UPDATE hosts SET client_id=(SELECT id FROM clients WHERE label=" + lit(m.Client) + "),state='pending' WHERE id=" + n + "; DELETE FROM scan_roots WHERE host_id=" + n); err != nil {
			return err
		}
		for _, root := range m.Roots {
			if err := s.exec("INSERT INTO scan_roots(host_id,path) VALUES(" + n + "," + lit(root) + ")"); err != nil {
				return err
			}
		}
		argv, _ := json.Marshal(m.Argv)
		read := 0
		if *m.Metadata {
			read = 1
		}
		return s.exec(fmt.Sprintf(`UPDATE host_monitor SET config_version=config_version+1,argv=%s,read_metadata=%d,next_check=0,result='pending' WHERE host_id=%d;
 INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'operator','edit_host','ok','HOST_%d_updated')`, lit(string(argv)), read, m.ID, m.ID))
	})
}

func (s *Store) RequestScan(id int64, root string) error {
	if id <= 0 || root != "" && !inventory.ValidRoot(root) {
		return ErrPolicy
	}
	return s.transaction(func() error {
		n := strconv.FormatInt(id, 10)
		if s.expect("SELECT count(*) FROM host_monitor JOIN hosts ON hosts.id=host_id WHERE host_id="+n+" AND state<>'blocked' AND NOT EXISTS(SELECT 1 FROM jobs WHERE host_id="+n+" AND status='unknown')", "1") != nil {
			return ErrPolicy
		}
		if root != "" {
			if err := s.exec("INSERT INTO scan_roots(host_id,path) VALUES(" + n + "," + lit(root) + ") ON CONFLICT DO NOTHING"); err != nil {
				return err
			}
			if err := s.exec("UPDATE host_monitor SET config_version=config_version+1 WHERE changes()>0 AND host_id=" + n); err != nil {
				return err
			}
			if s.expect("SELECT count(*)<=12 FROM scan_roots WHERE host_id="+n, "1") != nil {
				return ErrPolicy
			}
		}
		return s.exec("UPDATE host_monitor SET next_check=0,result='pending' WHERE host_id=" + n + "; INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'operator','discover','ok','HOST_" + n + "_queued')")
	})
}
func scanActor(manual bool) string {
	if manual {
		return "operator"
	}
	return "scheduler"
}

func (s *Store) NextMonitor() (Monitor, []byte, error) {
	var m Monitor
	raw, err := s.scalar(`SELECT json_object('manual',json(CASE WHEN m.next_check=0 THEN 'true' ELSE 'false' END),'id',h.id,'address',h.address,'port',h.port,'login',h.login,
 'host_key',h.host_key,'roots',json((SELECT json_group_array(path) FROM scan_roots WHERE host_id=h.id)),
 'argv',json(m.argv),'read_metadata',json(CASE read_metadata WHEN 1 THEN 'true' ELSE 'false' END))
 FROM host_monitor m JOIN hosts h ON h.id=m.host_id
 WHERE m.next_check<=unixepoch() AND h.state<>'blocked'
 AND NOT EXISTS(SELECT 1 FROM jobs WHERE host_id=h.id AND status IN ('running','unknown'))
 ORDER BY m.next_check,h.id LIMIT 1`)
	if err != nil || raw == "" {
		return m, nil, err
	}
	if err = json.Unmarshal([]byte(raw), &m); err != nil {
		return Monitor{}, nil, err
	}
	key, err := s.identityBytes(m.ID)
	if err != nil {
		return Monitor{}, nil, err
	}
	err = s.exec(fmt.Sprintf("UPDATE host_monitor SET next_check=unixepoch()+3600 WHERE host_id=%d; INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'%s','discover','start','HOST_%d')", m.ID, scanActor(m.Manual), m.ID))
	return m, key, err
}

func (s *Store) RecordScan(id int64, sites []inventory.Site, result string) error {
	return s.FinishScan(Monitor{ID: id}, sites, result, nil)
}
func (s *Store) FinishScan(m Monitor, sites []inventory.Site, result string, issues []ScanIssue) error {
	id := m.ID
	if result != "ok" && result != "partial" && result != "error" {
		return ErrPolicy
	}
	return s.transaction(func() error {
		outcome, state := "ok", "verified"
		if result == "error" {
			outcome, state = "failed", "pending"
		} else if result == "partial" {
			outcome = "failed"
		}
		if err := s.exec(fmt.Sprintf("UPDATE hosts SET state='%s' WHERE id=%d; UPDATE host_monitor SET checked_at=unixepoch(),result='%s' WHERE host_id=%d; INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'%s','discover','%s','HOST_%d_%s')", state, id, result, id, scanActor(m.Manual), outcome, id, result)); err != nil {
			return err
		}
		if issues == nil {
			issues = []ScanIssue{}
		}
		data, err := json.Marshal(issues)
		if err != nil {
			return err
		}
		if err = s.exec(fmt.Sprintf("INSERT INTO scan_reports VALUES(last_insert_rowid(),%d,%s)", id, lit(string(data)))); err != nil {
			return err
		}
		event, err := s.scalar("SELECT last_insert_rowid()")
		if err != nil {
			return err
		}
		var seen []string
		for _, item := range sites {
			siteState := "candidate"
			if item.Details != nil {
				siteState = "active"
			}
			sid, err := s.scalar(fmt.Sprintf(`INSERT INTO sites(host_id,path,php_path,wp_path,launcher,wp_version,last_seen,state,layout,uploads_path)
 VALUES(%d,%s,nullif(%s,''),nullif(%s,''),nullif(%s,''),%s,unixepoch(),'%s',%s,nullif(%s,''))
 ON CONFLICT(host_id,path) DO UPDATE SET last_seen=unixepoch(),wp_version=excluded.wp_version,
 state=CASE WHEN sites.state='paused' THEN 'paused' ELSE excluded.state END,
 php_path=excluded.php_path,wp_path=excluded.wp_path,launcher=excluded.launcher,uploads_path=excluded.uploads_path,
 auto_backup=CASE WHEN sites.layout=excluded.layout THEN sites.auto_backup ELSE 0 END,
 auto_update=CASE WHEN sites.layout=excluded.layout THEN sites.auto_update ELSE 0 END,
 backup_profile=CASE WHEN sites.layout=excluded.layout THEN sites.backup_profile ELSE 'auto' END,
 layout=excluded.layout RETURNING id`, id, lit(item.Path), lit(item.PHP), lit(item.WP), lit(item.Launcher), lit(item.Version), siteState, lit(item.Layout), lit(item.Uploads)))
			if err != nil {
				return err
			}
			seen = append(seen, sid)
			if d := item.Details; d != nil {
				admins, _ := json.Marshal(d.Admins)
				if err = s.exec(fmt.Sprintf(`INSERT INTO site_details(site_id,home,siteurl,title,admin_email,admins,collected_at,runtime,scan_event)
 VALUES(%s,%s,%s,%s,%s,%s,unixepoch(),%s,%s) ON CONFLICT(site_id) DO UPDATE SET scan_event=excluded.scan_event,home=excluded.home,siteurl=excluded.siteurl,title=excluded.title,
 admin_email=excluded.admin_email,admins=excluded.admins,collected_at=excluded.collected_at,runtime=excluded.runtime`, sid, lit(d.Home), lit(d.SiteURL), lit(d.Title), lit(d.AdminEmail), lit(string(admins)), lit(string(d.Runtime)), event)); err != nil {
					return err
				}
			}
		}
		if result == "ok" {
			filter := ""
			if len(seen) > 0 {
				filter = " AND id NOT IN (" + strings.Join(seen, ",") + ")"
			}
			return s.exec(fmt.Sprintf("UPDATE sites SET state='missing' WHERE host_id=%d AND state NOT IN ('paused','missing')", id) + filter)
		}
		return nil
	})
}

func (s *Store) Hosts(active int64) (json.RawMessage, error) {

	v, e := s.scalar(`SELECT json_group_array(json_object('id',h.id,'scanning',h.id=` + strconv.FormatInt(active, 10) + `,
 'config_version',m.config_version,'client',(SELECT label FROM clients WHERE id=h.client_id),'identity',CASE WHEN h.use_default THEN 'default' ELSE h.ssh_identity_ref END,
 'argv',json(m.argv),'host_key',h.host_key,'issues',json((SELECT issues FROM scan_reports WHERE host_id=h.id ORDER BY event_id DESC LIMIT 1)),'address',h.address,'login',h.login,'port',h.port,'state',h.state,
 'result',m.result,'checked_at',m.checked_at,'next_check',m.next_check,'read_metadata',m.read_metadata,
 'roots',json((SELECT json_group_array(path) FROM scan_roots WHERE host_id=h.id))))
 FROM hosts h LEFT JOIN host_monitor m ON h.id=m.host_id`)
	return json.RawMessage(v), e
}
func (s *Store) Details(id int64) (json.RawMessage, error) {
	v, e := s.scalar(fmt.Sprintf(`SELECT json_object('home',home,'siteurl',siteurl,'title',title,'admin_email',admin_email,'admins',json(admins),'collected_at',collected_at,'runtime',json(runtime)) FROM site_details WHERE site_id=%d`, id))
	if v == "" && e == nil {
		return nil, ErrPolicy
	}
	return json.RawMessage(v), e
}
