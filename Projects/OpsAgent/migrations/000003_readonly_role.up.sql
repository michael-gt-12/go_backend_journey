DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ops_readonly') THEN
        CREATE ROLE ops_readonly WITH LOGIN PASSWORD 'ops_readonly_pass';
    END IF;
END
$$;

REVOKE ALL ON ALL TABLES IN SCHEMA public FROM ops_readonly;
GRANT USAGE ON SCHEMA public TO ops_readonly;
GRANT SELECT ON orders, order_items, products TO ops_readonly;
