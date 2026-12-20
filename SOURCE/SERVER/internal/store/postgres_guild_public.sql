-- allowlisted public guild snapshot. Accounts, join dates, war internals,
-- credentials and character payloads never become privileges of the web role.
CREATE OR REPLACE VIEW player_public_guilds WITH (security_barrier=true) AS
SELECT CASE WHEN octet_length(payload::text) <= 8388608 THEN
    jsonb_build_object('version', payload->'version', 'guilds', COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'id', g->'id', 'name', g->'name',
            'kingdom', COALESCE(g->'kingdom','0'::jsonb),
            'fame', COALESCE(g->'fame','0'::jsonb),
            'ally', COALESCE(g->'ally','0'::jsonb),
            'warTarget', COALESCE(g->'warTarget','0'::jsonb),
            'createdAt', g->'createdAt',
            'members', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                'name', m->'character', 'rank', m->'rank'))
                FROM jsonb_array_elements(g->'members') m),'[]'::jsonb)))
        FROM jsonb_array_elements(COALESCE(NULLIF(payload->'guilds','null'::jsonb),'[]'::jsonb)) g
    ),'[]'::jsonb)) END AS projection, updated_at
FROM guild_state WHERE singleton=true;

-- Mark decisions must see committed guild rows even before the directory export.
-- Expose only the guild and public roster. Exclude account keys and private state.
CREATE OR REPLACE VIEW player_guild_mark_targets WITH (security_barrier=true) AS
SELECT guild_id, CASE WHEN octet_length(payload::text) <= 8388608 THEN
    jsonb_build_object(
        'id', guild_id, 'name', payload->'name',
        'kingdom', COALESCE(payload->'kingdom','0'::jsonb),
        'fame', COALESCE(payload->'fame','0'::jsonb),
        'incarnation', payload->'incarnation', 'createdAt', payload->'createdAt',
        'members', (SELECT jsonb_agg(jsonb_build_object(
            'name', m->'character', 'rank', m->'rank'))
            FROM jsonb_array_elements(payload->'members') m
            JOIN character_names c ON c.name_key=lower(m->>'character')
                AND c.account_key=lower(m->>'account')))
    END AS projection
FROM guild_rows;
