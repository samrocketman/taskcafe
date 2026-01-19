//go:generate sh ../scripts/genSchema.sh
//go:generate go run github.com/99designs/gqlgen

package graph

import (
	"strings"
	"sync"

	"github.com/jordanknott/taskcafe/internal/db"
	"github.com/jordanknott/taskcafe/internal/utils"
)

// Resolver handles resolving GraphQL queries & mutations
type Resolver struct {
	Repository  db.Repository
	EmailConfig utils.EmailConfig
	BasePrefix  string
	mu          sync.Mutex
}

// PrefixURL prepends the base prefix to a URL path if needed
func (r *Resolver) PrefixURL(url string) string {
	if r.BasePrefix == "" || r.BasePrefix == "/" {
		return url
	}
	// Don't double-prefix
	if strings.HasPrefix(url, r.BasePrefix) {
		return url
	}
	// Ensure base prefix ends with /
	prefix := r.BasePrefix
	if !strings.HasSuffix(prefix, "/") {
		prefix = prefix + "/"
	}
	// Remove leading / from URL if present
	if strings.HasPrefix(url, "/") {
		url = url[1:]
	}
	return prefix + url
}

// CreateProfileIcon creates a ProfileIcon with properly prefixed URL
func (r *Resolver) CreateProfileIcon(avatarURL *string, initials *string, bgColor *string) *ProfileIcon {
	var url *string
	if avatarURL != nil && *avatarURL != "" {
		prefixed := r.PrefixURL(*avatarURL)
		url = &prefixed
	}
	return &ProfileIcon{url, initials, bgColor}
}
