DELETE FROM alias_targets WHERE alias IN ('chat-fake', 'chat-default');
DELETE FROM models WHERE name IN ('fake', 'gemini-3.5-flash-lite', 'gemini-2.5-flash');
DELETE FROM providers WHERE name IN ('fake', 'gemini');
