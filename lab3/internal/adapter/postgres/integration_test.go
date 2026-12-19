//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	httpapi "github.com/andres1m/architectual-design-4/lab3/internal/adapter/http"
	"github.com/andres1m/architectual-design-4/lab3/internal/adapter/postgres"
	"github.com/andres1m/architectual-design-4/lab3/internal/domain"
	"github.com/andres1m/architectual-design-4/lab3/internal/usecase"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	pg "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const prefix = "00000000-0000-4000-8000-00000000000"

func database(t *testing.T) *sql.DB {
	t.Helper()
	ctx := t.Context()
	container, err := pg.Run(ctx, "postgres:18", pg.BasicWaitStrategies())
	require.NoError(t, err)
	testcontainers.CleanupContainer(t, container)
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	db, err := sql.Open("pgx", url)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	require.NoError(t, goose.UpContext(ctx, db, "../../../migrations"))
	seed, err := os.ReadFile("../../../seed.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(seed))
	require.NoError(t, err)
	return db
}

type membership struct {
	auction domain.AuctionID
	user    domain.BidderID
}

type members map[membership]bool

func (m members) Contains(_ context.Context, auction domain.AuctionID, user domain.BidderID) (bool, error) {
	return m[membership{auction, user}], nil
}

type brokenJournal struct{}

var errJournal = errors.New("journal unavailable")

func (brokenJournal) Append(context.Context, domain.BidPlaced) error { return errJournal }

func TestTrading(t *testing.T) {
	db := database(t)
	store := postgres.New(db)
	amount, _ := domain.NewMoney(150000)
	cmd := usecase.PlaceBidCommand{
		AuctionID: domain.AuctionID(uuid.MustParse(prefix + "1")),
		LotID:     domain.LotID(uuid.MustParse(prefix + "2")),
		BidderID:  domain.BidderID(uuid.MustParse(prefix + "4")),
		Amount:    amount,
	}
	h := usecase.NewPlaceBidHandler(store, store, store, store)
	second := domain.BidderID(uuid.MustParse(prefix + "5"))
	t.Run("participant and active lot", func(t *testing.T) {
		outsider := cmd
		outsider.BidderID = domain.BidderID(uuid.MustParse(prefix + "6"))
		_, err := h.Handle(t.Context(), outsider)
		require.ErrorIs(t, err, usecase.ErrNotParticipant)

		stale := cmd
		stale.LotID = domain.LotID(uuid.MustParse(prefix + "3"))
		_, err = h.Handle(t.Context(), stale)
		require.ErrorIs(t, err, domain.ErrLotNotActive)

		missing := cmd
		missing.AuctionID = domain.AuctionID(uuid.MustParse(prefix + "7"))
		_, err = h.Handle(t.Context(), missing)
		require.ErrorIs(t, err, usecase.ErrAuctionNotFound)
	})
	for _, tc := range []struct {
		name, update string
		id           uuid.UUID
	}{
		{"inactive auction", "UPDATE auctions SET active=$2 WHERE id=$1", uuid.UUID(cmd.AuctionID)},
		{"no open lot", "UPDATE lots SET is_open=$2 WHERE id=$1", uuid.UUID(cmd.LotID)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := db.Exec(tc.update, tc.id, false)
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := db.Exec(tc.update, tc.id, true)
				require.NoError(t, err)
			})
			n, err := result.RowsAffected()
			require.NoError(t, err)
			require.EqualValues(t, 1, n)
			_, err = h.Handle(t.Context(), cmd)
			require.ErrorIs(t, err, domain.ErrLotNotActive)
		})
	}
	t.Run("transaction guards", func(t *testing.T) {
		ctx := t.Context()
		_, err := store.GetForUpdate(ctx, cmd.AuctionID)
		require.ErrorIs(t, err, postgres.ErrTransactionRequired)
		require.ErrorIs(t, store.Save(ctx, domain.BidPlaced{}), postgres.ErrTransactionRequired)
		require.ErrorIs(t, store.Append(ctx, domain.BidPlaced{}), postgres.ErrTransactionRequired)
		err = store.WithinTransaction(ctx, func(tx context.Context) error {
			return store.WithinTransaction(tx, func(context.Context) error { return nil })
		})
		require.ErrorIs(t, err, postgres.ErrNestedTransaction)
	})
	t.Run("rollback on journal failure", func(t *testing.T) {
		h := usecase.NewPlaceBidHandler(store, store, store, brokenJournal{})
		_, err := h.Handle(t.Context(), cmd)
		require.ErrorIs(t, err, errJournal)
		var price, bids, events int
		err = db.QueryRow("SELECT current_price,(SELECT count(*) FROM bids),(SELECT count(*) FROM auction_events) FROM lots WHERE is_open").Scan(&price, &bids, &events)
		require.NoError(t, err)
		require.Equal(t, 100000, price)
		require.Zero(t, bids)
		require.Zero(t, events)
	})
	reset := func(t *testing.T) {
		t.Helper()
		_, err := db.Exec("UPDATE lots SET leading_bid_id=NULL,current_price=100000 WHERE is_open; DELETE FROM auction_events; DELETE FROM bids")
		require.NoError(t, err)
	}
	t.Run("successive leaders", func(t *testing.T) {
		t.Cleanup(func() { reset(t) })
		first, err := h.Handle(t.Context(), cmd)
		require.NoError(t, err)
		next := cmd
		next.BidderID = second
		next.Amount, _ = domain.NewMoney(200000)
		last, err := h.Handle(t.Context(), next)
		require.NoError(t, err)
		var leader, earlier, later uuid.UUID
		err = db.QueryRow(`SELECT leading_bid_id,
    (SELECT bid_id FROM auction_events ORDER BY seq LIMIT 1),
    (SELECT bid_id FROM auction_events ORDER BY seq DESC LIMIT 1)
    FROM lots WHERE is_open`).Scan(&leader, &earlier, &later)
		require.NoError(t, err)
		require.Equal(t, uuid.UUID(first.Bid.ID), earlier)
		require.Equal(t, uuid.UUID(last.Bid.ID), later)
		require.Equal(t, later, leader)
	})
	for _, tc := range []struct {
		name  string
		price int
	}{
		{"equal concurrent requests", 150000},
		{"different concurrent requests", 200000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() { reset(t) })
			api := httpapi.New(h)
			path := "/api/v1/auctions/" + prefix + "1/lots/" + prefix + "2/bids"
			start := make(chan struct{})
			var wg sync.WaitGroup
			send := func(user string, price int) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(fmt.Sprintf(`{"amount":%d}`, price)))
				req.Header.Set("X-User-ID", prefix+user)
				rec := httptest.NewRecorder()
				wg.Go(func() {
					<-start
					api.ServeHTTP(rec, req)
				})
				return rec
			}
			lower, highest := send("4", 150000), send("5", tc.price)
			close(start)
			wg.Wait()
			if tc.price == 150000 && lower.Code == http.StatusCreated {
				lower, highest = highest, lower
			}
			require.Equal(t, http.StatusCreated, highest.Code, highest.Body.String())
			var leader struct {
				ID     string `json:"bid_id"`
				Amount int    `json:"amount"`
			}
			require.NoError(t, json.Unmarshal(highest.Body.Bytes(), &leader))
			require.Equal(t, tc.price, leader.Amount)
			accepted := 1
			if tc.price > 150000 && lower.Code == http.StatusCreated {
				accepted++
			} else {
				require.Equal(t, http.StatusConflict, lower.Code)
				require.Contains(t, lower.Body.String(), fmt.Sprintf(`"current_price":%d`, tc.price))
			}
			var id string
			var price, bids, events int
			err := db.QueryRow(`SELECT e.bid_id, l.current_price,
 (SELECT count(*) FROM bids), (SELECT count(*) FROM auction_events)
 FROM lots l JOIN auction_events e ON l.auction_id=e.auction_id AND l.leading_bid_id=e.bid_id
 WHERE l.is_open`).Scan(&id, &price, &bids, &events)
			require.NoError(t, err)
			require.Equal(t, leader.ID, id)
			require.Equal(t, tc.price, price)
			require.Equal(t, accepted, bids)
			require.Equal(t, accepted, events)
		})
	}
}

func TestParticipantsContract(t *testing.T) {
	db := database(t)
	store := postgres.New(db)
	auction := domain.AuctionID(uuid.MustParse(prefix + "1"))
	user := domain.BidderID(uuid.MustParse(prefix + "4"))
	other := uuid.MustParse(prefix + "8")
	_, err := db.Exec("INSERT INTO auctions VALUES ($1, true)", other)
	require.NoError(t, err)
	memory := members{{auction, user}: true, {auction, domain.BidderID(uuid.MustParse(prefix + "5"))}: true}
	for name, participants := range map[string]usecase.Participants{"memory": memory, "postgres": store} {
		t.Run(name, func(t *testing.T) {
			err := store.WithinTransaction(t.Context(), func(ctx context.Context) error {
				for _, tc := range []struct {
					auction domain.AuctionID
					user    domain.BidderID
					want    bool
				}{
					{auction, user, true},
					{auction, domain.BidderID(uuid.MustParse(prefix + "6")), false},
					{domain.AuctionID(other), user, false},
				} {
					joined, err := participants.Contains(ctx, tc.auction, tc.user)
					require.NoError(t, err)
					require.Equal(t, tc.want, joined)
				}
				return nil
			})
			require.NoError(t, err)
		})
	}
}
