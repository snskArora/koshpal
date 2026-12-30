-- +goose Up
create table koshes (
    id             uuid primary key default gen_random_uuid(),
    owner_id       uuid not null references owners (id),
    name           text not null check (name ~ '^[A-Za-z0-9._-]{1,100}$' and name not in ('.', '..') and name !~* '\.git$'),
    description    text not null default '' check (length(description) <= 350),
    private        boolean not null default true,
    default_branch text not null default 'main',
    created_at     timestamptz not null default now()
);

create unique index koshes_owner_name_key on koshes (owner_id, lower(name));

create table kosh_members (
    kosh_id  uuid not null references koshes (id) on delete cascade,
    user_id  uuid not null references users (id) on delete cascade,
    role     text not null check (role in ('reader', 'writer', 'maintainer', 'admin')),
    added_at timestamptz not null default now(),
    primary key (kosh_id, user_id)
);

create index kosh_members_user_idx on kosh_members (user_id);

-- +goose Down
drop table kosh_members;
drop table koshes;
