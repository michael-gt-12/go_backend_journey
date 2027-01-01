DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ops_app') THEN
        CREATE ROLE ops_app WITH LOGIN PASSWORD 'ops_app_pass' NOSUPERUSER NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

REVOKE ALL ON ALL TABLES IN SCHEMA public FROM ops_app;
GRANT USAGE ON SCHEMA public TO ops_app;

GRANT SELECT, INSERT ON users, conversations, messages, tool_calls, refunds TO ops_app;
GRANT SELECT, INSERT, UPDATE ON pending_actions TO ops_app;
GRANT SELECT, INSERT ON audit_log TO ops_app;
GRANT USAGE, SELECT ON SEQUENCE audit_log_id_seq TO ops_app;

-- SELECT ... FOR UPDATE on orders requires UPDATE privilege on at least one column.
GRANT SELECT ON orders TO ops_app;
GRANT UPDATE (status) ON orders TO ops_app;
