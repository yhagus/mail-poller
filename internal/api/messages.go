package api

import (
	"time"

	"github.com/yhagus/mail-poller/internal/provider"
)

// messageResponse is a Message in a response.
type messageResponse struct {
	Sender     *addressResponse  `json:"sender"`
	Recipients []addressResponse `json:"recipients"`
	Subject    string            `json:"subject"`
	ReceivedAt time.Time         `json:"receivedAt"`
	Text       *string           `json:"text"`
	HTML       *string           `json:"html"`
}

type addressResponse struct {
	Address string  `json:"address"`
	Name    *string `json:"name"`
}

func newMessageResponse(m provider.Message) messageResponse {
	res := messageResponse{
		Recipients: []addressResponse{},
		Subject:    m.Subject,
		ReceivedAt: m.ReceivedAt,
		Text:       m.Text,
		HTML:       m.HTML,
	}
	if m.Sender != nil {
		res.Sender = new(newAddressResponse(*m.Sender))
	}
	for _, recipient := range m.Recipients {
		res.Recipients = append(res.Recipients, newAddressResponse(recipient))
	}
	return res
}

func newAddressResponse(a provider.Address) addressResponse {
	res := addressResponse{Address: a.Address}
	if a.Name != "" {
		res.Name = &a.Name
	}
	return res
}
