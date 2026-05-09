CREATE TABLE chats (
    id BIGINT PRIMARY KEY
);

CREATE TABLE links (
    id BIGSERIAL PRIMARY KEY,
    url TEXT NOT NULL,
    source TEXT NOT NULL,
    last_checked_at TIMESTAMPTZ,
    last_observed_updated_at TIMESTAMPTZ,
    CONSTRAINT links_url_unique UNIQUE (url),
    CONSTRAINT links_url_not_blank CHECK (btrim(url) <> ''),
    CONSTRAINT links_source_not_blank CHECK (btrim(source) <> '')
);

CREATE TABLE subscriptions (
    chat_id BIGINT NOT NULL,
    link_id BIGINT NOT NULL,
    CONSTRAINT subscriptions_pk PRIMARY KEY (chat_id, link_id),
    CONSTRAINT subscriptions_chat_fk
        FOREIGN KEY (chat_id)
        REFERENCES chats (id)
        ON DELETE CASCADE,
    CONSTRAINT subscriptions_link_fk
        FOREIGN KEY (link_id)
        REFERENCES links (id)
        ON DELETE CASCADE
);

CREATE TABLE subscription_tags (
    chat_id BIGINT NOT NULL,
    link_id BIGINT NOT NULL,
    tag TEXT NOT NULL,
    CONSTRAINT subscription_tags_pk PRIMARY KEY (chat_id, link_id, tag),
    CONSTRAINT subscription_tags_subscription_fk
        FOREIGN KEY (chat_id, link_id)
        REFERENCES subscriptions (chat_id, link_id)
        ON DELETE CASCADE,
    CONSTRAINT subscription_tags_not_blank CHECK (btrim(tag) <> '')
);

CREATE INDEX idx_subscriptions_link_id ON subscriptions (link_id);
CREATE INDEX idx_links_last_checked_at_id ON links (last_checked_at, id);