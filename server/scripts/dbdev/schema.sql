-- Development draft only. No version markers, schema names or transaction control.

-- Platform: shared audit history
-- History keeps the original identifiers even after the resource is deleted.
CREATE TABLE audit_events (
    id uuid PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    request_id varchar(32) NOT NULL CHECK (request_id ~ '^[0-9a-f]{32}$'),
    actor_type text NOT NULL CHECK (actor_type IN ('account','anonymous','operator','installer','system')),
    actor_id text CHECK (btrim(actor_id) <> ''),
    source text NOT NULL CHECK (source IN ('console','client','public','cli','installer','job')),
    module text NOT NULL CHECK (module ~ '^[a-z][a-z0-9_-]*$'),
    resource_type text NOT NULL CHECK (resource_type ~ '^[a-z][a-z0-9_]*$'),
    resource_id text CHECK (btrim(resource_id) <> ''),
    action text NOT NULL CHECK (action ~ '^[a-z][a-z0-9_.]*$'),
    result text NOT NULL CHECK (result IN ('success','failure','denied')),
    reason_code text CHECK (reason_code ~ '^[a-z][a-z0-9_]*$'),
    changes jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(changes) = 'object'),
    schema_version smallint NOT NULL DEFAULT 1 CHECK (schema_version > 0),
    CONSTRAINT audit_actor_identity CHECK (
        (actor_type <> 'account' OR actor_id IS NOT NULL)
        AND (actor_type <> 'anonymous' OR actor_id IS NULL)
    )
);
CREATE INDEX audit_events_time_idx ON audit_events (occurred_at DESC, id DESC);
CREATE INDEX audit_events_actor_idx ON audit_events (actor_type, actor_id, occurred_at DESC);
CREATE INDEX audit_events_resource_idx ON audit_events (module, resource_type, resource_id, occurred_at DESC);
CREATE INDEX audit_events_request_idx ON audit_events (request_id);

-- Identity: accounts, credentials and sessions
-- Identity services coordinate writes and deletion by account_id in one transaction.
CREATE TABLE accounts (
    id uuid PRIMARY KEY,
    login_name varchar(64) NOT NULL UNIQUE CHECK (login_name COLLATE "C" ~ '^[a-z0-9._-]{3,64}$'),
    display_name varchar(32) NOT NULL CHECK (btrim(display_name) <> ''),
    role text NOT NULL DEFAULT 'user' CHECK (role IN ('user','admin')),
    client_access boolean NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    email varchar(254) CHECK (btrim(email) <> ''),
    email_verified_at timestamptz,
    pending_email varchar(254) CHECK (btrim(pending_email) <> ''),
    last_login_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    CONSTRAINT accounts_verified_email CHECK ((email IS NULL) = (email_verified_at IS NULL)),
    CONSTRAINT accounts_new_email CHECK (lower(pending_email) <> lower(email))
);
CREATE UNIQUE INDEX accounts_verified_email_uidx ON accounts (lower(email)) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX accounts_pending_email_uidx ON accounts (lower(pending_email)) WHERE pending_email IS NOT NULL;
CREATE INDEX accounts_created_idx ON accounts (created_at DESC, id DESC);
CREATE INDEX accounts_last_login_idx ON accounts (last_login_at DESC NULLS LAST, id DESC);

CREATE TABLE account_local_credentials (
    account_id uuid PRIMARY KEY,
    password_hash text NOT NULL CHECK (btrim(password_hash) <> ''),
    password_kind text NOT NULL CHECK (password_kind IN ('initial','reset','regular')),
    password_changed_at timestamptz NOT NULL DEFAULT now(),
    temporary_expires_at timestamptz,
    temporary_remaining_uses smallint,
    must_change_password boolean NOT NULL DEFAULT false,
    CONSTRAINT account_credential_state CHECK (
        (password_kind = 'regular' AND temporary_expires_at IS NULL AND temporary_remaining_uses IS NULL)
        OR
        (password_kind IN ('initial','reset') AND NOT must_change_password
         AND temporary_expires_at IS NOT NULL AND temporary_expires_at > password_changed_at
         AND temporary_remaining_uses IS NOT NULL
         AND temporary_remaining_uses BETWEEN 0 AND CASE password_kind WHEN 'initial' THEN 3 ELSE 1 END)
    )
);

CREATE TABLE account_challenges (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL,
    purpose text NOT NULL CHECK (purpose IN ('verify_link','reset_link','admin_recovery')),
    secret_hash text NOT NULL CHECK (btrim(secret_hash) <> ''),
    is_code boolean NOT NULL DEFAULT false,
    failed_attempts smallint NOT NULL DEFAULT 0 CHECK (failed_attempts BETWEEN 0 AND 5),
    locked_until timestamptz,
    email_snapshot varchar(254) CHECK (btrim(email_snapshot) <> ''),
    issued_by uuid,
    issued_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL CHECK (expires_at > issued_at),
    consumed_at timestamptz CHECK (consumed_at >= issued_at AND consumed_at < expires_at),
    UNIQUE (account_id, purpose),
    CONSTRAINT account_challenge_channel CHECK (
        (purpose = 'admin_recovery' AND email_snapshot IS NULL)
        OR (purpose <> 'admin_recovery' AND email_snapshot IS NOT NULL AND secret_hash ~ '^[a-f0-9]{64}$')
    )
);
CREATE INDEX account_challenges_expiry_idx ON account_challenges (expires_at);

CREATE TABLE account_setup_sessions (
    token_digest bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    account_id uuid NOT NULL,
    source text NOT NULL CHECK (source IN ('initial','reset','challenge','forced')),
    challenge_id uuid,
    remember_me boolean NOT NULL DEFAULT false,
    audience text NOT NULL CHECK (audience IN ('client','console')),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    CONSTRAINT account_setup_origin CHECK ((source = 'challenge') = (challenge_id IS NOT NULL))
);
CREATE INDEX account_setup_sessions_owner_idx ON account_setup_sessions (account_id, challenge_id);
CREATE INDEX account_setup_sessions_expiry_idx ON account_setup_sessions (expires_at);

CREATE TABLE account_sessions (
    token_digest bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    account_id uuid NOT NULL,
    audience text NOT NULL CHECK (audience IN ('client','console')),
    remember_me boolean NOT NULL DEFAULT false,
    signed_in_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz CHECK (expires_at > signed_in_at),
    revoked_at timestamptz
);
CREATE INDEX account_sessions_active_idx ON account_sessions (account_id, audience) WHERE revoked_at IS NULL;
CREATE INDEX account_sessions_expiry_idx ON account_sessions (expires_at) WHERE expires_at IS NOT NULL;

-- One independently versioned JSON object per group. Missing groups use revision 1 defaults.
CREATE TABLE system_settings (
    setting_key varchar(128) PRIMARY KEY CHECK (setting_key ~ '^[a-z][a-z0-9_.-]*$'),
    setting_value jsonb NOT NULL CHECK (jsonb_typeof(setting_value) = 'object'),
    CHECK (setting_key <> 'mail' OR NOT jsonb_exists_any(setting_value, ARRAY['password','encryptedPassword'])),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- Encrypted service credentials. The owning module serializes writes on its resource.
CREATE TABLE managed_secrets (
    id uuid PRIMARY KEY,
    owner_type text NOT NULL,
    owner_key text NOT NULL,
    slot text NOT NULL CHECK (btrim(slot) <> ''),
    ciphertext bytea NOT NULL CHECK (octet_length(ciphertext)>0),
    encryption_key_id text NOT NULL CHECK (btrim(encryption_key_id)<>''),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (owner_type,owner_key,slot),
    CHECK (owner_type='system_setting' OR owner_key ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'),
    CHECK ((owner_type='system_setting' AND owner_key='mail' AND slot='smtp_password') OR
           (owner_type='model_provider' AND slot='api_key') OR
           (owner_type='connector' AND (slot='bearer' OR slot ~ '^(header|env):.+$')))
);

-- Enterprise models. One aggregate per provider, including disabled models.
CREATE TABLE model_providers (
    id uuid PRIMARY KEY,
    provider_key varchar(128) NOT NULL UNIQUE CHECK (provider_key COLLATE "C" ~ '^[a-z][a-z0-9]*(-[a-z0-9]+)*$'),
    kind text NOT NULL CHECK (kind IN ('catalog', 'custom')),
    display_name text CHECK (btrim(display_name) <> ''),
    config jsonb NOT NULL CHECK (jsonb_typeof(config) = 'object'
        AND config -> 'models' IS NOT NULL AND jsonb_typeof(config -> 'models') = 'array'
        AND jsonb_array_length(config -> 'models') > 0
        AND (config ->> 'api' IN ('openai-completions','openai-responses')) IS TRUE
        AND (length(config ->> 'baseURL') > 0) IS TRUE
        AND NOT (config ?| ARRAY['apiKey','apiKeyEnv','hasKey'])),
    CHECK ((config->>'authMode'='apiKey' OR (kind='custom' AND config->>'authMode'='none')) IS TRUE),
    enabled boolean NOT NULL,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK (NOT enabled OR config -> 'models' @> '[{"enabled":true}]'::jsonb)
);
CREATE INDEX model_providers_updated_idx ON model_providers (updated_at DESC, id DESC);

-- The directory points to the current immutable package or the single live MCP revision.
CREATE TABLE extensions (
    id uuid PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('skill','plugin','connector')),
    origin text NOT NULL CHECK (origin IN ('builtin','preinstalled','imported','custom')),
    native_key text NOT NULL CHECK (btrim(native_key) <> ''),
    enabled boolean NOT NULL,
    current_version text NOT NULL CHECK (btrim(current_version) <> ''),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK (origin='builtin' OR origin='custom' AND kind='connector' OR
           origin='preinstalled' AND kind='plugin' OR origin='imported' AND kind IN ('skill','plugin')),
    CHECK (enabled OR kind='connector' OR origin='imported'),
    CHECK (kind <> 'connector' OR current_version ~ '^[1-9][0-9]*$')
);
CREATE UNIQUE INDEX extensions_key_uidx ON extensions (kind, (CASE WHEN kind='connector' THEN upper(replace(native_key,'-','_') COLLATE "C") ELSE native_key END));
CREATE INDEX extensions_updated_idx ON extensions (kind, updated_at DESC, id DESC);

CREATE TABLE extension_versions (
    id uuid PRIMARY KEY,
    extension_id uuid NOT NULL,
    version text NOT NULL CHECK (btrim(version) <> ''),
    published_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    display_name text NOT NULL CHECK (btrim(display_name) <> ''),
    description text,
    icon jsonb CHECK (jsonb_typeof(icon)='object'),
    config jsonb NOT NULL CHECK (jsonb_typeof(config)='object'),
    artifacts jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(artifacts)='array'),
    client_version_range text,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE(extension_id,version)
);
