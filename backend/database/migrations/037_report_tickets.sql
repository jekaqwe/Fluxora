CREATE SEQUENCE IF NOT EXISTS report_ticket_number_seq
    AS BIGINT
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

CREATE TABLE IF NOT EXISTS report_tickets (
    ticket_number BIGINT PRIMARY KEY DEFAULT nextval('report_ticket_number_seq'),
    user_id BIGINT NOT NULL,
    category TEXT NOT NULL CHECK (
        category IN ('Визуальная неисправность', 'Техническая неисправность', 'Другое')
    ),
    object_prefix TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_report_tickets_user_created
    ON report_tickets(user_id, created_at DESC);
