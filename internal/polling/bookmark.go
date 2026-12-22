package polling

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"

	"github.com/yhagus/mail-poller/internal/config"
	"github.com/yhagus/mail-poller/internal/provider"
	"github.com/yhagus/mail-poller/internal/store"
)

// bookmarkKeyLabel makes the key for Bookmarks differ from any other key that is derived
// from the encryption key.
const bookmarkKeyLabel = "mail-poller bookmark v1"

// bookmarkSealer turns positions into Bookmarks and back with AES-256-GCM, so that a
// Client can neither read nor change them, and the service doesn't have to store them.
type bookmarkSealer struct {
	aead cipher.AEAD
}

func newBookmarkSealer(encryptionKey config.Secret) (bookmarkSealer, error) {
	const keySize = 32
	key, err := hkdf.Key(sha256.New, encryptionKey, nil, bookmarkKeyLabel, keySize)
	if err != nil {
		return bookmarkSealer{}, fmt.Errorf("derive the key for Bookmarks: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return bookmarkSealer{}, fmt.Errorf("set up Bookmarks: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return bookmarkSealer{}, fmt.Errorf("set up Bookmarks: %w", err)
	}
	return bookmarkSealer{aead: aead}, nil
}

// seal returns the Bookmark for position in a folder of the Mailbox with this ID.
func (s bookmarkSealer) seal(mailboxID store.MailboxID, folder string, position provider.Position) string {
	content := binary.BigEndian.AppendUint32(nil, position.Validity)
	content = binary.BigEndian.AppendUint32(content, position.Number)
	content = append(content, folder...)
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(nil, nil, content, []byte(mailboxID)))
}

// open returns what seal was given, or ErrBookmarkInvalid when bookmark was changed, is
// for another Mailbox, or was made with another encryption key.
func (s bookmarkSealer) open(mailboxID store.MailboxID, bookmark string) (folder string, position provider.Position, err error) {
	sealed, err := base64.RawURLEncoding.DecodeString(bookmark)
	// Different texts can decode to the same bytes, and only one of them is the Bookmark.
	if err != nil || base64.RawURLEncoding.EncodeToString(sealed) != bookmark {
		return "", provider.Position{}, ErrBookmarkInvalid
	}
	content, err := s.aead.Open(nil, nil, sealed, []byte(mailboxID))
	if err != nil {
		return "", provider.Position{}, ErrBookmarkInvalid
	}
	position = provider.Position{
		Validity: binary.BigEndian.Uint32(content),
		Number:   binary.BigEndian.Uint32(content[4:]),
	}
	return string(content[8:]), position, nil
}
