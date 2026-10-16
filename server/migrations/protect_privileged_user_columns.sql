-- Migration: stop clients from granting themselves privileged flags.
-- The app writes to `users` directly with the anon key (onboarding), so any
-- RLS policy that lets a user update their own row would otherwise also let
-- them set is_premium / is_super_user. This trigger pins those columns for
-- requests made as the `anon` / `authenticated` roles. The Go backend uses the
-- service key (service_role) and the SQL editor runs as postgres, so both are
-- unaffected.

CREATE OR REPLACE FUNCTION protect_privileged_user_columns()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF current_user NOT IN ('anon', 'authenticated') THEN
        RETURN NEW;
    END IF;

    IF TG_OP = 'INSERT' THEN
        NEW.is_premium := false;
        NEW.is_super_user := false;
        NEW.referral_code := NULL;
    ELSE
        NEW.id := OLD.id;
        NEW.email := OLD.email;
        NEW.is_premium := OLD.is_premium;
        NEW.is_super_user := OLD.is_super_user;
        NEW.referral_code := OLD.referral_code;
    END IF;

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_protect_privileged_user_columns ON users;
CREATE TRIGGER trg_protect_privileged_user_columns
    BEFORE INSERT OR UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION protect_privileged_user_columns();
