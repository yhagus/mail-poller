package provider

import "time"

// Position is a place in a folder. The mail server numbers Messages in the order they
// arrive, so no clock is involved.
type Position struct {
	// Validity identifies the folder's numbering. Positions with another Validity have
	// nothing to do with each other.
	Validity uint32
	// Number is that of a Message, or 0 for the place before the first one. It isn't
	// used again after its Message is gone.
	Number uint32
}

// Header is what is known of a Message without reading its body.
type Header struct {
	Position   Position
	Sender     *Address  // Nil when the Message doesn't name one.
	Recipients []Address // Those in To, then those in Cc.
	// DeliveredTo has the addresses that mail servers noted when they delivered the
	// Message. They can differ from Recipients, for example after an alias or a Bcc.
	DeliveredTo []string
	Subject     string
	ReceivedAt  time.Time // When it arrived, by the mail server's clock.
}

// Page is a part of the Messages in a folder, newest first.
type Page struct {
	Headers  []Header
	HasOlder bool // Whether the folder has Messages older than these.
}

// Address is an email address, with the name written next to it if there is one.
type Address struct {
	Address string
	Name    string
}

// Message is a Message with its body, decoded to UTF-8. Lines end with "\n".
type Message struct {
	Header
	Text *string // Nil when the Message has no plain text.
	HTML *string // Nil when the Message has no HTML.
}
