CREATE TABLE kiosk_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kiosk_id BIGINT NOT NULL REFERENCES kiosks (id) ON DELETE RESTRICT,
    type TEXT NOT NULL CHECK (
        type IN ('fault', 'service', 'configuration_change', 'component_replacement')
    ),
    description TEXT NOT NULL CHECK (char_length(btrim(description)) BETWEEN 1 AND 4000),
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX kiosk_events_history_idx
    ON kiosk_events (kiosk_id, occurred_at ASC, id ASC);
