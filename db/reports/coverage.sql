-- Czas Unix UTC. Uwzględnia również witryny bez kopii.
SELECT c.label,h.address,s.path,s.state,
 MAX(b.verified_at) AS last_verified, MAX(b.restored_test_at) AS last_restore_test,
 CASE WHEN MAX(b.verified_at) IS NULL THEN 'missing'
      WHEN MAX(b.verified_at)<unixepoch()-3600*s.backup_hours THEN 'overdue'
      ELSE 'current' END AS coverage
FROM sites s JOIN hosts h ON h.id=s.host_id JOIN clients c ON c.id=h.client_id
LEFT JOIN backups b ON b.site_id=s.id AND b.expired_at IS NULL
GROUP BY s.id ORDER BY c.label,h.address,s.path;
