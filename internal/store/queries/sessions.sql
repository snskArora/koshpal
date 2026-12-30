-- name: CreateSession :exec
insert into sessions (id_hash, user_id, expires_at, refresh_due, auth_time, refresh_token, id_token)
values (sqlc.arg(id_hash), sqlc.arg(user_id), sqlc.arg(expires_at), sqlc.arg(refresh_due), sqlc.arg(auth_time), sqlc.arg(refresh_token), sqlc.arg(id_token));

-- name: GetSession :one
select s.id_hash, s.user_id, s.expires_at, s.refresh_due, s.auth_time, s.refresh_token, s.id_token,
       o.name, u.display_name, u.site_admin, u.oidc_subject
from sessions s
join users u on u.id = s.user_id
join owners o on o.id = s.user_id
where s.id_hash = sqlc.arg(id_hash) and s.expires_at > now();

-- name: RefreshSession :exec
update sessions
set refresh_due = sqlc.arg(refresh_due), refresh_token = sqlc.arg(refresh_token), id_token = sqlc.arg(id_token)
where id_hash = sqlc.arg(id_hash);

-- name: DeleteSession :exec
delete from sessions where id_hash = sqlc.arg(id_hash);

-- name: DeleteExpiredSessions :execrows
delete from sessions where expires_at <= now();

-- name: DeleteSessionsOfUser :exec
delete from sessions where user_id = sqlc.arg(user_id);
