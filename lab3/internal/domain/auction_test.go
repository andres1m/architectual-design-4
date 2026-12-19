package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMoney(t *testing.T) {
	for _, n := range []int64{-1, 0} {
		_, err := NewMoney(n)
		require.ErrorIs(t, err, ErrInvalidAmount)
	}
	m, err := NewMoney(1)
	require.NoError(t, err)
	require.EqualValues(t, 1, m.Kopecks())
}

func TestPlaceBid(t *testing.T) {
	lot := Lot{ID: LotID{2}, Price: Money{100}}
	bidder := BidderID{3}
	a := RestoreAuction(AuctionID{1}, &lot)
	event, err := a.PlaceBid(lot.ID, bidder, Money{101})
	require.NoError(t, err)
	require.Equal(t, a.id, event.AuctionID)
	require.Equal(t, lot.ID, event.LotID)
	require.Equal(t, bidder, event.Bid.BidderID)
	require.NotZero(t, event.Bid.ID)
	require.NotZero(t, event.Bid.CreatedAt)
	require.Equal(t, Money{101}, event.Bid.Amount)
	require.Equal(t, event.Bid.ID, a.active.LeadingBidID)
	require.Equal(t, event.Bid.Amount, a.active.Price)
	for _, tc := range []struct {
		name   string
		active bool
		id     LotID
		amount Money
		want   error
	}{
		{"lower", true, lot.ID, Money{100}, nil},
		{"equal", true, lot.ID, Money{101}, nil},
		{"zero", true, lot.ID, Money{}, ErrInvalidAmount},
		{"changed", true, LotID{4}, Money{102}, ErrLotNotActive},
		{"closed", false, lot.ID, Money{102}, ErrLotNotActive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subject := *a
			if !tc.active {
				subject = *RestoreAuction(a.id, nil)
			}
			before := subject
			e, err := subject.PlaceBid(tc.id, bidder, tc.amount)
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
			} else {
				var low *BidTooLowError
				require.ErrorAs(t, err, &low)
				require.Equal(t, Money{101}, low.CurrentPrice)
			}
			require.Zero(t, e)
			require.Equal(t, before, subject)
		})
	}
}
