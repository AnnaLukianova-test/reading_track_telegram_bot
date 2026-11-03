CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    telegram_id bigint NOT NULL UNIQUE,
    name text NOT NULL,
    registered_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE book_author (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE book (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    author_id bigint NOT NULL REFERENCES book_author (id),
    title text NOT NULL,
    added_by bigint NOT NULL REFERENCES users (id)
);

CREATE INDEX book_author_id_idx ON book (author_id);
CREATE INDEX book_added_by_idx ON book (added_by);

CREATE TABLE reading_status (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    book_id bigint NOT NULL REFERENCES book (id),
    started_at timestamptz,
    finished_at timestamptz
);

CREATE INDEX reading_status_book_id_idx ON reading_status (book_id);
