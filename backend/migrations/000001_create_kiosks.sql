CREATE TABLE kiosks (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    location TEXT NOT NULL CHECK (char_length(btrim(location)) BETWEEN 1 AND 255),
    status TEXT NOT NULL DEFAULT 'inactive'
        CHECK (status IN ('active', 'faulty', 'maintenance', 'inactive')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at TIMESTAMPTZ
);

CREATE INDEX kiosks_active_created_idx
    ON kiosks (created_at DESC, id DESC)
    WHERE archived_at IS NULL;
