package access

import "slices"

type Permission string

const (
	ContentRead  Permission = "kosh.content.read"
	ContentWrite Permission = "kosh.content.write"
	SecretsRead  Permission = "kosh.secrets.read"
	SecretsWrite Permission = "kosh.secrets.write"
	Settings     Permission = "kosh.settings.write"
	Mirror       Permission = "kosh.mirror.write"
	Members      Permission = "kosh.members.write"
	Transfer     Permission = "kosh.transfer"
	Delete       Permission = "kosh.delete"
)

type Role string

const (
	None       Role = ""
	Reader     Role = "reader"
	Writer     Role = "writer"
	Maintainer Role = "maintainer"
	Admin      Role = "admin"
)

// Roles lists the assignable roles, weakest first.
var Roles = []Role{Reader, Writer, Maintainer, Admin}

var grants = map[Role][]Permission{
	Reader:     {ContentRead},
	Writer:     {ContentRead, ContentWrite},
	Maintainer: {ContentRead, ContentWrite, SecretsRead, SecretsWrite},
	Admin:      {ContentRead, ContentWrite, SecretsRead, SecretsWrite, Settings, Mirror, Members, Transfer, Delete},
}

func (r Role) Valid() bool { return slices.Contains(Roles, r) }

// Can is the only place that decides what a role may do. Reading a public kosh needs no role.
func Can(role Role, private bool, p Permission) bool {
	if p == ContentRead && !private {
		return true
	}
	return slices.Contains(grants[role], p)
}
