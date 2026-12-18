-- MockMATE schema, SQLite dialect.
--
-- Portability notes:
--  * timestamp columns are TEXT holding UTC RFC 3339 strings; the repository
--    layer formats/parses them, so both dialects share identical queries
--  * JSON columns (concepts, evaluation, report) are TEXT holding JSON
CREATE TABLE users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    full_name     TEXT NOT NULL,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL
);

CREATE TABLE interviews (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category       TEXT    NOT NULL,
    difficulty     TEXT    NOT NULL,
    status         TEXT    NOT NULL DEFAULT 'in_progress',
    overall_score  INTEGER,
    classification TEXT,
    report         TEXT,
    created_at     TEXT    NOT NULL,
    completed_at   TEXT
);
CREATE INDEX idx_interviews_user ON interviews (user_id);

CREATE TABLE interview_questions (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    interview_id INTEGER NOT NULL REFERENCES interviews (id) ON DELETE CASCADE,
    order_num    INTEGER NOT NULL,
    text         TEXT    NOT NULL,
    topic        TEXT    NOT NULL DEFAULT '',
    difficulty   TEXT    NOT NULL DEFAULT 'medium',
    concepts     TEXT    NOT NULL,
    answer_text  TEXT,
    answer_mode  TEXT,
    audio_path   TEXT,
    score        INTEGER,
    evaluation   TEXT,
    answered_at  TEXT
);
CREATE INDEX idx_interview_questions_interview ON interview_questions (interview_id);
