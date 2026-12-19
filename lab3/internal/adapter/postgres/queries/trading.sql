-- name: LockAuction :one
SELECT active FROM auctions WHERE id = $1 FOR UPDATE;

-- name: OpenLot :one
SELECT id, current_price, leading_bid_id FROM lots WHERE auction_id = $1 AND is_open;

-- name: Contains :one
SELECT EXISTS (SELECT 1 FROM participants WHERE auction_id = $1 AND user_id = $2);

-- name: InsertBid :exec
INSERT INTO bids (auction_id, id, lot_id, bidder_id, amount, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: UpdateLeader :execrows
UPDATE lots SET current_price = $3, leading_bid_id = $4
WHERE auction_id = $1 AND id = $2 AND is_open;

-- name: AppendEvent :exec
INSERT INTO auction_events (auction_id, bid_id, kind) VALUES ($1, $2, 'bid_placed');
