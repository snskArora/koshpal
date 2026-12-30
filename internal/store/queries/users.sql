-- name: GetUserByName :one
select u.id, o.name, u.email, u.display_name, u.site_admin, u.created_at
from users u
join owners o on o.id = u.id
where lower(o.name) = lower(sqlc.arg(name));

-- name: CreateOwner :one
insert into owners (kind, name)
values (sqlc.arg(kind), sqlc.arg(name))
returning id;

-- name: CreateUser :exec
insert into users (id, oidc_issuer, oidc_subject, email, display_name, site_admin)
values (sqlc.arg(id), sqlc.narg(oidc_issuer), sqlc.narg(oidc_subject), sqlc.arg(email), sqlc.arg(display_name), sqlc.arg(site_admin));
