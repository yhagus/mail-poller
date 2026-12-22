package api

import (
	"github.com/yhagus/mail-poller/internal/extraction"
	"github.com/yhagus/mail-poller/internal/provider"
)

// messageContent returns the parts of a Message that OTPs and links are found in.
func messageContent(m provider.Message) extraction.Message {
	return extraction.Message{Subject: m.Subject, Text: m.Text, HTML: m.HTML}
}

// otpResponse is the OTP of a Message in a response.
type otpResponse struct {
	Status     extraction.Status `json:"status"`
	Value      *string           `json:"value"`      // Null unless the status is "found".
	Candidates []string          `json:"candidates"` // Empty unless the status is "ambiguous".
}

func newOTPResponse(otp extraction.OTP) otpResponse {
	res := otpResponse{Status: otp.Status, Candidates: append([]string{}, otp.Candidates...)}
	if otp.Status == extraction.Found {
		res.Value = &otp.Value
	}
	return res
}

// linkResponse is a link of a Message in a response.
type linkResponse struct {
	URL  string  `json:"url"`
	Text *string `json:"text"`
}

func newLinkResponses(links []extraction.Link) []linkResponse {
	res := []linkResponse{}
	for _, l := range links {
		added := linkResponse{URL: l.URL}
		if l.Text != "" {
			added.Text = &l.Text
		}
		res = append(res, added)
	}
	return res
}
