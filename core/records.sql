CREATE TABLE IF NOT EXISTS records
(
    api_slug       LowCardinality(String),
    record_id      UUID DEFAULT generateUUIDv4(),
    received_at    DateTime64(3, 'UTC') DEFAULT now64(3),
    schema_version UInt32,
    tagged_fields  Array(String),
    raw            String CODEC(ZSTD(3)),
    data           JSON
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(received_at)
ORDER BY (api_slug, received_at)
