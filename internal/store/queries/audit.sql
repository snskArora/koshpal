-- name: AddAuditEvent :exec
insert into audit_events (actor_id, actor_name, action, target, detail)
values (sqlc.narg(actor_id), sqlc.arg(actor_name), sqlc.arg(action), sqlc.arg(target), sqlc.arg(detail));

-- name: DeleteAuditEventsBefore :execrows
delete from audit_events where at < sqlc.arg(before);
