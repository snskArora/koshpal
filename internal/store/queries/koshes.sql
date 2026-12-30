-- name: CreateKosh :one
insert into koshes (owner_id, name, description, private)
values (sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(description), sqlc.arg(private))
returning id;

-- name: GetKosh :one
select k.id, k.owner_id, o.name as owner_name, k.name, k.description, k.private, k.default_branch, k.created_at,
       coalesce(m.role, '')::text as role
from owner_names n
join koshes k on k.id = coalesce(
    (select c.id from koshes c where c.owner_id = n.owner_id and lower(c.name) = lower(sqlc.arg(name))),
    (select r.kosh_id from kosh_redirects r where r.owner_id = n.owner_id and r.name = lower(sqlc.arg(name))))
join owners o on o.id = k.owner_id
left join kosh_members m on m.kosh_id = k.id and m.user_id = sqlc.arg(viewer)
where n.name = lower(sqlc.arg(owner));

-- name: ListKoshesOfOwner :many
select k.id, o.name as owner_name, k.name, k.description, k.private
from koshes k
join owners o on o.id = k.owner_id
where k.owner_id = sqlc.arg(owner_id)
  and (not k.private or k.owner_id = sqlc.arg(viewer)
       or exists (select 1 from kosh_members m where m.kosh_id = k.id and m.user_id = sqlc.arg(viewer)))
order by lower(k.name);

-- name: ListKoshesOfUser :many
select k.id, o.name as owner_name, k.name, k.description, k.private
from koshes k
join owners o on o.id = k.owner_id
where k.owner_id = sqlc.arg(user_id)
   or exists (select 1 from kosh_members m where m.kosh_id = k.id and m.user_id = sqlc.arg(user_id))
order by lower(o.name), lower(k.name);

-- name: ListPublicKoshes :many
select k.id, o.name as owner_name, k.name, k.description, k.private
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

-- name: ListAllKoshes :many
select k.id, o.name as owner_name, k.name, k.description, k.private
from koshes k
join owners o on o.id = k.owner_id
order by lower(o.name), lower(k.name);

-- name: GetKoshSummary :one
select k.id, o.name as owner_name, k.name, k.description, k.private
from koshes k
join owners o on o.id = k.owner_id
where k.id = sqlc.arg(id);

-- name: LockKosh :one
select owner_id, name from koshes where id = sqlc.arg(id) for update;

-- name: MoveKosh :exec
update koshes set owner_id = sqlc.arg(owner_id), name = sqlc.arg(name) where id = sqlc.arg(id);

-- name: AddRedirect :exec
insert into kosh_redirects (owner_id, name, kosh_id)
values (sqlc.arg(owner_id), lower(sqlc.arg(name)), sqlc.arg(kosh_id))
on conflict (owner_id, name) do update set kosh_id = excluded.kosh_id;

-- name: DropRedirect :exec
delete from kosh_redirects where owner_id = sqlc.arg(owner_id) and name = lower(sqlc.arg(name));

-- name: OfferTransfer :exec
insert into kosh_transfers (kosh_id, to_user)
values (sqlc.arg(kosh_id), sqlc.arg(to_user))
on conflict (kosh_id) do update set to_user = excluded.to_user, created_at = now();

-- name: GetTransfer :one
select o.name from kosh_transfers t join owners o on o.id = t.to_user where t.kosh_id = sqlc.arg(kosh_id);

-- name: ListTransfersTo :many
select t.kosh_id, o.name as owner_name, k.name
from kosh_transfers t
join koshes k on k.id = t.kosh_id
join owners o on o.id = k.owner_id
where t.to_user = sqlc.arg(user_id)
order by t.created_at;

-- name: CancelTransfer :execrows
delete from kosh_transfers where kosh_id = sqlc.arg(kosh_id);

-- name: TakeTransfer :execrows
delete from kosh_transfers where kosh_id = sqlc.arg(kosh_id) and to_user = sqlc.arg(user_id);
