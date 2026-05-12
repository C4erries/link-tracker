\echo 'Seeding PostgreSQL dataset for load testing...'

BEGIN;

SET LOCAL synchronous_commit = off;

TRUNCATE TABLE subscription_tags, subscriptions, links, chats, outbox_events RESTART IDENTITY CASCADE;

CREATE TEMP TABLE perf_seed_dataset (
    chat_id BIGINT NOT NULL,
    url TEXT NOT NULL,
    tag TEXT NOT NULL
) ON COMMIT DROP;

INSERT INTO perf_seed_dataset (chat_id, url, tag)
SELECT
    chat_id,
    format(
        'https://github.com/loadtest-%s/repo-%s',
        lpad(chat_id::text, 6, '0'),
        lpad(link_no::text, 6, '0')
    ),
    format('chat-%02s', mod(chat_id, 32))
FROM generate_series(
    (:chat_id_start)::bigint,
    (:chat_id_start)::bigint + (:chat_count)::bigint - 1
) AS chat_id
CROSS JOIN generate_series(1, (:links_per_chat)::int) AS link_no;

INSERT INTO chats (id)
SELECT DISTINCT chat_id
FROM perf_seed_dataset
ORDER BY chat_id;

INSERT INTO links (url, source)
SELECT DISTINCT url, 'github_repo'
FROM perf_seed_dataset
ORDER BY url;

INSERT INTO subscriptions (chat_id, link_id)
SELECT seed.chat_id, link.id
FROM perf_seed_dataset AS seed
JOIN links AS link
  ON link.url = seed.url;

INSERT INTO subscription_tags (chat_id, link_id, tag)
SELECT seed.chat_id, link.id, 'loadtest'
FROM perf_seed_dataset AS seed
JOIN links AS link
  ON link.url = seed.url
UNION ALL
SELECT seed.chat_id, link.id, seed.tag
FROM perf_seed_dataset AS seed
JOIN links AS link
  ON link.url = seed.url;

ANALYZE chats;
ANALYZE links;
ANALYZE subscriptions;
ANALYZE subscription_tags;

COMMIT;

\echo 'Seed completed.'
