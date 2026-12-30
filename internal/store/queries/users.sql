-- name: GetUserByName :one
select u.id, o.name, u.email, u.display_name, u.site_admin, u.created_at
from owner_names n
join owners o on o.id = n.owner_id
join users u on u.id = o.id
where n.name = lower(sqlc.arg(name));

-- name: GetUserBySubject :one
select u.id, o.name, u.email, u.display_name, u.site_admin, u.created_at
from users u
join owners o on o.id = u.id
where u.oidc_issuer = sqlc.arg(issuer)::text and u.oidc_subject = sqlc.arg(subject)::text;

-- name: CreateOwner :one
insert into owners (kind, name)
values (sqlc.arg(kind), sqlc.arg(name))
returning id;

-- name: ReserveOwnerName :exec
insert into owner_names (name, owner_id)
values (lower(sqlc.arg(name)), sqlc.arg(owner_id))
on conflict (name) do nothing;

-- name: GetNameHolder :one
select owner_id from owner_names where name = lower(sqlc.arg(name));

-- name: RenameOwner :exec
update owners set name = sqlc.arg(name) where id = sqlc.arg(id);

-- name: CreateUser :exec
insert into users (id, oidc_issuer, oidc_subject, email, display_name, site_admin)
values (sqlc.arg(id), sqlc.narg(oidc_issuer), sqlc.narg(oidc_subject), sqlc.arg(email), sqlc.arg(display_name), sqlc.arg(site_admin));

-- name: UpdateUser :exec
update users set display_name = sqlc.arg(display_name), site_admin = sqlc.arg(site_admin) where id = sqlc.arg(id);

-- name: RelinkUser :execrows
update users set oidc_issuer = sqlc.arg(issuer)::text, oidc_subject = sqlc.arg(subject)::text where id = sqlc.arg(id);
