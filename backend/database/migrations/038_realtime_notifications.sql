CREATE OR REPLACE FUNCTION notify_fluxora_notification_insert()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM pg_notify('fluxora_notifications', NEW.user_id::TEXT);
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS notifications_realtime_insert ON notifications;

CREATE TRIGGER notifications_realtime_insert
AFTER INSERT OR UPDATE OF read_at ON notifications
FOR EACH ROW
EXECUTE FUNCTION notify_fluxora_notification_insert();
