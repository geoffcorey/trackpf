-- name: ListPortfolios :many
SELECT p.*, (SELECT count(*) FROM lots l WHERE l.portfolio_id = p.id) AS lot_count
FROM portfolios p ORDER BY p.position, p.id;

-- name: GetPortfolio :one
SELECT * FROM portfolios WHERE id = ?;

-- name: CreatePortfolio :one
INSERT INTO portfolios (name, position)
VALUES (?, (SELECT coalesce(max(position), -1) + 1 FROM portfolios))
RETURNING *;

-- name: RenamePortfolio :execrows
UPDATE portfolios SET name = ? WHERE id = ?;

-- name: SetPortfolioPosition :execrows
UPDATE portfolios SET position = ? WHERE id = ?;

-- name: DeletePortfolio :execrows
DELETE FROM portfolios WHERE id = ?;

-- name: ListLots :many
SELECT * FROM lots WHERE portfolio_id = ?
-- Dated lots oldest first, undated lots last.
ORDER BY symbol, acquired_on IS NULL, acquired_on, id;

-- name: ListAllLots :many
SELECT * FROM lots ORDER BY portfolio_id, symbol, acquired_on IS NULL, acquired_on, id;

-- name: GetLot :one
SELECT * FROM lots WHERE id = ?;

-- name: CreateLot :one
INSERT INTO lots (portfolio_id, symbol, quantity, unit_cost, fixed_cost, acquired_on, notes)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateLot :execrows
UPDATE lots SET symbol = ?, quantity = ?, unit_cost = ?, fixed_cost = ?, acquired_on = ?, notes = ?
WHERE id = ?;

-- name: DeleteLot :execrows
DELETE FROM lots WHERE id = ?;
