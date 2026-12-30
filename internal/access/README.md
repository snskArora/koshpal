# access

The permission model: roles are named sets of permissions, and `Can` is the only place that decides. Roles are reader, writer, maintainer and admin, each including the one before; the owner of a kosh counts as admin. Anyone may read a public kosh.

Being a site admin gives no role: site admins can list and delete koshes on their own page, which does not go through this package.
