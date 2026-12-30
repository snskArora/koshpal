-- +goose Up
create table owner_names (
    name     text primary key check (name = lower(name)),
    owner_id uuid not null references owners (id) on delete cascade
);

insert into owner_names (name, owner_id) select lower(name), id from owners;

create table sessions (
    id_hash       bytea primary key,
    user_id       uuid not null references users (id) on delete cascade,
    created_at    timestamptz not null default now(),
    expires_at    timestamptz not null,
    refresh_due   timestamptz not null,
    auth_time     timestamptz not null,
    refresh_token bytea not null,
    id_token      bytea not null
);

create index sessions_expires_at_idx on sessions (expires_at);

create table audit_events (
    id         bigint generated always as identity primary key,
    at         timestamptz not null default now(),
    actor_id   uuid,
    actor_name text not null default '',
    action     text not null,
    target     text not null default '',
    detail     text not null default ''
);

create index audit_events_at_idx on audit_events (at);

-- +goose Down
drop table audit_events;
drop table sessions;
drop table owner_names;
