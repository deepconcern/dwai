package genqlient

import (
	"errors"
	"net/http"

	"github.com/deepconcern/dwai/dwai-api/internal/workerauth"
)

type AuthTransport struct {
	Base http.RoundTripper
}

type WorkerHeadersKey struct{}

var ErrMissingKey = errors.New("missing worker key")

func (t *AuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	reqCopy := req.Clone(req.Context())

	headers, ok := req.Context().Value(WorkerHeadersKey{}).(http.Header)
	if !ok {
		return nil, ErrMissingKey
	}
	for _, name := range []string{"Authorization", workerauth.AssignmentHeader} {
		for _, value := range headers.Values(name) {
			reqCopy.Header.Add(name, value)
		}
	}

	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}

	return base.RoundTrip(reqCopy)
}
