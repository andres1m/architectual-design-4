-- +goose Up
CREATE TABLE auctions (
    id uuid PRIMARY KEY,
    active boolean NOT NULL
);

CREATE TABLE lots (
    auction_id uuid NOT NULL REFERENCES auctions(id),
    id uuid NOT NULL,
    is_open boolean NOT NULL,
    current_price bigint NOT NULL CHECK (current_price > 0),
    leading_bid_id uuid,
    PRIMARY KEY (auction_id, id)
);
CREATE UNIQUE INDEX one_open_lot ON lots (auction_id) WHERE is_open;

CREATE TABLE participants (
    auction_id uuid NOT NULL REFERENCES auctions(id),
    user_id uuid NOT NULL,
    PRIMARY KEY (auction_id, user_id)
);

CREATE TABLE bids (
    auction_id uuid NOT NULL,
    id uuid NOT NULL,
    lot_id uuid NOT NULL,
    bidder_id uuid NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (auction_id, id),
    UNIQUE (auction_id, lot_id, id, amount),
    FOREIGN KEY (auction_id, lot_id) REFERENCES lots(auction_id, id),
    FOREIGN KEY (auction_id, bidder_id) REFERENCES participants(auction_id, user_id)
);
ALTER TABLE lots ADD CONSTRAINT leader_matches_price
    FOREIGN KEY (auction_id, id, leading_bid_id, current_price)
    REFERENCES bids(auction_id, lot_id, id, amount);

CREATE TABLE auction_events (
    seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    auction_id uuid NOT NULL REFERENCES auctions(id),
    bid_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind = 'bid_placed'),
    UNIQUE (auction_id, bid_id),
    FOREIGN KEY (auction_id, bid_id) REFERENCES bids(auction_id, id)
);
CREATE INDEX events_by_auction ON auction_events (auction_id, seq);

-- +goose Down
DROP TABLE auction_events;
ALTER TABLE lots DROP CONSTRAINT leader_matches_price;
DROP TABLE bids, participants;
DROP TABLE lots;
DROP TABLE auctions;
