CREATE TABLE events (
    id uuid PRIMARY KEY,
    player_id text NOT NULL,
    type text NOT NULL,
    at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz NOT NULL,
    platform text NOT NULL,
    app_version text NOT NULL,
    level integer,
    level_id text,
    part_id text,
    parts integer,
    replay boolean,
    score numeric(5,2),
    stars smallint,
    seconds integer,
    stage text,
    code integer,
    message text
);
CREATE INDEX events_player_id_idx ON events (player_id);
CREATE INDEX events_type_at_idx ON events (type, at);
