-- name: CreateKosh :one
insert into koshes (owner_id, name, description, private)
values (sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(description), sqlc.arg(private))
returning id;

-- name: GetKosh :one
select k.id, k.owner_id, o.name as owner_name, k.name, k.description, k.private, k.default_branch, k.created_at,
       coalesce(m.role, '')::text as role
from owner_names n
join koshes k on k.owner_id = n.owner_id
join owners o on o.id = k.owner_id
left join kosh_members m on m.kosh_id = k.id and m.user_id = sqlc.arg(viewer)
where n.name = lower(sqlc.arg(owner)) and lower(k.name) = lower(sqlc.arg(name));

-- name: ListKoshesOfOwner :many
select o.name as owner_name, k.name, k.description, k.private
from koshes k
join owners o on o.id = k.owner_id
where k.owner_id = sqlc.arg(owner_id)
  and (not k.private or k.owner_id = sqlc.arg(viewer)
       or exists (select 1 from kosh_members m where m.kosh_id = k.id and m.user_id = sqlc.arg(viewer)))
order by lower(k.name);

-- name: ListKoshesOfUser :many
select o.name as owner_name, k.name, k.description, k.private
from koshes k
join owners o on o.id = k.owner_id
where k.owner_id = sqlc.arg(user_id)
   or exists (select 1 from kosh_members m where m.kosh_id = k.id and m.user_id = sqlc.arg(user_id))
order by lower(o.name), lower(k.name);

-- name: ListPublicKoshes :many
select o.name as owner_name, k.name, k.description, k.private
from koshes k
join owners o on o.id = k.owner_id
where not k.private
order by lower(o.name), lower(k.name);

-- name: UpdateKosh :exec
update koshes set description = sqlc.arg(description), private = sqlc.arg(private) where id = sqlc.arg(id);

-- name: DeleteKosh :exec
delete from koshes where id = sqlc.arg(id);

-- name: ListMembers :many
select m.user_id, o.name, m.role
from kosh_members m
join owners o on o.id = m.user_id
where m.kosh_id = sqlc.arg(kosh_id)
order by lower(o.name);

-- name: SetMember :exec
insert into kosh_members (kosh_id, user_id, role)
values (sqlc.arg(kosh_id), sqlc.arg(user_id), sqlc.arg(role))
on conflict (kosh_id, user_id) do update set role = excluded.role;

-- name: RemoveMember :execrows
delete from kosh_members where kosh_id = sqlc.arg(kosh_id) and user_id = sqlc.arg(user_id);
