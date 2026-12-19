package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/andres1m/architectual-design-4/lab3/internal/domain"
	"github.com/andres1m/architectual-design-4/lab3/internal/usecase"
	"github.com/google/uuid"
)

type BidHandler interface {
	Handle(context.Context, usecase.PlaceBidCommand) (domain.BidPlaced, error)
}

func New(handler BidHandler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /api/v1/auctions/{auction_id}/lots/{lot_id}/bids", func(w http.ResponseWriter, r *http.Request) {
		placeBid(w, r, handler)
	})
	return mux
}

type bidResponse struct {
	BidID     uuid.UUID `json:"bid_id"`
	LotID     uuid.UUID `json:"lot_id"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}

func placeBid(w http.ResponseWriter, r *http.Request, h BidHandler) {
	user := r.Header.Get("X-User-ID")
	if user == "" {
		fail(w, 401, "unauthorized", "Укажите X-User-ID")
		return
	}
	bidder, err1 := uuid.Parse(user)
	auction, err2 := uuid.Parse(r.PathValue("auction_id"))
	lot, err3 := uuid.Parse(r.PathValue("lot_id"))
	if err1 != nil || err2 != nil || err3 != nil {
		fail(w, 400, "invalid_id", "Ожидается UUID")
		return
	}
	var body struct {
		Amount *int64 `json:"amount"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&body) != nil || body.Amount == nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid_request", "Ожидается JSON с целым полем amount")
		return
	}
	amount, err := domain.NewMoney(*body.Amount)
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	event, err := h.Handle(ctx, usecase.PlaceBidCommand{
		AuctionID: domain.AuctionID(auction), LotID: domain.LotID(lot), BidderID: domain.BidderID(bidder), Amount: amount,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 201, bidResponse{BidID: uuid.UUID(event.Bid.ID), LotID: uuid.UUID(event.LotID), Amount: event.Bid.Amount.Kopecks(), CreatedAt: event.Bid.CreatedAt})
}

type problem struct {
	Code         string `json:"code"`
	Message      string `json:"message"`
	CurrentPrice int64  `json:"current_price,omitempty"`
}

func writeError(w http.ResponseWriter, err error) {
	var low *domain.BidTooLowError
	switch {
	case errors.As(err, &low):
		writeJSON(w, 409, problem{Code: "bid_too_low", Message: "Ставка должна превышать текущую цену", CurrentPrice: low.CurrentPrice.Kopecks()})
	case errors.Is(err, domain.ErrLotNotActive):
		fail(w, 409, "lot_not_active", "Лот закрыт или сменился")
	case errors.Is(err, domain.ErrInvalidAmount):
		fail(w, 422, "invalid_amount", "Сумма должна быть положительной")
	case errors.Is(err, usecase.ErrNotParticipant):
		fail(w, 403, "not_participant", "Пользователь не присоединился к аукциону")
	case errors.Is(err, usecase.ErrAuctionNotFound):
		fail(w, 404, "auction_not_found", "Аукцион не найден")
	default:
		slog.Error("place bid", "error", err)
		fail(w, 500, "internal_error", "Внутренняя ошибка")
	}
}

func fail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, problem{Code: code, Message: message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "error", err)
	}
}
