package provider

// Inbox is the name of the folder that new Messages arrive in, with every Provider.
const Inbox = "INBOX"

// Folder is a folder of a Mailbox.
type Folder struct {
	// Name is what the other methods of a Session take. That of a folder in another one
	// starts with the name of the outer folder and a separator, which differs per server.
	Name string
	Role Role // Empty when the mail server doesn't tell.
}

// Role is what a folder is for.
type Role string

// The roles of folders. A folder with another purpose has none of them.
const (
	RoleInbox   Role = "inbox"
	RoleJunk    Role = "junk"
	RoleSent    Role = "sent"
	RoleDrafts  Role = "drafts"
	RoleTrash   Role = "trash"
	RoleArchive Role = "archive"
)
