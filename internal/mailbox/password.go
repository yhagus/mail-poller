package mailbox

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/store"
)

// ErrPasswordUnreadable means that a saved password can't be decrypted, normally
// because the encryption key has changed. Entering the password again fixes it.
var ErrPasswordUnreadable = errors.New("the saved password can't be decrypted")

// passwordCipher encrypts Mailbox passwords with AES-256-GCM.
type passwordCipher struct {
	aead cipher.AEAD
}

func newPasswordCipher(key config.Secret) (passwordCipher, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return passwordCipher{}, fmt.Errorf("set up password encryption: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return passwordCipher{}, fmt.Errorf("set up password encryption: %w", err)
	}
	return passwordCipher{aead: aead}, nil
}

// encrypt returns password in a form that only decrypt with the same Mailbox ID reads.
func (c passwordCipher) encrypt(mailboxID store.MailboxID, password config.Secret) []byte {
	return c.aead.Seal(nil, nil, password, boundTo(mailboxID))
}

// decrypt returns ErrPasswordUnreadable when encrypted was made with another key, was
// made for another Mailbox, or has been changed.
func (c passwordCipher) decrypt(mailboxID store.MailboxID, encrypted []byte) (config.Secret, error) {
	password, err := c.aead.Open(nil, nil, encrypted, boundTo(mailboxID))
	if err != nil {
		return nil, ErrPasswordUnreadable
	}
	return password, nil
}

// boundTo is the additional authenticated data of a Mailbox's password. It keeps
// anyone who can write to the data file from moving a password to another Mailbox,
// where it would be sent to another mail server.
func boundTo(mailboxID store.MailboxID) []byte {
	return []byte("mailbox password:" + string(mailboxID))
}
