package imap

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"mime"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset" // Also makes go-message know more than UTF-8.
	"github.com/emersion/go-message/textproto"

	"github.com/yhagus/mail-poller/internal/provider"
)

// deliveryFields are the header fields in which mail servers note the address that they
// delivered a Message to.
var deliveryFields = []string{
	"Delivered-To",   // Postfix, qmail, Gmail and others: the address in the end.
	"X-Original-To",  // Postfix: the address before aliases.
	"Envelope-To",    // Exim.
	"X-Envelope-To",  // Sendmail and filters such as amavis.
	"X-Delivered-To", // Cyrus.
}

// headerFields are the header fields that provider.Header comes from.
var headerFields = append([]string{"From", "To", "Cc", "Subject"}, deliveryFields...)

// maxDepth is how deep parts can be nested. It keeps a hostile Message from using up
// memory with every level.
const maxDepth = 20

var errTooDeep = errors.New("parts are nested too deep")

// rawMessage is a Message, or only its header, as the mail server sent it.
type rawMessage struct {
	number     uint32
	receivedAt time.Time
	content    []byte
}

// header decodes the header. What is malformed is skipped.
func (raw rawMessage) header(validity uint32) provider.Header {
	fields, _ := splitHeader(raw.content)
	return raw.decodeHeader(fields, validity)
}

func (raw rawMessage) decodeHeader(fields message.Header, validity uint32) provider.Header {
	header := provider.Header{
		Position:   provider.Position{Validity: validity, Number: raw.number},
		Recipients: append(addressesIn(fields, "To"), addressesIn(fields, "Cc")...),
		Subject:    decodeWords(fields.Get("Subject")),
		ReceivedAt: raw.receivedAt.UTC(),
	}
	if senders := addressesIn(fields, "From"); len(senders) > 0 {
		header.Sender = &senders[0]
	}
	for _, field := range deliveryFields {
		for _, delivered := range addressesIn(fields, field) {
			header.DeliveredTo = append(header.DeliveredTo, delivered.Address)
		}
	}
	return header
}

// message decodes the Message. What is malformed is skipped.
func (raw rawMessage) message(validity uint32) provider.Message {
	fields, body := splitHeader(raw.content)
	var text, html []string // Of every part, in order.

	// An unknown character set or transfer encoding is an error, but the part is there and
	// holds its text as it was sent. Any other error ends the Message early.
	root, _ := message.New(fields, body)
	_ = root.Walk(func(path []int, part *message.Entity, _ error) error {
		if len(path) > maxDepth {
			return errTooDeep
		}
		if isAttachment(part.Header) {
			return nil
		}
		switch mediaType(part.Header) {
		case "text/plain":
			text = append(text, readText(part.Body))
		case "text/html":
			html = append(html, readText(part.Body))
		}
		return nil
	})
	return provider.Message{Header: raw.decodeHeader(fields, validity), Text: joinParts(text), HTML: joinParts(html)}
}

// splitHeader returns the header fields of content and its body. It skips lines that
// aren't fields, where textproto.ReadHeader gives up.
func splitHeader(content []byte) (message.Header, io.Reader) {
	type field struct{ name, value string }
	var fields []field
	reader := bufio.NewReader(bytes.NewReader(content))
	for {
		// After an error, reader is behind the malformed line. At the end of content there
		// is no error, so this ends.
		part, err := textproto.ReadHeader(reader)
		for f := part.Fields(); f.Next(); {
			fields = append(fields, field{f.Key(), f.Value()})
		}
		if err == nil {
			break
		}
	}
	var header message.Header
	for _, f := range slices.Backward(fields) {
		header.Add(f.name, f.value) // Puts it in front of the others.
	}
	return header, reader
}

// mediaType returns the type of a part, such as "text/plain".
func mediaType(header message.Header) string {
	value, _, _ := header.ContentType()
	// It is the whole field when a parameter is malformed.
	value, _, _ = strings.Cut(value, ";")
	return strings.ToLower(strings.TrimSpace(value))
}

func isAttachment(header message.Header) bool {
	disposition, _, _ := strings.Cut(header.Get("Content-Disposition"), ";")
	return strings.EqualFold(strings.TrimSpace(disposition), "attachment")
}

// readText returns the text in body. When the body is malformed or cut off, that is what
// comes before the problem.
func readText(body io.Reader) string {
	content, _ := io.ReadAll(body)
	return strings.ReplaceAll(validUTF8(string(content)), "\r\n", "\n")
}

// joinParts returns one text for all parts of the same type, or nil when there are none.
func joinParts(parts []string) *string {
	if len(parts) == 0 {
		return nil
	}
	return new(strings.Join(parts, "\n"))
}

// validUTF8 replaces what isn't UTF-8, which is all that can be done about text in an
// unknown character set. Its digits and Latin letters are nearly always readable.
func validUTF8(text string) string {
	return strings.ToValidUTF8(text, "\uFFFD")
}

// headerWords decodes the encoded words in header fields. It leaves the text in an
// unknown character set as it is.
var headerWords = &mime.WordDecoder{CharsetReader: func(name string, input io.Reader) (io.Reader, error) {
	if decoded, err := charset.Reader(name, input); err == nil {
		return decoded, nil
	}
	return input, nil
}}

// decodeWords decodes a header field, or returns it as it is when that fails.
func decodeWords(value string) string {
	decoded, err := headerWords.DecodeHeader(value)
	if err != nil {
		decoded = value
	}
	return validUTF8(decoded)
}

// addressesIn returns the addresses in every field with this name.
func addressesIn(header message.Header, field string) []provider.Address {
	var addresses []provider.Address
	for fields := header.FieldsByKey(field); fields.Next(); {
		addresses = append(addresses, parseAddresses(fields.Value())...)
	}
	return addresses
}

// looseAddress finds an address, with the name before it when it is in angle brackets.
var looseAddress = regexp.MustCompile(`([^<>]*)<([^<>\s@]+@[^<>\s@]+)>|([^<>\s@:"]+@[^<>\s@:"]+)`)

// parseAddresses returns the addresses in a header field. net/mail refuses the whole
// list for one mistake, such as a name with an "@" that isn't quoted. In such a list
// this takes whatever looks like an address, at most one between two commas.
func parseAddresses(value string) []provider.Address {
	var addresses []provider.Address
	parser := mail.AddressParser{WordDecoder: headerWords}
	if parsed, err := parser.ParseList(value); err == nil {
		for _, a := range parsed {
			addresses = append(addresses, provider.Address{Address: a.Address, Name: validUTF8(a.Name)})
		}
		return addresses
	}
	isSeparator := func(r rune) bool { return r == ',' || r == ';' }
	for entry := range strings.FieldsFuncSeq(value, isSeparator) {
		if match := looseAddress.FindStringSubmatch(entry); match != nil {
			name, address := strings.Trim(match[1], " \t\""), match[2]+match[3]
			addresses = append(addresses, provider.Address{Address: validUTF8(address), Name: decodeWords(name)})
		}
	}
	return addresses
}
