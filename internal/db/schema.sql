-- IDs are CUIDs, money is integer cents, times are text.
-- The *_cap triggers keep a visitor's copy small: anyone can write to the demo.
-- (db.Create also caps the file itself.)

CREATE TABLE trips (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	destinations TEXT NOT NULL,
	starts_on    TEXT NOT NULL,
	ends_on      TEXT NOT NULL,
	budget       INTEGER NOT NULL DEFAULT 0,
	created_at   TEXT NOT NULL
);

CREATE TABLE items (
	id          TEXT PRIMARY KEY,
	trip_id     TEXT NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
	kind        TEXT NOT NULL CHECK (kind IN ('flight', 'hotel', 'bus', 'tour', 'other')),
	title       TEXT NOT NULL,
	start       TEXT NOT NULL,
	start_tz    TEXT NOT NULL,
	end_at      TEXT NOT NULL DEFAULT '',
	end_tz      TEXT NOT NULL DEFAULT '',
	location    TEXT NOT NULL DEFAULT '',
	destination TEXT NOT NULL DEFAULT '',
	link        TEXT NOT NULL DEFAULT '',
	notes       TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL
);
CREATE INDEX items_trip ON items(trip_id);

CREATE TABLE participants (
	id         TEXT PRIMARY KEY,
	trip_id    TEXT NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	family     TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	UNIQUE (trip_id, name)
);

-- paid_by and expense_shares are checked at the end of the transaction, so deleting
-- a whole trip works while deleting somebody who still shares an expense does not.
CREATE TABLE expenses (
	id          TEXT PRIMARY KEY,
	trip_id     TEXT NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
	day         TEXT NOT NULL,
	description TEXT NOT NULL,
	category    TEXT NOT NULL,
	currency    TEXT NOT NULL,
	amount      INTEGER NOT NULL,
	rate        TEXT NOT NULL,
	amount_brl  INTEGER NOT NULL,
	paid_by     TEXT NOT NULL REFERENCES participants(id) DEFERRABLE INITIALLY DEFERRED,
	created_at  TEXT NOT NULL
);
CREATE INDEX expenses_trip ON expenses(trip_id, day);

CREATE TABLE expense_shares (
	expense_id     TEXT NOT NULL REFERENCES expenses(id) ON DELETE CASCADE,
	participant_id TEXT NOT NULL REFERENCES participants(id) DEFERRABLE INITIALLY DEFERRED,
	PRIMARY KEY (expense_id, participant_id)
);
CREATE INDEX expense_shares_participant ON expense_shares(participant_id);

CREATE TRIGGER trips_cap BEFORE INSERT ON trips
WHEN (SELECT COUNT(*) FROM trips) >= 10
BEGIN SELECT RAISE(ABORT, 'limit reached'); END;

CREATE TRIGGER items_cap BEFORE INSERT ON items
WHEN (SELECT COUNT(*) FROM items WHERE trip_id = NEW.trip_id) >= 100
BEGIN SELECT RAISE(ABORT, 'limit reached'); END;

CREATE TRIGGER participants_cap BEFORE INSERT ON participants
WHEN (SELECT COUNT(*) FROM participants WHERE trip_id = NEW.trip_id) >= 20
BEGIN SELECT RAISE(ABORT, 'limit reached'); END;

CREATE TRIGGER expenses_cap BEFORE INSERT ON expenses
WHEN (SELECT COUNT(*) FROM expenses WHERE trip_id = NEW.trip_id) >= 200
BEGIN SELECT RAISE(ABORT, 'limit reached'); END;
