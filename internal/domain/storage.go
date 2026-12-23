package domain

import (
	"net/url"
	"strings"
)

func (f FileManagerSettings) SameAccount(other FileManagerSettings) bool {
	a, e := url.Parse(f.Endpoint)
	b, err := url.Parse(other.Endpoint)
	return e == nil && err == nil && a.Host != "" && a.User == nil && b.User == nil && f.AccessKey != "" && f.AccessKey == other.AccessKey && strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func (u *UserWorkspace) FilesAllowed(write bool) bool {
	if u == nil {
		return false
	}
	for _, r := range []PermissionResource{PermissionResourceTemplates, PermissionResourceBlog} {
		if u.HasPermission(r, PermissionTypeWrite) || (!write && u.HasPermission(r, PermissionTypeRead)) {
			return true
		}
	}
	return false
}
