-- MockMATE schema, PostgreSQL dialect. Must stay logically equivalent to
-- migrations/sqlite/0001_init.sql (see the SQLite file for the portability
-- notes: TEXT timestamps / TEXT JSON keep queries identical across dialects).
CREATE TABLE users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    full_name     TEXT NOT NULL,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL
);

CREATE TABLE interviews (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category       TEXT        NOT NULL,
    difficulty     TEXT        NOT NULL,
    status         TEXT        NOT NULL DEFAULT 'in_progress',
    overall_score  INTEGER,
    classification TEXT,
    report         TEXT,
    created_at     TEXT        NOT NULL,
    completed_at   TEXT
);
CREATE INDEX idx_interviews_user ON interviews (user_id);

CREATE TABLE interview_questions (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    interview_id BIGINT      NOT NULL REFERENCES interviews (id) ON DELETE CASCADE,
    order_num    INTEGER     NOT NULL,
    text         TEXT        NOT NULL,
    topic        TEXT        NOT NULL DEFAULT '',
    difficulty   TEXT        NOT NULL DEFAULT 'medium',
    concepts     TEXT        NOT NULL,
    answer_text  TEXT,
    answer_mode  TEXT,
    audio_path   TEXT,
    score        INTEGER,
    evaluation   TEXT,
    answered_at  TEXT
);
CREATE INDEX idx_interview_questions_interview ON interview_questions (interview_id);
