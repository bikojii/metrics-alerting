CREATE TABLE IF NOT EXISTS monitor_sources (
    name text PRIMARY KEY,
    last_seen_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS monitor_series (
    source text REFERENCES monitor_sources(name),
    name text NOT NULL,
    latest_at timestamptz NOT NULL,
    latest_value double precision NOT NULL,
    PRIMARY KEY (source, name)
);

CREATE TABLE IF NOT EXISTS monitor_points (
    source text NOT NULL,
    name text NOT NULL,
    observed_at timestamptz NOT NULL,
    value double precision NOT NULL,
    PRIMARY KEY (source, name, observed_at),
    FOREIGN KEY (source, name) REFERENCES monitor_series(source, name)
);
