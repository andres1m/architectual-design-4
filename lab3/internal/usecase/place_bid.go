package usecase

import (
	"context"
	"errors"

	"github.com/andres1m/architectual-design-4/lab3/internal/domain"
)

var (
	ErrAuctionNotFound = errors.New("auction not found")
	ErrNotParticipant  = errors.New("user has not joined this auction")
)

type TransactionManager interface {
	WithinTransaction(ctx context.Context, fn func(context.Context) error) error
}

type AuctionRepository interface {
	GetForUpdate(context.Context, domain.AuctionID) (*domain.Auction, error)
	Save(context.Context, domain.BidPlaced) error
}

type Participants interface {
	Contains(context.Context, domain.AuctionID, domain.BidderID) (bool, error)
}

type EventJournal interface {
	Append(context.Context, domain.BidPlaced) error
}

type PlaceBidCommand struct {
	AuctionID domain.AuctionID
	LotID     domain.LotID
	BidderID  domain.BidderID
	Amount    domain.Money
}

type PlaceBidHandler struct {
	tx           TransactionManager
	auctions     AuctionRepository
	participants Participants
	journal      EventJournal
}

func NewPlaceBidHandler(tx TransactionManager, auctions AuctionRepository, participants Participants, journal EventJournal) *PlaceBidHandler {
	return &PlaceBidHandler{tx: tx, auctions: auctions, participants: participants, journal: journal}
}

func (h *PlaceBidHandler) Handle(ctx context.Context, cmd PlaceBidCommand) (domain.BidPlaced, error) {
	var event domain.BidPlaced
	err := h.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		a, err := h.auctions.GetForUpdate(ctx, cmd.AuctionID)
		if err != nil {
			return err
		}
		joined, err := h.participants.Contains(ctx, cmd.AuctionID, cmd.BidderID)
		if err != nil {
			return err
		}
		if !joined {
			return ErrNotParticipant
		}
		event, err = a.PlaceBid(cmd.LotID, cmd.BidderID, cmd.Amount)
		if err != nil {
			return err
		}
		if err = h.auctions.Save(ctx, event); err != nil {
			return err
		}
		return h.journal.Append(ctx, event)
	})
	if err != nil {
		return domain.BidPlaced{}, err
	}
	return event, nil
}
