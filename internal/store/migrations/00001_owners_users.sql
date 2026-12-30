-- +goose Up
create table owners (
    id         uuid primary key default gen_random_uuid(),
    kind       text not null check (kind in ('user', 'org')),
    name       text not null check (name ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,38}$'),
    created_at timestamptz not null default now()
);

create unique index owners_name_lower_key on owners (lower(name));

create table users (
    id           uuid primary key references owners (id) on delete cascade,
    oidc_issuer  text,
    oidc_subject text,
    email        text not null default '',
    display_name text not null default '',
    site_admin   boolean not null default false,
    created_at   timestamptz not null default now(),
    unique (oidc_issuer, oidc_subject)
);

-- +goose Down
drop table users;
drop table owners;
