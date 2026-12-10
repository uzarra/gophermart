CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    login         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    balance       NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    withdrawn     NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (withdrawn >= 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    number      TEXT        PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users(id),
    status      TEXT        NOT NULL DEFAULT 'NEW'
        CHECK (status IN ('NEW','PROCESSING','INVALID','PROCESSED')),
    accrual     NUMERIC(14,2),
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX orders_user_uploaded_idx ON orders (user_id, uploaded_at DESC);
CREATE INDEX orders_pending_idx ON orders (status) WHERE status IN ('NEW','PROCESSING');

CREATE TABLE withdrawals (
     id           BIGSERIAL   PRIMARY KEY,
     user_id      BIGINT      NOT NULL REFERENCES users(id),
     order_number TEXT        NOT NULL UNIQUE,
     sum          NUMERIC(14,2) NOT NULL CHECK (sum > 0),
     processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX withdrawals_user_processed_idx ON withdrawals (user_id, processed_at DESC);