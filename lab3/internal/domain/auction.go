package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type AuctionID uuid.UUID
type LotID uuid.UUID
type BidID uuid.UUID
type BidderID uuid.UUID

var ErrLotNotActive = errors.New("lot is not active")

type BidTooLowError struct{ CurrentPrice Money }

func (*BidTooLowError) Error() string { return "bid must exceed current price" }

type Bid struct {
	ID        BidID
	BidderID  BidderID
	Amount    Money
	CreatedAt time.Time
}

type BidPlaced struct {
	AuctionID AuctionID
	LotID     LotID
	Bid       Bid
}

type Lot struct {
	ID           LotID
	Price        Money
	LeadingBidID BidID
}

type Auction struct {
	id     AuctionID
	active Lot
	open   bool
}

func RestoreAuction(id AuctionID, active *Lot) *Auction {
	a := &Auction{id: id}
	if active != nil {
		a.active = *active
		a.open = true
	}
	return a
}

func (a *Auction) PlaceBid(lot LotID, bidder BidderID, amount Money) (BidPlaced, error) {
	if !a.open || a.active.ID != lot {
		return BidPlaced{}, ErrLotNotActive
	}
	if !amount.IsPositive() {
		return BidPlaced{}, ErrInvalidAmount
	}
	if !amount.Exceeds(a.active.Price) {
		return BidPlaced{}, &BidTooLowError{CurrentPrice: a.active.Price}
	}

	bid := Bid{ID: BidID(uuid.New()), BidderID: bidder, Amount: amount, CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	a.active.Price = amount
	a.active.LeadingBidID = bid.ID
	return BidPlaced{AuctionID: a.id, LotID: lot, Bid: bid}, nil
}
