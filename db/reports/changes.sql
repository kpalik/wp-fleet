SELECT c.label,s.path,j.started_at,j.status,x.component,x.old_version,
 x.target_version,x.actual_version,x.backup_id
FROM changes x JOIN jobs j ON j.id=x.job_id JOIN sites s ON s.id=x.site_id
JOIN hosts h ON h.id=s.host_id JOIN clients c ON c.id=h.client_id
WHERE j.started_at>=:since AND j.started_at<:until ORDER BY j.started_at DESC;
