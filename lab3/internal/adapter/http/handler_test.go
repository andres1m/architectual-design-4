package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andres1m/architectual-design-4/lab3/internal/domain"
	"github.com/andres1m/architectual-design-4/lab3/internal/usecase"
	"github.com/stretchr/testify/require"
)

type stub struct{ err error }

func (s stub) Handle(context.Context, usecase.PlaceBidCommand) (domain.BidPlaced, error) {
	return domain.BidPlaced{}, s.err
}

func TestPlaceBid(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	const valid = `{"amount":1}`
	price, _ := domain.NewMoney(10)
	for _, tc := range []struct {
		user, body string
		err        error
		status     int
		code       string
	}{
		{"", valid, nil, 401, "unauthorized"},
		{"bad", valid, nil, 400, "invalid_id"},
		{id, "{", nil, 400, "invalid_request"},
		{id, "{}", nil, 400, "invalid_request"},
		{id, valid + valid, nil, 400, "invalid_request"},
		{id, `{"amount":1,"extra":2}`, nil, 400, "invalid_request"},
		{id, `{"amount":0}`, nil, 422, "invalid_amount"},
		{id, valid, usecase.ErrNotParticipant, 403, "not_participant"},
		{id, valid, usecase.ErrAuctionNotFound, 404, "auction_not_found"},
		{id, valid, domain.ErrLotNotActive, 409, "lot_not_active"},
		{id, valid, &domain.BidTooLowError{CurrentPrice: price}, 409, "bid_too_low"},
		{id, valid, errors.New("private details"), 500, "internal_error"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/api/v1/auctions/"+id+"/lots/"+id+"/bids", strings.NewReader(tc.body))
			req.Header.Set("X-User-ID", tc.user)
			rec := httptest.NewRecorder()
			New(stub{tc.err}).ServeHTTP(rec, req)
			require.Equal(t, tc.status, rec.Code)
			require.Contains(t, rec.Body.String(), `"code":"`+tc.code+`"`)
			require.NotContains(t, rec.Body.String(), "private details")
		})
	}
}
