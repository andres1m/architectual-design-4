package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/andres1m/architectual-design-4/lab3/internal/domain"
	"github.com/stretchr/testify/require"
)

type fakeStore struct {
	fail          string
	saved, logged domain.BidPlaced
}

var errFailure = errors.New("store failed")

func (s *fakeStore) check(step string) error {
	if s.fail == step {
		return errFailure
	}
	return nil
}

func (s *fakeStore) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	return s.check("commit")
}

func (s *fakeStore) GetForUpdate(_ context.Context, id domain.AuctionID) (*domain.Auction, error) {
	price, _ := domain.NewMoney(100)
	return domain.RestoreAuction(id, &domain.Lot{ID: domain.LotID{2}, Price: price}), s.check("load")
}

func (s *fakeStore) Contains(context.Context, domain.AuctionID, domain.BidderID) (bool, error) {
	return s.fail != "absent", s.check("participants")
}

func (s *fakeStore) Save(_ context.Context, event domain.BidPlaced) error {
	s.saved = event
	return s.check("save")
}

func (s *fakeStore) Append(_ context.Context, event domain.BidPlaced) error {
	s.logged = event
	return s.check("journal")
}

func TestHandle(t *testing.T) {
	amount, _ := domain.NewMoney(101)
	cmd := PlaceBidCommand{AuctionID: domain.AuctionID{1}, LotID: domain.LotID{2}, BidderID: domain.BidderID{3}, Amount: amount}
	for _, step := range []string{"success", "absent", "load", "participants", "save", "journal", "commit"} {
		t.Run(step, func(t *testing.T) {
			s := &fakeStore{fail: step}
			event, err := NewPlaceBidHandler(s, s, s, s).Handle(t.Context(), cmd)
			if step == "success" {
				require.NoError(t, err)
				require.NotZero(t, event)
				require.Equal(t, s.saved, event)
				require.Equal(t, s.logged, event)
				return
			}
			require.Zero(t, event)
			if step == "absent" {
				require.ErrorIs(t, err, ErrNotParticipant)
			} else {
				require.ErrorIs(t, err, errFailure)
			}
			if step != "commit" && step != "journal" {
				require.Zero(t, s.logged)
			}
			if step == "absent" || step == "load" || step == "participants" {
				require.Zero(t, s.saved)
			}
		})
	}
}
