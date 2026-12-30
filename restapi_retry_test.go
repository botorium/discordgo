package discordgo

import (
	"errors"
	"io/ioutil"
	"net/http"
	"strings"
	"testing"
)

type statusTransport struct {
	status int
	body   string
	calls  int
}

func (s *statusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.calls++
	return &http.Response{
		StatusCode: s.status, Status: "502 Bad Gateway", Header: http.Header{},
		Body: ioutil.NopCloser(strings.NewReader(s.body)), Request: req,
	}, nil
}

func TestRetriesExhaustedIsRESTError(t *testing.T) {
	for _, tt := range []struct {
		body    string
		options []RequestOption
		calls   int
		message string // decoded from the body; "" when it is not Discord's JSON
	}{
		{body: "<html>", calls: 4},
		{body: "<html>", options: []RequestOption{WithRestRetries(0)}, calls: 1},
		{body: `{"message": "upstream", "code": 0}`, options: []RequestOption{WithRestRetries(1)}, calls: 2, message: "upstream"},
	} {
		s, err := New("Bot x")
		if err != nil {
			t.Fatal(err)
		}
		rt := &statusTransport{status: http.StatusBadGateway, body: tt.body}
		s.Client = &http.Client{Transport: rt}

		_, err = s.Request("GET", "https://discord.test/x", nil, tt.options...)
		if err == nil || err.Error() != "Exceeded Max retries HTTP 502 Bad Gateway, "+tt.body {
			t.Errorf("callers match on this text, it must not change: %v", err)
		}
		var rest *RESTError
		if !errors.As(err, &rest) || rest.Response.StatusCode != http.StatusBadGateway || string(rest.ResponseBody) != tt.body {
			t.Errorf("want a *RESTError with status and body, got %#v", err)
		} else if got := rest.Message; (got == nil) != (tt.message == "") || got != nil && got.Message != tt.message {
			t.Errorf("message: %+v", got)
		}
		if rt.calls != tt.calls {
			t.Errorf("%d requests, want %d", rt.calls, tt.calls)
		}
	}
}
