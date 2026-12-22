package imap

import (
	"cmp"
	"context"
	"slices"
	"strings"

	goimap "github.com/emersion/go-imap/v2"

	"github.com/yhagus/mail-poller/internal/provider"
)

// roles are the attributes that tell what a folder is for (RFC 6154).
var roles = map[goimap.MailboxAttr]provider.Role{
	goimap.MailboxAttrJunk:    provider.RoleJunk,
	goimap.MailboxAttrSent:    provider.RoleSent,
	goimap.MailboxAttrDrafts:  provider.RoleDrafts,
	goimap.MailboxAttrTrash:   provider.RoleTrash,
	goimap.MailboxAttrArchive: provider.RoleArchive,
}

// Folders implements provider.Session.
func (s *session) Folders(ctx context.Context) ([]provider.Folder, error) {
	return within(ctx, s.link, readTimeout, func() ([]provider.Folder, error) {
		options, err := s.listOptions()
		if err != nil {
			return nil, provider.ErrUnreachable
		}
		listed, err := s.client.List("", "*", options).Collect()
		if err != nil {
			return nil, provider.ErrUnreachable
		}
		slices.SortFunc(listed, compareFolders)

		var folders []provider.Folder
		for _, data := range listed {
			if canBeOpened(data) {
				folders = append(folders, provider.Folder{Name: data.Mailbox, Role: roleOf(data)})
			}
		}
		return folders, nil
	})
}

// listOptions asks for what each folder is for if the server understands that. Any other
// server refuses the whole command, but may tell it without being asked.
//
// It doesn't use client.Caps, which can still return what the server could do before the
// login.
func (s *session) listOptions() (*goimap.ListOptions, error) {
	capabilities, err := s.client.Capability().Wait()
	if err != nil {
		return nil, err
	}
	knowsRoles := capabilities.Has(goimap.CapListExtended) && capabilities.Has(goimap.CapSpecialUse)
	return &goimap.ListOptions{ReturnSpecialUse: knowsRoles}, nil
}

// canBeOpened reports whether a folder is more than a step in the names of the folders
// in it.
func canBeOpened(folder *goimap.ListData) bool {
	return !slices.Contains(folder.Attrs, goimap.MailboxAttrNoSelect) &&
		!slices.Contains(folder.Attrs, goimap.MailboxAttrNonExistent)
}

func roleOf(folder *goimap.ListData) provider.Role {
	if folder.Mailbox == provider.Inbox { // go-imap writes it like this in any case.
		return provider.RoleInbox
	}
	for _, attr := range folder.Attrs {
		if role, ok := roles[attr]; ok {
			return role
		}
	}
	return ""
}

// compareFolders sorts by name without regard to case, and a folder right before the ones
// in it.
func compareFolders(a, b *goimap.ListData) int {
	return slices.CompareFunc(namesIn(a), namesIn(b), func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
	})
}

// namesIn returns the names that the name of a folder consists of, starting with that of
// the outermost folder. The Inbox is "" there, which comes before all others.
func namesIn(folder *goimap.ListData) []string {
	names := []string{folder.Mailbox}
	if folder.Delim != 0 {
		names = strings.Split(folder.Mailbox, string(folder.Delim))
	}
	if strings.EqualFold(names[0], provider.Inbox) {
		names[0] = ""
	}
	return names
}
