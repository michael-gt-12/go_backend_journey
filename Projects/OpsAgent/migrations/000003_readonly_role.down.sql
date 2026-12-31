REVOKE ALL ON ALL TABLES IN SCHEMA public FROM ops_readonly;
REVOKE USAGE ON SCHEMA public FROM ops_readonly;
DROP ROLE IF EXISTS ops_readonly;
