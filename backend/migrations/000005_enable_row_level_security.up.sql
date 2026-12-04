-- Deny-by-default for every role except the table owner (the app's own login).
--
-- Hosted Postgres platforms such as Supabase publish the public schema through
-- an auto-generated REST API reachable with a public key. With RLS enabled and
-- no policies, that API can read or change nothing in these tables, while the
-- application, which connects as the owner, is unaffected. On plain PostgreSQL
-- this changes nothing for the app either.
ALTER TABLE users             ENABLE ROW LEVEL SECURITY;
ALTER TABLE urls              ENABLE ROW LEVEL SECURITY;
ALTER TABLE refresh_tokens    ENABLE ROW LEVEL SECURITY;
ALTER TABLE click_events      ENABLE ROW LEVEL SECURITY;
ALTER TABLE schema_migrations ENABLE ROW LEVEL SECURITY;
