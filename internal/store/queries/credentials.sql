-- name: AddSSHKey :exec
insert into ssh_keys (user_id, title, public_key, fingerprint, read_only)
values (sqlc.arg(user_id), sqlc.arg(title), sqlc.arg(public_key), sqlc.arg(fingerprint), sqlc.arg(read_only));

-- name: ListSSHKeys :many
select id, title, fingerprint, read_only, created_at, last_used_at from ssh_keys where user_id = sqlc.arg(user_id) order by created_at;

-- name: RemoveSSHKey :one
delete from ssh_keys where id = sqlc.arg(id) and user_id = sqlc.arg(user_id) returning title;

-- name: RemoveAllSSHKeys :exec
delete from ssh_keys where user_id = sqlc.arg(user_id);

-- name: AddToken :one
insert into access_tokens (user_id, title, hash, read_only, expires_at)
values (sqlc.arg(user_id), sqlc.arg(title), sqlc.arg(hash), sqlc.arg(read_only), sqlc.arg(expires_at))
returning id;

-- name: AddTokenKosh :exec
insert into access_token_koshes (token_id, kosh_id) values (sqlc.arg(token_id), sqlc.arg(kosh_id));

-- name: ListTokens :many
select t.id, t.title, t.read_only, t.created_at, t.expires_at, t.last_used_at,
       coalesce((select string_agg(o.name || '/' || k.name, ', ' order by o.name, k.name)
                 from access_token_koshes tk join koshes k on k.id = tk.kosh_id join owners o on o.id = k.owner_id
                 where tk.token_id = t.id), '')::text as koshes
from access_tokens t
where t.user_id = sqlc.arg(user_id)
order by t.created_at;

-- name: RemoveToken :one
delete from access_tokens where id = sqlc.arg(id) and user_id = sqlc.arg(user_id) returning title;

-- name: RemoveAllTokens :exec
delete from access_tokens where user_id = sqlc.arg(user_id);

-- name: DeleteExpiredTokens :execrows
delete from access_tokens where expires_at <= now();
