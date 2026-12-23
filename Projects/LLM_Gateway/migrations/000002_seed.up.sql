INSERT INTO providers (name, enabled) VALUES
    ('fake', true),
    ('gemini', true)
ON CONFLICT (name) DO NOTHING;

INSERT INTO models (provider_id, name, input_price_per_mtok, output_price_per_mtok)
SELECT p.id, v.model_name, v.input_price, v.output_price
FROM (VALUES
    ('fake', 'fake', 0.000000::numeric, 0.000000::numeric),
    ('gemini', 'gemini-3.5-flash-lite', 0.100000::numeric, 0.400000::numeric),
    ('gemini', 'gemini-2.5-flash', 0.300000::numeric, 2.500000::numeric)
) AS v(provider_name, model_name, input_price, output_price)
JOIN providers p ON p.name = v.provider_name
ON CONFLICT (provider_id, name) DO NOTHING;

INSERT INTO alias_targets (alias, position, model_id)
SELECT v.alias, v.position, m.id
FROM (VALUES
    ('chat-fake', 1, 'fake', 'fake'),
    ('chat-default', 1, 'gemini', 'gemini-3.5-flash-lite'),
    ('chat-default', 2, 'gemini', 'gemini-2.5-flash')
) AS v(alias, position, provider_name, model_name)
JOIN providers p ON p.name = v.provider_name
JOIN models m ON m.provider_id = p.id AND m.name = v.model_name
ON CONFLICT (alias, position) DO NOTHING;
