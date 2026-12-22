package api

import (
	"time"

	"github.com/yhagus/mail-poller/internal/provider"
)

// headerResponse is a Message without its body in a response.
type headerResponse struct {
	Sender     *addressResponse  `json:"sender"`
	Recipients []addressResponse `json:"recipients"`
	Subject    string            `json:"subject"`
	ReceivedAt time.Time         `json:"receivedAt"`
}

// messageResponse is a Message in a response.
type messageResponse struct {
	headerResponse
	Text *string `json:"text"`
	HTML *string `json:"html"`
}

type addressResponse struct {
	Address string  `json:"address"`
	Name    *string `json:"name"`
}

func newMessageResponse(m provider.Message) messageResponse {
	return messageResponse{headerResponse: newHeaderResponse(m.Header), Text: m.Text, HTML: m.HTML}
}

func newHeaderResponse(h provider.Header) headerResponse {
	res := headerResponse{
		Recipients: []addressResponse{},
		Subject:    h.Subject,
		ReceivedAt: h.ReceivedAt,
	}
	if h.Sender != nil {
		res.Sender = new(newAddressResponse(*h.Sender))
	}
	for _, recipient := range h.Recipients {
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
