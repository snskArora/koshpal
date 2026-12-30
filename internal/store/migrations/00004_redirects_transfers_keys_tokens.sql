-- +goose Up
create table kosh_redirects (
    owner_id uuid not null references owners (id) on delete cascade,
    name     text not null check (name = lower(name)),
    kosh_id  uuid not null references koshes (id) on delete cascade,
    primary key (owner_id, name)
);

create table kosh_transfers (
    kosh_id    uuid primary key references koshes (id) on delete cascade,
    to_user    uuid not null references users (id) on delete cascade,
    created_at timestamptz not null default now()
);

create table ssh_keys (
    id           uuid primary key default gen_random_uuid(),
    user_id      uuid not null references users (id) on delete cascade,
    title        text not null check (length(title) between 1 and 100),
    public_key   text not null,
    fingerprint  text not null unique,
    read_only    boolean not null,
    created_at   timestamptz not null default now(),
    last_used_at timestamptz
);

create index ssh_keys_user_idx on ssh_keys (user_id);

create table access_tokens (
    id           uuid primary key default gen_random_uuid(),
    user_id      uuid not null references users (id) on delete cascade,
    title        text not null check (length(title) between 1 and 100),
    hash         bytea not null unique,
    read_only    boolean not null,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null check (expires_at <= created_at + interval '90 days 1 hour'),
    last_used_at timestamptz
);

create index access_tokens_user_idx on access_tokens (user_id);

create table access_token_koshes (
    token_id uuid not null references access_tokens (id) on delete cascade,
    kosh_id  uuid not null references koshes (id) on delete cascade,
    primary key (token_id, kosh_id)
);

-- +goose Down
drop table access_token_koshes;
drop table access_tokens;
drop table ssh_keys;
drop table kosh_transfers;
drop table kosh_redirects;
