// Package access defines Luma's shared platform and space role policy.
// It works from account identifiers and role names, independent of storage or product.
package access

const (
	RoleOwner    = "owner"
	RoleAdmin    = "space_admin"
	RoleDesigner = "maintainer"
	RoleMember   = "member"
	RoleViewer   = "viewer"
)

func SpaceRole(ownerID, userID int64, membershipRole string) string {
	if userID <= 0 {
		return ""
	}
	if ownerID == userID {
		return RoleOwner
	}
	return membershipRole
}

func ManagesSpace(role string) bool {
	return role == RoleOwner || role == RoleAdmin
}

func WritableMember(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleDesigner, RoleMember:
		return true
	default:
		return false
	}
}

func ManagesMember(actorRole, targetRole, nextRole string) bool {
	if targetRole == RoleOwner || nextRole == RoleOwner {
		return false
	}
	if actorRole == RoleOwner {
		return true
	}
	return actorRole == RoleAdmin && targetRole != RoleAdmin && nextRole != RoleAdmin
}
