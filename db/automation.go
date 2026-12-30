package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"wp-fleet/internal/catalog"
)

var ErrPolicy = errors.New("invalid or stale policy")

// Sites returns only operator-facing metadata. Never expose SSH material.
func (s *Store) Sites() (json.RawMessage, error) {
	raw, err := s.scalar(`SELECT json_group_array(json_object(
 'id',id,'host_id',host_id,'host',address,'path',path,'layout',layout,
 'wp_version',wp_version,'last_seen',last_seen,'home',home,'title',title,'runtime',json(runtime),
 'readiness',readiness,'state',state,'host_state',host_state,'uploads_path',uploads_path,
 'profile',backup_profile,'backup_hours',backup_hours,'update_hours',4,
 'backup',json(CASE auto_backup WHEN 1 THEN 'true' ELSE 'false' END),
 'update',json(CASE auto_update WHEN 1 THEN 'true' ELSE 'false' END),
 'version',policy_version,'backup_cron_utc',backup_cron,'update_cron_utc',update_cron))
 FROM (SELECT s.*,c.reason AS readiness,h.address,h.state AS host_state,d.home,d.title,d.runtime,
 (SELECT cron_utc FROM schedules WHERE site_id=s.id AND action='backup' AND enabled=1) AS backup_cron,
 (SELECT cron_utc FROM schedules WHERE site_id=s.id AND action='update' AND enabled=1) AS update_cron
 FROM sites s JOIN site_check c ON c.site_id=s.id JOIN hosts h ON h.id=s.host_id LEFT JOIN site_details d ON d.site_id=s.id ORDER BY h.id,s.path)`)
	return json.RawMessage(raw), err
}

// All interpolated values are typed integers. API access is serialized by the session.
func (s *Store) SetAutomation(id, version int64, backup, update bool) error {
	return s.SelectProfile(id, version, backup, update, "")
}

func (s *Store) SelectProfile(id, version int64, backup, update bool, profile string) error {
	return s.Configure(id, version, backup, update, profile, 0)
}
func (s *Store) Configure(id, version int64, backup, update bool, profile string, hours int) error {
	return s.transaction(func() error { return s.configure(id, version, backup, update, profile, hours) })
}
func (s *Store) configure(id, version int64, backup, update bool, profile string, hours int) error {
	if hours != 0 && hours != 24 && hours != 48 {
		return ErrPolicy
	}
	if id < 1 || version < 1 {
		return ErrPolicy
	}
	b, u := 0, 0
	if backup {
		b = 1
	}
	if update {
		u = 1
	}
	expr := "backup_profile"
	if profile != "" {
		layout, err := s.scalar(fmt.Sprintf("SELECT layout FROM sites WHERE id=%d", id))
		if err != nil {
			return err
		}
		if _, ok := catalog.Resolve(profile, layout); !ok {
			return ErrPolicy
		}
		expr = fmt.Sprintf("CAST(X'%x' AS TEXT)", []byte(profile))
	}
	q := fmt.Sprintf(`UPDATE sites SET auto_backup=%d,auto_update=%d,backup_profile=%s,backup_hours=coalesce(nullif(%d,0),backup_hours)
 WHERE id=%d AND policy_version=%d
 AND (%d=0 OR auto_backup=1 OR (id IN (SELECT site_id FROM eligible_actions) AND (layout='classic' OR uploads_path IS NOT NULL)))
 AND (%d=0 OR auto_update=1 OR (layout='classic' AND id IN (SELECT site_id FROM eligible_actions)))
 RETURNING id`, b, u, expr, hours, id, version, b, u)
	changed, err := s.scalar(q)
	if err != nil {
		return err
	}
	if changed == "" {
		return ErrPolicy
	}
	if err = s.exec(fmt.Sprintf(`INSERT INTO events(at,actor,step,outcome,code)
 SELECT unixepoch(),'operator','automation','ok','SITE_%d_BACKUP_%d_UPDATE_%d_PROFILE_'||backup_profile FROM sites WHERE id=%d`, id, b, u, id)); err != nil {
		return err
	}
	return nil
}
