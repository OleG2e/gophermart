-- DROP DATABASE gophermart;
-- CREATE DATABASE gophermart;

CREATE TABLE users
(
    uuid     UUID PRIMARY KEY NOT NULL,
    login    VARCHAR(255)     NOT NULL UNIQUE,
    password VARCHAR(255)     NOT NULL
);

CREATE TABLE orders
(
    uuid        UUID PRIMARY KEY             NOT NULL,
    owner_uuid  UUID REFERENCES users (uuid) NOT NULL,
    number      BIGINT UNIQUE                NOT NULL,
    accrual     INT                          NOT NULL,
    status      VARCHAR(128)                 NOT NULL,
    uploaded_at TIMESTAMP DEFAULT NOW()      NOT NULL
);

CREATE TABLE balances
(
    uuid       UUID PRIMARY KEY             NOT NULL,
    owner_uuid UUID REFERENCES users (uuid) NOT NULL,
    current    FLOAT8 CHECK (current >= 0)  NOT NULL,
    withdrawn  INT                          NOT NULL
);

CREATE TABLE withdrawals
(
    uuid         UUID PRIMARY KEY                  NOT NULL,
    owner_uuid   UUID REFERENCES users (uuid)      NOT NULL,
    "order"      BIGINT REFERENCES orders (number) NOT NULL,
    sum          INT                               NOT NULL,
    processed_at TIMESTAMP DEFAULT NOW()           NOT NULL
);
