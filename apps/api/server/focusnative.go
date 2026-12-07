package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

const (
	focusResponseBound = 8 << 20
	focusMetadataBound = 2 << 20
	focusResponseCap   = "response_bound"
)

type nativeAnswer struct {
	answer func(scope readerScope, target *url.URL) (map[string]any, error)
	bound  int
}

func (s *Server) nativeReaders() map[string]nativeAnswer {
	return map[string]nativeAnswer{
		focusOverviewPath:    {s.readFocusOverview, focusResponseBound},
		focusCommitmentsPath: {s.readFocusCommitments, focusResponseBound},
		focusMarketplacePath: {s.readFocusMarketplace, focusResponseBound},
		focusReceiptsPath:    {s.readFocusReceipts, focusMetadataBound},
		focusStatusPath:      {s.readFocusStatus, focusMetadataBound},
	}
}

func (s *Server) nativeRead(native nativeAnswer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.RLock()
		defer s.domain.RUnlock()
		scope, ok := s.readerGate(w, r)
		if !ok {
			return
		}
		refused := func(status int, code string) {
			writeJSON(w, status, request, map[string]string{"error": code, "request_id": readerRequestHex(request)})
		}
		body, err := native.answer(scope, r.URL)
		var refusal focusRefusal
		switch {
		case errors.As(err, &refusal):
			refused(refusal.status, refusal.code)
		case err != nil:
			refused(http.StatusServiceUnavailable, focusUnavailable)
		default:
			if raw, err := json.Marshal(body); err != nil || len(raw) > native.bound {
				refused(http.StatusServiceUnavailable, focusResponseCap)
				return
			}
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func readerRequestHex(request string) string {
	raw, err := base64.RawURLEncoding.DecodeString(request)
	if err != nil || len(raw) != 16 {
		sum := sha256.Sum256([]byte(request))
		raw = sum[:16]
	}
	return hex.EncodeToString(raw)
}
