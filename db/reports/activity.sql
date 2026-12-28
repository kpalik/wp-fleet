SELECT c.label,j.action,j.status,count(*) AS total,
 round(avg(j.finished_at-j.started_at),1) AS avg_seconds
FROM jobs j JOIN hosts h ON h.id=j.host_id JOIN clients c ON c.id=h.client_id
WHERE j.due_at>=:since AND j.due_at<:until
GROUP BY c.id,j.action,j.status ORDER BY c.label,j.action,j.status;
