package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/andres1m/architectual-design-4/lab3/internal/adapter/postgres/sqlc"
	"github.com/andres1m/architectual-design-4/lab3/internal/domain"
	"github.com/andres1m/architectual-design-4/lab3/internal/usecase"
	"github.com/google/uuid"
)

func (s *Store) GetForUpdate(ctx context.Context, id domain.AuctionID) (*domain.Auction, error) {
	q, err := s.txQueries(ctx)
	if err != nil {
		return nil, err
	}
	active, err := q.LockAuction(ctx, uuid.UUID(id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, usecase.ErrAuctionNotFound
	}
	if err != nil {
		return nil, err
	}
	if !active {
		return domain.RestoreAuction(id, nil), nil
	}

	// A separate READ COMMITTED statement sees the previous lock holder's bid.
	row, err := q.OpenLot(ctx, uuid.UUID(id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RestoreAuction(id, nil), nil
	}
	if err != nil {
		return nil, err
	}
	price, err := domain.NewMoney(row.CurrentPrice)
	if err != nil {
		return nil, err
	}
	return domain.RestoreAuction(id, &domain.Lot{
		ID: domain.LotID(row.ID), Price: price, LeadingBidID: domain.BidID(row.LeadingBidID.UUID),
	}), nil
}

func (s *Store) Contains(ctx context.Context, id domain.AuctionID, user domain.BidderID) (bool, error) {
	q, err := s.txQueries(ctx)
	if err != nil {
		return false, err
	}
	return q.Contains(ctx, sqlc.ContainsParams{AuctionID: uuid.UUID(id), UserID: uuid.UUID(user)})
}

func (s *Store) Save(ctx context.Context, e domain.BidPlaced) error {
	q, err := s.txQueries(ctx)
	if err != nil {
		return err
	}
	bid := sqlc.InsertBidParams{
		AuctionID: uuid.UUID(e.AuctionID), LotID: uuid.UUID(e.LotID), ID: uuid.UUID(e.Bid.ID),
		BidderID: uuid.UUID(e.Bid.BidderID), Amount: e.Bid.Amount.Kopecks(), CreatedAt: e.Bid.CreatedAt,
	}
	if err := q.InsertBid(ctx, bid); err != nil {
		return err
	}
	n, err := q.UpdateLeader(ctx, sqlc.UpdateLeaderParams{
		AuctionID: bid.AuctionID, ID: bid.LotID, CurrentPrice: bid.Amount,
		LeadingBidID: uuid.NullUUID{UUID: bid.ID, Valid: true},
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrLotNotActive
	}
	return nil
}

func (s *Store) Append(ctx context.Context, e domain.BidPlaced) error {
	q, err := s.txQueries(ctx)
	if err != nil {
		return err
	}
	return q.AppendEvent(ctx, sqlc.AppendEventParams{AuctionID: uuid.UUID(e.AuctionID), BidID: uuid.UUID(e.Bid.ID)})
}
