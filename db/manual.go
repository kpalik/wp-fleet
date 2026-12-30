package db

import (
	"encoding/json"
	"fmt"
	"strconv"
	"wp-fleet/internal/catalog"
)

type ManualRequest struct {
	Site    int64  `json:"site_id"`
	Version int64  `json:"version"`
	Request string `json:"request_id"`
	Action  string `json:"action"`
	Profile string `json:"profile"`
	Execution
}

func (s *Store) ManualConflict(m ManualRequest) string {
	reason, e := s.scalar(fmt.Sprintf(`SELECT CASE
 WHEN c.reason<>'ready' THEN c.reason
 WHEN s.policy_version<>%d THEN 'version'
 WHEN EXISTS(SELECT 1 FROM jobs WHERE site_id=s.id AND action=%s AND status IN ('queued','running')) THEN 'duplicate'
 ELSE 'profile' END FROM sites s JOIN site_check c ON c.site_id=s.id WHERE s.id=%d`, m.Version, lit(m.Action), m.Site))
	if e != nil || reason == "" {
		return "missing"
	}
	return reason
}

func (s *Store) Manual(m ManualRequest) (int64, error) {
	var id int64
	if m.Site <= 0 || m.Version <= 0 || m.Request == "" || (m.Action != "update" && m.Action != "backup" && m.Action != "inventory") {
		return 0, ErrPolicy
	}
	if m.Action == "update" {
		m.Profile = "full"
	}
	if m.Approved == nil {
		m.Approved = []string{}
	}
	data, err := json.Marshal(m.Execution)
	if err != nil {
		return 0, err
	}
	request := lit("operator-" + m.Request)
	err = s.transaction(func() error {
		prior, e := s.scalar(fmt.Sprintf("SELECT id FROM jobs WHERE request_id=%s AND site_id=%d AND action=%s", request, m.Site, lit(m.Action)))
		if e != nil {
			return e
		}
		if prior != "" {
			id, e = strconv.ParseInt(prior, 10, 64)
			return e
		}
		layout, e := s.scalar(fmt.Sprintf("SELECT layout FROM sites WHERE id=%d", m.Site))
		if e != nil {
			return e
		}
		if _, ok := catalog.Resolve(m.Profile, layout); !ok || (m.Action == "update" && layout != "classic") {
			return ErrPolicy
		}
		raw, e := s.scalar(fmt.Sprintf(`INSERT INTO jobs(request_id,host_id,site_id,action,actor,due_at,policy_version)
 SELECT %s,a.host_id,a.site_id,%s,'operator',unixepoch(),a.policy_version
 FROM eligible_actions a JOIN site_check c ON c.site_id=a.site_id
 WHERE a.site_id=%d AND a.policy_version=%d AND c.reason='ready'
 AND NOT EXISTS (SELECT 1 FROM jobs j WHERE j.host_id=a.host_id AND
 (j.status='unknown' OR (j.site_id=a.site_id AND j.action=%s AND j.status IN ('queued','running'))))
 RETURNING id`, request, lit(m.Action), m.Site, m.Version, lit(m.Action)))
		if e != nil {
			return e
		}
		if raw == "" {
			return ErrPolicy
		}
		id, e = strconv.ParseInt(raw, 10, 64)
		if e != nil {
			return e
		}
		return s.exec(fmt.Sprintf(`INSERT INTO manual_runs VALUES(%d,%s,%s);
 INSERT INTO events(job_id,at,actor,step,outcome,code) VALUES(%d,unixepoch(),'operator','queued','ok',%s)`, id, lit(m.Profile), lit(string(data)), id, lit(m.Action)))
	})
	return id, err
}

type HistoryFilter struct {
	Before, From, Until, Host, Site int64
	Kind, Step                      string
}
type HistoryPage struct {
	Rows []json.RawMessage `json:"rows"`
	More bool              `json:"more"`
}

func (s *Store) History(before int64) (json.RawMessage, error) {
	page, e := s.FilterHistory(HistoryFilter{Before: before})
	if e != nil {
		return nil, e
	}
	return json.Marshal(page.Rows)
}

func (s *Store) FilterHistory(f HistoryFilter) (HistoryPage, error) {
	var page HistoryPage
	where := "1"
	for _, clause := range []struct {
		key   string
		value int64
	}{
		{"ev.id<", f.Before}, {"ev.at>=", f.From}, {"ev.at<", f.Until}, {"h.id=", f.Host}, {"s.id=", f.Site},
	} {
		if clause.value > 0 {
			where += fmt.Sprintf(" AND %s%d", clause.key, clause.value)
		}
	}
	if f.Kind != "" {
		where += " AND coalesce(j.action,ev.step)=" + lit(f.Kind)
	}
	if f.Step != "" {
		where += " AND ev.step=" + lit(f.Step)
	}
	raw, e := s.scalar(`SELECT json_group_array(json(rowdata)) FROM (
 SELECT json_object('id',ev.id,'at',ev.at,'job',ev.job_id,'actor',ev.actor,'step',ev.step,'result',ev.outcome,'code',ev.code,'issues',json((SELECT issues FROM scan_reports WHERE event_id=ev.id)),
 'host',h.address,'home',d.home,'path',s.path,'action',j.action,'bytes',b.bytes,
 'log',CASE WHEN ev.step='finish' THEN j.diagnostic END,'changes',CASE WHEN ev.step='finish' THEN (SELECT group_concat(component||' '||old_version||' → '||coalesce(actual_version,'?'),', ') FROM changes WHERE job_id=ev.job_id) END) AS rowdata
 FROM events ev
 LEFT JOIN jobs j ON j.id=ev.job_id
 LEFT JOIN sites s ON s.id=coalesce(j.site_id,CASE WHEN ev.code GLOB 'SITE_[0-9]*' THEN CAST(substr(ev.code,6) AS INTEGER) END)
 LEFT JOIN site_details d ON d.site_id=s.id
 LEFT JOIN hosts h ON h.id=coalesce(j.host_id,s.host_id,CASE WHEN ev.code GLOB 'HOST_[0-9]*' THEN CAST(substr(ev.code,6) AS INTEGER) END)
 LEFT JOIN backups b ON b.id=(SELECT id FROM backups WHERE job_id=j.id AND ev.step='finish' LIMIT 1)
 WHERE ` + where + " ORDER BY ev.id DESC LIMIT 31)")
	if e != nil {
		return page, e
	}
	if e = json.Unmarshal([]byte(raw), &page.Rows); e != nil {
		return page, e
	}
	if len(page.Rows) > 30 {
		page.More = true
		page.Rows = page.Rows[:30]
	}
	return page, nil
}
func (s *Store) RecordInventory(w Work, raw []byte) error {
	var report struct {
		Components []struct{ Type, Version string }
	}
	if (w.Action != "inventory" && w.Action != "update") || json.Unmarshal(raw, &report) != nil || len(report.Components) == 0 || report.Components[0].Type != "core" || report.Components[0].Version == "" {
		return ErrPolicy
	}
	return s.transaction(func() error {
		if err := s.exec(fmt.Sprintf("UPDATE site_details SET runtime=%s WHERE site_id=%d", lit(string(raw)), w.Site)); err != nil {
			return err
		}
		if s.expect("SELECT changes()", "1") != nil {
			return ErrPolicy
		}
		return s.exec(fmt.Sprintf("UPDATE sites SET wp_version=%s WHERE id=%d", lit(report.Components[0].Version), w.Site))
	})
}

func (s *Store) StaleInventory(w Work) error {
	return s.exec(fmt.Sprintf("UPDATE site_details SET runtime=json_set(coalesce(runtime,'{}'),'$.refresh_failed',1) WHERE site_id=%d", w.Site))
}
