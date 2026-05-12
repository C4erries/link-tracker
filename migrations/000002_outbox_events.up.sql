CREATE TABLE outbox_events (
    id uuid PRIMARY KEY,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    headers jsonb NOT NULL DEFAULT '{}'::jsonb,
    attempts int NOT NULL DEFAULT 0,
    status text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    reserved_to timestamptz,
    dedup_key text,
    partition_key text,
    last_error text
);

CREATE INDEX ON outbox_events (status, created_at);
CREATE INDEX ON outbox_events (partition_key);

CREATE UNIQUE INDEX IF NOT EXISTS outbox_dedup_uniq
    ON outbox_events(dedup_key)
    WHERE dedup_key IS NOT NULL;
