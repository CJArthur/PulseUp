CREATE TABLE IF NOT EXISTS users (
 id TEXT PRIMARY KEY, login TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL,
 name TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('client','manager','admin')),
 temporary BOOLEAN NOT NULL DEFAULT FALSE, valid_until TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS sessions (
 token TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), expires BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS renewals (
 id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES users(id),
 requested_at TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending'
);
CREATE UNIQUE INDEX IF NOT EXISTS one_request ON renewals(client_id) WHERE status='pending';
CREATE TABLE IF NOT EXISTS payments (
 id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES users(id),
 manager_id TEXT NOT NULL REFERENCES users(id), paid_at TEXT NOT NULL,
 starts TEXT NOT NULL, ends TEXT NOT NULL, amount INTEGER NOT NULL CHECK(amount>0)
);
CREATE TABLE IF NOT EXISTS trainers (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, speciality TEXT NOT NULL, phone TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS classes (
 id TEXT PRIMARY KEY, title TEXT NOT NULL, trainer_id TEXT NOT NULL REFERENCES trainers(id),
 starts TEXT NOT NULL, capacity INTEGER NOT NULL CHECK(capacity>0),
 status TEXT NOT NULL DEFAULT 'open'
);
CREATE TABLE IF NOT EXISTS bookings (
 id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES users(id),
 class_id TEXT NOT NULL REFERENCES classes(id), created_at TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'booked'
);
CREATE UNIQUE INDEX IF NOT EXISTS one_booking ON bookings(client_id,class_id) WHERE status!='cancelled';

CREATE TABLE IF NOT EXISTS profiles (
    client_id TEXT PRIMARY KEY REFERENCES users(id),
    phone TEXT NOT NULL DEFAULT '',
    height_cm INTEGER,
    weight_kg REAL
);
CREATE INDEX IF NOT EXISTS trainer_schedule ON classes(trainer_id, starts);
CREATE INDEX IF NOT EXISTS class_list ON bookings(class_id, status);
