PRAGMA foreign_keys=OFF;
BEGIN TRANSACTION;
CREATE TABLE users (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    email           TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    profile_photo_path TEXT NOT NULL DEFAULT '',
    default_workspace_id TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'pending')),
    activation_token_hash TEXT,
    activation_expires_at INTEGER,
    must_change_password INTEGER NOT NULL DEFAULT 0 CHECK (must_change_password IN (0, 1)),
    temporary_password_expires_at INTEGER,
    totp_enabled    INTEGER NOT NULL DEFAULT 0 CHECK (totp_enabled IN (0, 1)),
    totp_secret_enc TEXT,
    totp_backup_codes TEXT NOT NULL DEFAULT '[]',
    totp_enabled_at INTEGER,
    totp_last_used_step INTEGER NOT NULL DEFAULT -1,
    last_notifications_clear_at INTEGER NOT NULL DEFAULT 0,
    deleted_at      INTEGER NOT NULL DEFAULT 0,
    deleted_reason  TEXT,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
);
INSERT INTO users VALUES('0c2df6ff-9423-4a6f-ac53-6167ed975cd9','Synthetic Admin','admin@synthetic.test','$2a$10$cZJal0ZUKc2vjY7/6sFWp.D4idweJ8OWZ8uOhio2s3jOt/hRcbga.','',NULL,'active',NULL,NULL,0,NULL,0,NULL,'[]',NULL,-1,0,0,NULL,1797545778,1797545778);
INSERT INTO users VALUES('synth-user-2','Synthetic Manager','manager@synthetic.test','$2a$10$cZJal0ZUKc2vjY7/6sFWp.D4idweJ8OWZ8uOhio2s3jOt/hRcbga.','',NULL,'active',NULL,NULL,0,NULL,0,NULL,'[]',NULL,-1,0,0,NULL,1770000000,1770000000);
CREATE TABLE workspaces (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    type         TEXT NOT NULL DEFAULT 'personal' CHECK (type IN ('personal', 'business')),
    theme_token  TEXT NOT NULL DEFAULT 'violeta',
    company_name   TEXT,
    cnpj_cpf       TEXT,
    address        TEXT,
    phone          TEXT,
    logo_light_url TEXT,
    logo_dark_url  TEXT,
    smtp_host      TEXT,
    smtp_port      INTEGER NOT NULL DEFAULT 587,
    smtp_user      TEXT,
    smtp_pass      TEXT,
    notification_email TEXT,
    email_preferences TEXT NOT NULL DEFAULT '[]',
	monthly_income_reference INTEGER CHECK (monthly_income_reference IS NULL OR monthly_income_reference >= 0),
	monthly_total_cost_reference INTEGER CHECK (monthly_total_cost_reference IS NULL OR monthly_total_cost_reference >= 0),
	monthly_essential_cost_reference INTEGER CHECK (monthly_essential_cost_reference IS NULL OR monthly_essential_cost_reference >= 0),
    created_at     INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at     INTEGER NOT NULL DEFAULT (unixepoch())
);
INSERT INTO workspaces VALUES('fb07832b-bc93-4001-bbd4-7cacf3120ada','Espaço Synthetic','Workspace inicial','personal','violeta',NULL,NULL,NULL,NULL,NULL,NULL,NULL,587,NULL,NULL,NULL,'[]',NULL,NULL,NULL,1797545778,1797545778);
INSERT INTO workspaces VALUES('synth-ws-biz','Synthetic Business','Synthetic business workspace','business','azul','Synthetic Ltda',NULL,NULL,NULL,NULL,NULL,NULL,587,NULL,NULL,NULL,'[]',NULL,NULL,NULL,1770000000,1770000000);
CREATE TABLE workspace_members (
    workspace_id TEXT NOT NULL,
    user_id      TEXT NOT NULL,
    role         TEXT NOT NULL DEFAULT 'USER' CHECK (role IN ('ADMIN', 'MANAGER', 'USER')),
    custom_permissions TEXT NOT NULL DEFAULT '[]',
    joined_at    INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (workspace_id, user_id),
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id)      REFERENCES users(id)      ON DELETE CASCADE
);
INSERT INTO workspace_members VALUES('fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','ADMIN','[]',1797545778);
INSERT INTO workspace_members VALUES('synth-ws-biz','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','ADMIN','[]',1770000000);
INSERT INTO workspace_members VALUES('synth-ws-biz','synth-user-2','MANAGER','[]',1770000000);
INSERT INTO workspace_members VALUES('fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-user-2','USER','[]',1770000000);
CREATE TABLE user_notification_dismissals (
    user_id       TEXT NOT NULL,
    workspace_id  TEXT NOT NULL,
    notification_key TEXT NOT NULL,
    dismissed_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (user_id, workspace_id, notification_key),
    FOREIGN KEY (user_id)      REFERENCES users(id)      ON DELETE CASCADE,
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
);
CREATE TABLE sessions (
    id                 TEXT PRIMARY KEY,
    user_id            TEXT NOT NULL,
    workspace_id       TEXT NOT NULL,
    token_hash         TEXT NOT NULL UNIQUE,
    expires_at         INTEGER NOT NULL,
    revoked_at         INTEGER,
    created_at         INTEGER NOT NULL DEFAULT (unixepoch()),
    reauthenticated_at INTEGER NOT NULL DEFAULT 0, is_remember INTEGER NOT NULL DEFAULT 0,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
);
INSERT INTO sessions VALUES('a2513c0a-968f-4582-9f8d-b377e8647f70','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','fb07832b-bc93-4001-bbd4-7cacf3120ada','30b713f8e452ce78ee112c6739f629305efc72fb1d9d8c776c9de81775499698',1797632178,NULL,1797545778,1797545778,0);
INSERT INTO sessions VALUES('45e479fe-3f85-4edb-a133-8a02b9c3fd1b','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-ws-biz','547a8d717556ce76b8a2db2f630ef8543560916340691834829310562004c4ee',1800137778,NULL,1797545778,1797545778,1);
INSERT INTO sessions VALUES('9dc1d688-79d3-4ec3-a2dc-8270f9d2b950','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-ws-biz','e0de0197170d6014e63eb2d0b709719cc7993ac684b9ad26944151d1b9acae06',1800193627,NULL,1797601627,1797601627,1);
CREATE TABLE pre_auth_sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    method       TEXT NOT NULL CHECK (method IN ('TOTP')),
    expires_at   INTEGER NOT NULL,
    consumed_at  INTEGER,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()), remember_me INTEGER NOT NULL DEFAULT 0,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE mfa_setup_challenges (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    secret_enc   TEXT NOT NULL,
    expires_at   INTEGER NOT NULL,
    consumed_at  INTEGER,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE auth_audit_events (
    id            TEXT PRIMARY KEY,
    user_id       TEXT,
    workspace_id  TEXT,
    event_type    TEXT NOT NULL,
    ip            TEXT NOT NULL DEFAULT '',
    user_agent    TEXT NOT NULL DEFAULT '',
    metadata_json TEXT NOT NULL DEFAULT '{}',
    created_at    INTEGER NOT NULL DEFAULT (unixepoch()),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE SET NULL
);
INSERT INTO auth_audit_events VALUES('5c177b2e-3d05-44be-b108-731c5c9fa48c','0c2df6ff-9423-4a6f-ac53-6167ed975cd9',NULL,'LOGIN_SUCCESS','127.0.0.1','Python-urllib/3.14','{"method":"password"}',1797545778);
INSERT INTO auth_audit_events VALUES('f339bd50-e2bd-4996-9fae-29b6c5139486','0c2df6ff-9423-4a6f-ac53-6167ed975cd9',NULL,'LOGIN_SUCCESS','127.0.0.1','Python-urllib/3.14','{"method":"password"}',1797601627);
CREATE TABLE auth_lockouts (
    user_id               TEXT PRIMARY KEY,
    failed_password_count INTEGER NOT NULL DEFAULT 0 CHECK (failed_password_count >= 0),
    failed_2fa_count      INTEGER NOT NULL DEFAULT 0 CHECK (failed_2fa_count >= 0),
    first_failed_at       INTEGER NOT NULL DEFAULT 0,
    last_failed_at        INTEGER NOT NULL DEFAULT 0,
    locked_until          INTEGER NOT NULL DEFAULT 0,
    lock_reason           TEXT NOT NULL DEFAULT '' CHECK (lock_reason IN ('', 'password', 'totp')),
    updated_at            INTEGER NOT NULL DEFAULT (unixepoch()),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE security_logs (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT,
    user_id      TEXT,
    event_type   TEXT NOT NULL,
    severity     TEXT NOT NULL,
    ip_address   TEXT NOT NULL DEFAULT '',
    user_agent   TEXT NOT NULL DEFAULT '',
    metadata     TEXT NOT NULL DEFAULT '{}',
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE SET NULL,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL
);
INSERT INTO security_logs VALUES('792c0435-5d41-4d4b-b33c-4f4e24e9aa62','synth-ws-biz','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','backup.export.started','INFO','127.0.0.1','Python-urllib/3.14','{"operation_id":"792c0435-5d41-4d4b-b33c-4f4e24e9aa62","generation_id":"bdeac0e4-7a9f-4eba-9d77-8a3e277ab350","actor_user_id":"0c2df6ff-9423-4a6f-ac53-6167ed975cd9","workspace_id":"synth-ws-biz","event":"backup.export.started","state":"authorized","timestamp_utc":"2026-12-17T22:16:18.632715Z","bytes_written":0,"client_receipt_confirmed":false}',1797545778);
INSERT INTO security_logs VALUES('b7aaa6d4-d51e-40ef-8475-1baadedd37b3','synth-ws-biz','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','backup.export.started','INFO','127.0.0.1','Python-urllib/3.14','{"operation_id":"b7aaa6d4-d51e-40ef-8475-1baadedd37b3","generation_id":"4f21bdfc-86b2-4a74-a028-1635af3ae1f1","actor_user_id":"0c2df6ff-9423-4a6f-ac53-6167ed975cd9","workspace_id":"synth-ws-biz","event":"backup.export.started","state":"authorized","timestamp_utc":"2026-12-18T13:47:07.942432Z","bytes_written":0,"client_receipt_confirmed":false}',1797601627);
CREATE TABLE user_notifications (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    workspace_id TEXT,
    title      TEXT NOT NULL DEFAULT '',
    message    TEXT NOT NULL DEFAULT '',
    type       TEXT NOT NULL DEFAULT '',
    dedupe_key TEXT,
    is_read    INTEGER NOT NULL DEFAULT 0 CHECK (is_read IN (0, 1)),
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
INSERT INTO user_notifications VALUES('synth-notif','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','fb07832b-bc93-4001-bbd4-7cacf3120ada','Notificacao sintetica','Mensagem sintetica','info',NULL,0,1770000000);
CREATE TABLE credit_cards (
    id                          TEXT PRIMARY KEY,
    account_id                  TEXT    NOT NULL UNIQUE,
    closing_day                 INTEGER NOT NULL CHECK (closing_day BETWEEN 1 AND 31),
    due_day                     INTEGER NOT NULL CHECK (due_day BETWEEN 1 AND 31),
    credit_limit                INTEGER NOT NULL DEFAULT 0,
    default_payment_account_id  TEXT,
    FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE
);
INSERT INTO credit_cards VALUES('synth-card','synth-acc-card',5,12,500000,'synth-acc-check');
CREATE TABLE invoices (
    id            TEXT PRIMARY KEY,
    account_id    TEXT NOT NULL,
    reference     TEXT NOT NULL,
    closing_date  INTEGER NOT NULL,
    due_date      INTEGER NOT NULL,
    status        TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'CLOSED', 'PAID')),
    paid_at       INTEGER,
    paid_amount   INTEGER,
    created_at    INTEGER NOT NULL DEFAULT (unixepoch()), closing_date_civil TEXT, due_date_civil TEXT,
    FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE,
    UNIQUE (account_id, reference)
);
INSERT INTO invoices VALUES('synth-invoice','synth-acc-card','2026-03',1772400000,1773000000,'PAID',1773100000,30000,1770000000,'2026-03-02','2026-03-09');
CREATE TABLE recurring_series (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL,
    user_id           TEXT,
    active            INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    total_occurrences INTEGER,
    created_at        INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at        INTEGER NOT NULL DEFAULT (unixepoch()),
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id)      REFERENCES users(id)      ON DELETE SET NULL
);
INSERT INTO recurring_series VALUES('synth-series','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1,12,1770000000,1770000000);
CREATE TABLE recurring_rules (
    id                      TEXT PRIMARY KEY,
    workspace_id            TEXT    NOT NULL,
    user_id                 TEXT    NOT NULL,
    account_id              TEXT    NOT NULL,
    destination_account_id  TEXT,
    category_id             TEXT,
    type                    TEXT    NOT NULL CHECK (type IN ('EXPENSE', 'INCOME', 'TRANSFER')),
    amount                  INTEGER NOT NULL CHECK (amount > 0),
    description             TEXT    NOT NULL DEFAULT '',
    start_date              INTEGER NOT NULL,
    frequency               TEXT    NOT NULL CHECK (frequency IN ('DAILY', 'WEEKLY', 'BIWEEKLY', 'MONTHLY', 'BIMONTHLY', 'QUARTERLY', 'SEMIANNUAL', 'ANNUAL')),
    default_payment_status  TEXT    NOT NULL DEFAULT 'PENDING' CHECK (default_payment_status IN ('PAID', 'PENDING')),
    active                  INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    total_occurrences       INTEGER,
    series_id               TEXT,
    parent_rule_id          TEXT,
    effective_start_sequence INTEGER NOT NULL DEFAULT 1,
    effective_end_sequence  INTEGER,
    starts_at               INTEGER,
    end_date                INTEGER,
    contact_id              TEXT,
    due_date_policy         TEXT,
    due_date_offset_days    INTEGER,
    generated_until         INTEGER,
    created_at              INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at              INTEGER NOT NULL DEFAULT (unixepoch()), start_date_civil TEXT, starts_at_civil TEXT, end_date_civil TEXT, generated_until_civil TEXT,
    FOREIGN KEY (workspace_id)           REFERENCES workspaces(id)  ON DELETE CASCADE,
    FOREIGN KEY (user_id)                REFERENCES users(id)       ON DELETE RESTRICT,
    FOREIGN KEY (account_id)             REFERENCES accounts(id)    ON DELETE RESTRICT,
    FOREIGN KEY (destination_account_id) REFERENCES accounts(id)    ON DELETE SET NULL,
    FOREIGN KEY (category_id)            REFERENCES categories(id)  ON DELETE SET NULL,
    FOREIGN KEY (series_id)              REFERENCES recurring_series(id) ON DELETE SET NULL,
    FOREIGN KEY (parent_rule_id)         REFERENCES recurring_rules(id)  ON DELETE SET NULL,
    FOREIGN KEY (contact_id)             REFERENCES contacts(id)         ON DELETE SET NULL
);
INSERT INTO recurring_rules VALUES('synth-rule','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp','EXPENSE',15000,'Recorrencia sintetica',1772323200,'MONTHLY','PENDING',1,12,'synth-series',NULL,1,NULL,NULL,NULL,NULL,NULL,NULL,1836993600,1770000000,1797601627,'2026-03-01',NULL,NULL,'2028-03-18');
CREATE TABLE recurring_materialization_state (
    workspace_id       TEXT PRIMARY KEY,
    materialized_until INTEGER NOT NULL DEFAULT 0,
    last_attempt_at    INTEGER NOT NULL DEFAULT 0,
    last_success_at    INTEGER NOT NULL DEFAULT 0,
    last_error         TEXT,
    status             TEXT NOT NULL DEFAULT 'idle' CHECK (status IN ('idle', 'running', 'error')),
    locked_until       INTEGER NOT NULL DEFAULT 0,
    lock_owner         TEXT,
    created_at         INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at         INTEGER NOT NULL DEFAULT (unixepoch()), materialized_until_civil TEXT,
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
);
INSERT INTO recurring_materialization_state VALUES('fb07832b-bc93-4001-bbd4-7cacf3120ada',1836993600,1797601627,1797601627,NULL,'idle',0,NULL,1770000000,1797601627,'2028-03-18');
CREATE TABLE recurring_occurrence_skips (
    workspace_id          TEXT    NOT NULL,
    series_id             TEXT    NOT NULL,
    recurrence_sequence   INTEGER NOT NULL CHECK (recurrence_sequence > 0),
    original_transaction_id TEXT,
    reason                TEXT    NOT NULL CHECK (reason IN ('single_delete')),
    deleted_by            TEXT,
    deleted_at            INTEGER NOT NULL,
    PRIMARY KEY (workspace_id, series_id, recurrence_sequence)
);
CREATE TABLE contacts (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    custom_client_id TEXT,
    name         TEXT NOT NULL,
    document     TEXT NOT NULL DEFAULT '',
    type         TEXT NOT NULL CHECK (type IN ('client', 'vendor')),
    email        TEXT NOT NULL DEFAULT '',
    phone        TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    UNIQUE (workspace_id, custom_client_id)
);
INSERT INTO contacts VALUES('synth-contact','fb07832b-bc93-4001-bbd4-7cacf3120ada',NULL,'Fornecedor Sintetico','00000000000','vendor','vendor@synthetic.test','0000',1770000000);
CREATE TABLE transactions (
    id                      TEXT PRIMARY KEY,
    workspace_id            TEXT    NOT NULL,
    user_id                 TEXT    NOT NULL,
    account_id              TEXT    NOT NULL,
    destination_account_id  TEXT,
    category_id             TEXT,
    invoice_id              TEXT,
    invoice_override_id     TEXT,
    type                    TEXT    NOT NULL CHECK (type IN ('EXPENSE', 'INCOME', 'TRANSFER')),
    amount                  INTEGER NOT NULL CHECK (amount > 0),
    date                    INTEGER NOT NULL,
    description             TEXT    NOT NULL DEFAULT '',
    notes                   TEXT    NOT NULL DEFAULT '',
    attachment_path         TEXT    NOT NULL DEFAULT '',
    installment_number      INTEGER NOT NULL DEFAULT 1,
    total_installments      INTEGER NOT NULL DEFAULT 1,
    parent_id               TEXT,
    recurring_rule_id       TEXT,
    recurrence_sequence     INTEGER,
    series_id               TEXT,
    is_recurring_exception  INTEGER NOT NULL DEFAULT 0 CHECK (is_recurring_exception IN (0, 1)),
    recurring_exception_reason TEXT,
    -- LEGADO INATIVO: manter somente para compatibilidade e backfill da migration v11.
    -- @deprecated v20: use 'status' column exclusively.
    payment_status          TEXT    NOT NULL DEFAULT 'PAID' CHECK (payment_status IN ('PAID', 'PENDING')),
    status                  TEXT    NOT NULL DEFAULT 'paid' CHECK (status IN ('paid', 'pending')),
    due_date                INTEGER,
    paid_at                 INTEGER,
    scheduled_payment_at    INTEGER,
    scheduled_payment_created_by TEXT,
    scheduled_payment_executed_at INTEGER,
    contact_id              TEXT REFERENCES contacts(id) ON DELETE RESTRICT,
    created_at              INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at              INTEGER NOT NULL DEFAULT (unixepoch()), date_civil TEXT, due_date_civil TEXT, paid_date_civil TEXT, scheduled_payment_date_civil TEXT, effect_mode TEXT NOT NULL DEFAULT 'STANDARD' CHECK(effect_mode IN ('STANDARD','CLASSIFICATION_ONLY')),
    FOREIGN KEY (workspace_id)           REFERENCES workspaces(id)  ON DELETE CASCADE,
    FOREIGN KEY (user_id)                REFERENCES users(id)       ON DELETE RESTRICT,
    FOREIGN KEY (account_id)             REFERENCES accounts(id)    ON DELETE RESTRICT,
    FOREIGN KEY (destination_account_id) REFERENCES accounts(id)    ON DELETE SET NULL,
    FOREIGN KEY (category_id)            REFERENCES categories(id)  ON DELETE SET NULL,
    FOREIGN KEY (invoice_id)             REFERENCES invoices(id)    ON DELETE SET NULL,
    FOREIGN KEY (invoice_override_id)    REFERENCES invoices(id)    ON DELETE SET NULL,
    FOREIGN KEY (parent_id)              REFERENCES transactions(id) ON DELETE SET NULL,
    FOREIGN KEY (recurring_rule_id)      REFERENCES recurring_rules(id) ON DELETE SET NULL,
    FOREIGN KEY (series_id)              REFERENCES recurring_series(id) ON DELETE SET NULL
);
INSERT INTO transactions VALUES('synth-tx-income','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-inc',NULL,NULL,'INCOME',500000,1772323200,'Receita sintetica','','',0,1,NULL,NULL,NULL,NULL,0,NULL,'PAID','paid',NULL,1772323200,NULL,NULL,NULL,NULL,1770000000,1770000000,'2026-03-01',NULL,'2013',NULL,'STANDARD');
INSERT INTO transactions VALUES('synth-tx-expense','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',12345,1772323200,'Despesa sintetica','','attachments/synthetic-receipt.png',0,1,NULL,NULL,NULL,NULL,0,NULL,'PAID','paid',NULL,1772323200,NULL,NULL,NULL,NULL,1770000000,1770000000,'2026-03-01',NULL,'2013',NULL,'STANDARD');
INSERT INTO transactions VALUES('synth-tx-transfer','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check','synth-acc-sav',NULL,NULL,NULL,'TRANSFER',25000,1772323200,'Transferencia sintetica','','',0,1,NULL,NULL,NULL,NULL,0,NULL,'PAID','paid',NULL,1772323200,NULL,NULL,NULL,NULL,1770000000,1770000000,'2026-03-01',NULL,'2013',NULL,'STANDARD');
INSERT INTO transactions VALUES('synth-tx-pending','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',4000,1772323200,'Despesa pendente sintetica','','',0,1,NULL,NULL,NULL,NULL,0,NULL,'PENDING','pending',1773000000,NULL,NULL,NULL,NULL,NULL,1770000000,1770000000,'2026-03-01','2013',NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('synth-tx-card','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-card',NULL,'synth-cat-exp','synth-invoice',NULL,'EXPENSE',30000,1772323200,'Compra cartao sintetica','','',0,1,NULL,NULL,NULL,NULL,0,NULL,'PAID','paid',NULL,1772323200,NULL,NULL,NULL,NULL,1770000000,1770000000,'2026-03-01',NULL,'2013',NULL,'STANDARD');
INSERT INTO transactions VALUES('synth-tx-installment','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',3000,1772323200,'Parcela sintetica','','',1,3,NULL,NULL,NULL,NULL,0,NULL,'PAID','paid',NULL,1772323200,NULL,NULL,NULL,NULL,1770000000,1770000000,'2026-03-01',NULL,'2013',NULL,'STANDARD');
INSERT INTO transactions VALUES('66b7d3d7-6ad3-4ebc-a674-3422bb288661','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1772366400,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',1,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-03-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('e33f9cd7-432f-43b4-bad3-80014c18b41f','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1775044800,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',2,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-04-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('110654f3-4789-45fb-9acd-d57f3c099aa3','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1777636800,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',3,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-05-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('9b099ba9-f37d-4099-88b2-8c0af791f77c','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1780315200,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',4,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-06-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('9dac843a-b1b0-48f8-8408-a65845ba642a','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1782907200,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',5,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-07-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('4e08831a-da86-4100-a0d9-cbd1116a1dd8','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1785585600,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',6,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-08-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('6248c17b-869a-4934-942b-2718d9f0d67e','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1788264000,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',7,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-09-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('06461b0f-b4a6-4d1b-b1b8-25dea7016edc','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1790856000,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',8,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-10-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('2ba0ee88-8095-4df1-b0a1-3b66a671fc33','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1793534400,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',9,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-11-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('3935a456-91a8-47ba-acca-2e67b11d0b00','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1796126400,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',10,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2026-12-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('e849873c-aab1-4bc1-91b2-93b1d733b192','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1798804800,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',11,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2027-01-01',NULL,NULL,NULL,'STANDARD');
INSERT INTO transactions VALUES('91fe2e7b-0643-40dd-96df-462fc9098ebd','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','synth-acc-check',NULL,'synth-cat-exp',NULL,NULL,'EXPENSE',15000,1801483200,'Recorrencia sintetica','','',1,1,NULL,'synth-rule',12,'synth-series',0,NULL,'PAID','pending',NULL,NULL,NULL,NULL,NULL,NULL,1797545778,1797545778,'2027-02-01',NULL,NULL,NULL,'STANDARD');
CREATE TABLE cost_limits (
    id                 TEXT PRIMARY KEY,
    workspace_id       TEXT    NOT NULL,
    category_id        TEXT    NOT NULL,
    max_amount_monthly INTEGER NOT NULL CHECK (max_amount_monthly > 0),
    alert_threshold    INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL DEFAULT (unixepoch()), updated_at INTEGER NOT NULL DEFAULT (unixepoch()), icon_key TEXT,
    FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    FOREIGN KEY (category_id)  REFERENCES categories(id) ON DELETE CASCADE,
    UNIQUE (workspace_id, category_id)
);
INSERT INTO cost_limits VALUES('synth-limit','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-cat-exp',100000,80,1770000000,1770000000,NULL);
CREATE TABLE transaction_status_history (
    id              TEXT PRIMARY KEY,
    transaction_id  TEXT NOT NULL,
    workspace_id    TEXT NOT NULL,
    user_id         TEXT NOT NULL,
    previous_status TEXT,
    new_status      TEXT,
    previous_paid_at INTEGER,
    new_paid_at     INTEGER,
    source          TEXT NOT NULL DEFAULT 'manual',
    created_at      INTEGER NOT NULL
);
INSERT INTO transaction_status_history VALUES('synth-tsh','synth-tx-pending','fb07832b-bc93-4001-bbd4-7cacf3120ada','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','paid','pending',NULL,NULL,'manual',1770000000);
CREATE TABLE schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at INTEGER NOT NULL DEFAULT (unixepoch())
	);
INSERT INTO schema_migrations VALUES(1,'baseline_recurrence_and_indexes',1797545777);
INSERT INTO schema_migrations VALUES(2,'transactions_recurrence_columns',1797545777);
INSERT INTO schema_migrations VALUES(3,'users_categories_notifications_additions',1797545777);
INSERT INTO schema_migrations VALUES(4,'sessions_table_for_auth',1797545777);
INSERT INTO schema_migrations VALUES(5,'auth_hardening_status_activation_and_session_workspace',1797545777);
INSERT INTO schema_migrations VALUES(6,'users_profile_photo_path',1797545777);
INSERT INTO schema_migrations VALUES(7,'categories_macro_group',1797545777);
INSERT INTO schema_migrations VALUES(8,'categories_parent_and_nullable_macro_group',1797545777);
INSERT INTO schema_migrations VALUES(9,'users_default_workspace_id',1797545777);
INSERT INTO schema_migrations VALUES(10,'security_2fa_preauth_and_auth_audit',1797545777);
INSERT INTO schema_migrations VALUES(11,'b2b_workspaces_contacts_and_transaction_status',1797545777);
INSERT INTO schema_migrations VALUES(12,'categories_macro_group_free_text',1797545777);
INSERT INTO schema_migrations VALUES(13,'contacts_custom_client_id_unique',1797545777);
INSERT INTO schema_migrations VALUES(14,'accounts_provider_slug_and_color',1797545777);
INSERT INTO schema_migrations VALUES(15,'workspaces_theme_token',1797545777);
INSERT INTO schema_migrations VALUES(16,'workspace_members_custom_permissions',1797545777);
INSERT INTO schema_migrations VALUES(17,'workspaces_logo_columns_and_security_logs',1797545777);
INSERT INTO schema_migrations VALUES(18,'workspaces_smtp_and_alert_preferences',1797545777);
INSERT INTO schema_migrations VALUES(19,'user_notifications_for_security_alerts',1797545777);
INSERT INTO schema_migrations VALUES(20,'transaction_engine_hardening_indexes',1797545777);
INSERT INTO schema_migrations VALUES(21,'recurring_rules_total_occurrences',1797545777);
INSERT INTO schema_migrations VALUES(22,'invoices_reference_by_due_date',1797545777);
INSERT INTO schema_migrations VALUES(23,'credit_card_transactions_invoice_backfill',1797545777);
INSERT INTO schema_migrations VALUES(24,'transactions_recurring_unique_duplicate_prevention',1797545777);
INSERT INTO schema_migrations VALUES(25,'transactions_recurring_drop_unique_index',1797545777);
INSERT INTO schema_migrations VALUES(26,'cost_limits_alert_threshold',1797545777);
INSERT INTO schema_migrations VALUES(27,'cost_limits_timestamps',1797545777);
INSERT INTO schema_migrations VALUES(28,'workspace_members_custom_permissions_registry_guard',1797545777);
INSERT INTO schema_migrations VALUES(29,'boxes_target_date',1797545777);
INSERT INTO schema_migrations VALUES(30,'box_virtual_ledger_release_events',1797545777);
INSERT INTO schema_migrations VALUES(31,'box_virtual_ledger_consume_reversal_audit_fields',1797545777);
INSERT INTO schema_migrations VALUES(32,'boxes_monthly_yield_rate',1797545777);
INSERT INTO schema_migrations VALUES(33,'sessions_remember_me_flags',1797545777);
INSERT INTO schema_migrations VALUES(34,'user_notifications_workspace_isolation',1797545777);
INSERT INTO schema_migrations VALUES(35,'accounts_icon_and_wallet_type',1797545777);
INSERT INTO schema_migrations VALUES(36,'accounts_archived_at',1797545777);
INSERT INTO schema_migrations VALUES(37,'auth_lockouts',1797545777);
INSERT INTO schema_migrations VALUES(38,'temporary_password_recovery',1797545777);
INSERT INTO schema_migrations VALUES(39,'invoice_payments_schema',1797545777);
INSERT INTO schema_migrations VALUES(40,'accounts_sort_order',1797545777);
INSERT INTO schema_migrations VALUES(41,'boxes_nullable_category',1797545777);
INSERT INTO schema_migrations VALUES(42,'add_users_deleted_columns',1797545777);
INSERT INTO schema_migrations VALUES(43,'add_transactions_paid_at',1797545777);
INSERT INTO schema_migrations VALUES(44,'add_transaction_status_history',1797545777);
INSERT INTO schema_migrations VALUES(45,'credit_cards_default_payment_account',1797545777);
INSERT INTO schema_migrations VALUES(46,'scheduled_transaction_payments',1797545777);
INSERT INTO schema_migrations VALUES(47,'notification_dedupe_key',1797545777);
INSERT INTO schema_migrations VALUES(48,'transaction_status_history_source',1797545777);
INSERT INTO schema_migrations VALUES(49,'business_canonical_categories_repair',1797545777);
INSERT INTO schema_migrations VALUES(50,'recurring_series_versioning_base',1797545777);
INSERT INTO schema_migrations VALUES(51,'recurring_materialization_state',1797545777);
INSERT INTO schema_migrations VALUES(52,'civil_date_columns',1797545777);
INSERT INTO schema_migrations VALUES(53,'recurring_rules_active_leaf_invariant',1797545777);
INSERT INTO schema_migrations VALUES(54,'recurring_occurrence_skips',1797545777);
INSERT INTO schema_migrations VALUES(55,'box_monthly_recharge_identity',1797545777);
INSERT INTO schema_migrations VALUES(56,'box_contribution_lifecycle',1797545777);
INSERT INTO schema_migrations VALUES(57,'workspace_monthly_planning_references',1797545777);
INSERT INTO schema_migrations VALUES(58,'invoice_payment_reversal_identity',1797545777);
INSERT INTO schema_migrations VALUES(59,'recurring_occurrence_blocks',1797545777);
INSERT INTO schema_migrations VALUES(60,'transaction_refunds',1797545777);
INSERT INTO schema_migrations VALUES(61,'invoice_general_refunds',1797545777);
INSERT INTO schema_migrations VALUES(62,'auth_mfa_step_up_and_totp_replay_protection',1797545777);
INSERT INTO schema_migrations VALUES(63,'session_recent_reauthentication',1797545777);
INSERT INTO schema_migrations VALUES(64,'account_balance_adjustments',1797545777);
INSERT INTO schema_migrations VALUES(65,'investments_and_valuations',1797545777);
INSERT INTO schema_migrations VALUES(66,'icon_keys_for_categories_limits_and_boxes',1797545777);
INSERT INTO schema_migrations VALUES(67,'transaction_refund_invariants',1797545777);
INSERT INTO schema_migrations VALUES(68,'transaction_refund_parent_hardening',1797545777);
INSERT INTO schema_migrations VALUES(70,'investment_purchases',1797545777);
INSERT INTO schema_migrations VALUES(71,'investment_withdrawals',1797545777);
INSERT INTO schema_migrations VALUES(72,'investment_reference_revisions',1797545777);
INSERT INTO schema_migrations VALUES(73,'investment_financial_integration',1797545777);
INSERT INTO schema_migrations VALUES(74,'investment_settlements',1797545777);
INSERT INTO schema_migrations VALUES(75,'investment_settlement_financial',1797545777);
INSERT INTO schema_migrations VALUES(76,'investment_result_classification',1797545777);
INSERT INTO schema_migrations VALUES(77,'investment_adoption_confirmation',1797545777);
INSERT INTO schema_migrations VALUES(79,'investment_cancellation',1797545777);
INSERT INTO schema_migrations VALUES(80,'investment_purchase_reversal',1797545777);
INSERT INTO schema_migrations VALUES(81,'investment_record_cancellation',1797545777);
INSERT INTO schema_migrations VALUES(82,'investment_purchase_reversal_operability',1797545777);
INSERT INTO schema_migrations VALUES(83,'reserve_physical_removal',1797545777);
INSERT INTO schema_migrations VALUES(84,'investment_patrimony_integration',1797545777);
CREATE TABLE IF NOT EXISTS "categories" (
				id           TEXT PRIMARY KEY,
				workspace_id TEXT NOT NULL,
				name         TEXT NOT NULL,
				icon         TEXT NOT NULL DEFAULT 'tag',
				color        TEXT NOT NULL DEFAULT '#6b7280',
				type         TEXT NOT NULL CHECK (type IN ('EXPENSE', 'INCOME')),
				macro_group  TEXT,
				parent_id    TEXT,
				is_fixed     INTEGER NOT NULL DEFAULT 0 CHECK (is_fixed IN (0, 1)),
				created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
				FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
				FOREIGN KEY (parent_id) REFERENCES "categories"(id) ON DELETE CASCADE
			);
INSERT INTO categories VALUES('d8eea72b-d101-473f-86dd-f8522d210959','fb07832b-bc93-4001-bbd4-7cacf3120ada','Trabalho e Renda','briefcase','#6b7280','INCOME','Receitas',NULL,0,1797545778);
INSERT INTO categories VALUES('71d01695-0ffe-4620-b3d3-96b2c3914aaa','fb07832b-bc93-4001-bbd4-7cacf3120ada','Salário','circle-dollar-sign','#6b7280','INCOME','Receitas','d8eea72b-d101-473f-86dd-f8522d210959',0,1797545778);
INSERT INTO categories VALUES('170632bf-0cfb-409d-9672-6992a62ed9ca','fb07832b-bc93-4001-bbd4-7cacf3120ada','Pró-labore','wallet','#6b7280','INCOME','Receitas','d8eea72b-d101-473f-86dd-f8522d210959',0,1797545778);
INSERT INTO categories VALUES('0cf9b1c7-8456-45ad-bf8a-642abb379009','fb07832b-bc93-4001-bbd4-7cacf3120ada','Freelance','users','#6b7280','INCOME','Receitas','d8eea72b-d101-473f-86dd-f8522d210959',0,1797545778);
INSERT INTO categories VALUES('9fd5f320-6c29-4c8f-8b7c-b953a9783846','fb07832b-bc93-4001-bbd4-7cacf3120ada','Comissão','trending-up','#6b7280','INCOME','Receitas','d8eea72b-d101-473f-86dd-f8522d210959',0,1797545778);
INSERT INTO categories VALUES('b721ec45-db68-4445-b025-2948b92b771e','fb07832b-bc93-4001-bbd4-7cacf3120ada','Bônus','hand-coins','#6b7280','INCOME','Receitas','d8eea72b-d101-473f-86dd-f8522d210959',0,1797545778);
INSERT INTO categories VALUES('a04fcad6-65d5-47ae-9380-ec3b2ff03174','fb07832b-bc93-4001-bbd4-7cacf3120ada','13º salário','circle-dollar-sign','#6b7280','INCOME','Receitas','d8eea72b-d101-473f-86dd-f8522d210959',0,1797545778);
INSERT INTO categories VALUES('11f8ac33-da05-47c1-a3b1-b08a4dbda377','fb07832b-bc93-4001-bbd4-7cacf3120ada','Reembolso recebido','repeat','#6b7280','INCOME','Receitas','d8eea72b-d101-473f-86dd-f8522d210959',0,1797545778);
INSERT INTO categories VALUES('d04a34da-0986-4c86-b8a1-9c8f6f3755a7','fb07832b-bc93-4001-bbd4-7cacf3120ada','Rendimentos','trending-up','#6b7280','INCOME','Receitas',NULL,0,1797545778);
INSERT INTO categories VALUES('203dceeb-2cc7-49b3-838c-2f7d2d567224','fb07832b-bc93-4001-bbd4-7cacf3120ada','Juros','percent','#6b7280','INCOME','Receitas','d04a34da-0986-4c86-b8a1-9c8f6f3755a7',0,1797545778);
INSERT INTO categories VALUES('751de319-f72b-45a7-8e61-e411cce43c79','fb07832b-bc93-4001-bbd4-7cacf3120ada','Dividendos','hand-coins','#6b7280','INCOME','Receitas','d04a34da-0986-4c86-b8a1-9c8f6f3755a7',0,1797545778);
INSERT INTO categories VALUES('7707bd15-b5f6-49d6-84bb-1a3c4ee249fb','fb07832b-bc93-4001-bbd4-7cacf3120ada','Rendimentos de investimentos','chart-line','#6b7280','INCOME','Receitas','d04a34da-0986-4c86-b8a1-9c8f6f3755a7',0,1797545778);
INSERT INTO categories VALUES('9938195c-699c-4082-92bc-5abbd9cc3f41','fb07832b-bc93-4001-bbd4-7cacf3120ada','Cashback','coins','#6b7280','INCOME','Receitas','d04a34da-0986-4c86-b8a1-9c8f6f3755a7',0,1797545778);
INSERT INTO categories VALUES('ecffe0a8-9cdc-4241-bb1b-1e8c02e46f16','fb07832b-bc93-4001-bbd4-7cacf3120ada','Aluguel recebido','house','#6b7280','INCOME','Receitas','d04a34da-0986-4c86-b8a1-9c8f6f3755a7',0,1797545778);
INSERT INTO categories VALUES('90cc8d25-d3d6-4926-868c-d7d8210c92c8','fb07832b-bc93-4001-bbd4-7cacf3120ada','Outras Receitas','banknote-arrow-up','#6b7280','INCOME','Receitas',NULL,0,1797545778);
INSERT INTO categories VALUES('8f27a79a-23bd-4dc9-84ae-d036526b1eff','fb07832b-bc93-4001-bbd4-7cacf3120ada','Presente recebido','gift','#6b7280','INCOME','Receitas','90cc8d25-d3d6-4926-868c-d7d8210c92c8',0,1797545778);
INSERT INTO categories VALUES('be956253-7fa0-43e5-a4a7-17854103f5d2','fb07832b-bc93-4001-bbd4-7cacf3120ada','Venda de item usado','trending-up','#6b7280','INCOME','Receitas','90cc8d25-d3d6-4926-868c-d7d8210c92c8',0,1797545778);
INSERT INTO categories VALUES('0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0','fb07832b-bc93-4001-bbd4-7cacf3120ada','Moradia','house','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('0a343dd2-87f2-4841-ad70-77c3e3a31f06','fb07832b-bc93-4001-bbd4-7cacf3120ada','Aluguel','house','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('728f5a79-e5bf-4785-83a8-e18adbd7869c','fb07832b-bc93-4001-bbd4-7cacf3120ada','Condomínio','house','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('acda0d80-01dd-44c4-8964-e2d56dc619c0','fb07832b-bc93-4001-bbd4-7cacf3120ada','Energia elétrica','zap','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('5cf71657-322d-4f89-bd9e-a4066f481c1a','fb07832b-bc93-4001-bbd4-7cacf3120ada','Água','droplets','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('f6473474-3232-4cbb-bfa6-b4742b4d98e9','fb07832b-bc93-4001-bbd4-7cacf3120ada','Gás','flame','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('c7c04bc9-52cf-483e-a687-0ec97dd20bff','fb07832b-bc93-4001-bbd4-7cacf3120ada','Internet residencial','wifi','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('7d26acbe-c162-4682-9095-4267c4a9fc51','fb07832b-bc93-4001-bbd4-7cacf3120ada','IPTU','receipt','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('6f26d4f0-4288-4271-9cfa-686c9883fde2','fb07832b-bc93-4001-bbd4-7cacf3120ada','Manutenção da casa','wrench','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('17c509aa-584e-49cf-9993-c8c7c78a3115','fb07832b-bc93-4001-bbd4-7cacf3120ada','Seguro residencial','house','#6b7280','EXPENSE','Essencial','0641da9f-9d6d-4b41-9fd1-9e2d0606a0d0',0,1797545778);
INSERT INTO categories VALUES('976c67fd-3ddd-401f-9ce5-493efa8da8e6','fb07832b-bc93-4001-bbd4-7cacf3120ada','Alimentação','utensils','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('d13b5a86-b4cb-4d22-ab1c-1b03225949ea','fb07832b-bc93-4001-bbd4-7cacf3120ada','Supermercado','shopping-cart','#6b7280','EXPENSE','Essencial','976c67fd-3ddd-401f-9ce5-493efa8da8e6',0,1797545778);
INSERT INTO categories VALUES('352e1364-ab1c-4aba-b5a1-e29ec94c33ee','fb07832b-bc93-4001-bbd4-7cacf3120ada','Feira','tag','#6b7280','EXPENSE','Essencial','976c67fd-3ddd-401f-9ce5-493efa8da8e6',0,1797545778);
INSERT INTO categories VALUES('c3a83f3f-a922-4bad-9712-4284f2e15dc1','fb07832b-bc93-4001-bbd4-7cacf3120ada','Açougue','salad','#6b7280','EXPENSE','Essencial','976c67fd-3ddd-401f-9ce5-493efa8da8e6',0,1797545778);
INSERT INTO categories VALUES('a04e1a9d-e2aa-4025-8bcc-b278bd903fe5','fb07832b-bc93-4001-bbd4-7cacf3120ada','Hortifruti','salad','#6b7280','EXPENSE','Essencial','976c67fd-3ddd-401f-9ce5-493efa8da8e6',0,1797545778);
INSERT INTO categories VALUES('c83f78dd-8ee3-4810-b56e-b5aa5704ad92','fb07832b-bc93-4001-bbd4-7cacf3120ada','Padaria básica','coffee','#6b7280','EXPENSE','Essencial','976c67fd-3ddd-401f-9ce5-493efa8da8e6',0,1797545778);
INSERT INTO categories VALUES('04fa18f7-9b0c-4b05-871f-4655f61284fe','fb07832b-bc93-4001-bbd4-7cacf3120ada','Itens de cozinha','tag','#6b7280','EXPENSE','Essencial','976c67fd-3ddd-401f-9ce5-493efa8da8e6',0,1797545778);
INSERT INTO categories VALUES('ef4a5c47-feef-4c16-81a2-830f338b216c','fb07832b-bc93-4001-bbd4-7cacf3120ada','Transporte','bus','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('df2f98d2-5c05-4fdf-8fa6-242438f5b60c','fb07832b-bc93-4001-bbd4-7cacf3120ada','Combustível','fuel','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('be9b1a0d-10be-4525-bb72-e4f399a272d3','fb07832b-bc93-4001-bbd4-7cacf3120ada','Transporte público','bus','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('879a5c25-0507-4091-9555-c50410a76498','fb07832b-bc93-4001-bbd4-7cacf3120ada','Aplicativo/Taxi essencial','car','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('680a7f0d-616c-4e29-80ac-a046069972d2','fb07832b-bc93-4001-bbd4-7cacf3120ada','Pedágio','car','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('537389c8-1fe4-45aa-86e3-c98f22103077','fb07832b-bc93-4001-bbd4-7cacf3120ada','Estacionamento','car','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('a1ec14a2-2fd3-4699-90ca-9840c59571ea','fb07832b-bc93-4001-bbd4-7cacf3120ada','Manutenção do veículo','car','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('282f5e1c-dd38-48f3-ad4b-f989ad6e97a2','fb07832b-bc93-4001-bbd4-7cacf3120ada','Seguro do veículo','car','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('b086e1c6-e9db-4a2b-8733-a140c95c7f00','fb07832b-bc93-4001-bbd4-7cacf3120ada','IPVA/Licenciamento','car','#6b7280','EXPENSE','Essencial','ef4a5c47-feef-4c16-81a2-830f338b216c',0,1797545778);
INSERT INTO categories VALUES('ac3e25e2-a54a-47da-956b-d39aa02db88a','fb07832b-bc93-4001-bbd4-7cacf3120ada','Saúde','heart-pulse','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('0adb2ef5-2861-4db6-9d30-004cc3720430','fb07832b-bc93-4001-bbd4-7cacf3120ada','Plano de saúde','heart-pulse','#6b7280','EXPENSE','Essencial','ac3e25e2-a54a-47da-956b-d39aa02db88a',0,1797545778);
INSERT INTO categories VALUES('a59413b5-baea-4eb7-834a-a8a5adb44a05','fb07832b-bc93-4001-bbd4-7cacf3120ada','Consulta médica','stethoscope','#6b7280','EXPENSE','Essencial','ac3e25e2-a54a-47da-956b-d39aa02db88a',0,1797545778);
INSERT INTO categories VALUES('6a82ae82-ffe9-42f9-a128-cf2f84624493','fb07832b-bc93-4001-bbd4-7cacf3120ada','Exames','syringe','#6b7280','EXPENSE','Essencial','ac3e25e2-a54a-47da-956b-d39aa02db88a',0,1797545778);
INSERT INTO categories VALUES('dfa8e5e5-b6ba-49bf-9fee-4ffb7c79d808','fb07832b-bc93-4001-bbd4-7cacf3120ada','Farmácia','pill','#6b7280','EXPENSE','Essencial','ac3e25e2-a54a-47da-956b-d39aa02db88a',0,1797545778);
INSERT INTO categories VALUES('094c6a7e-e81f-4b02-a7dc-ae78bc2e9b50','fb07832b-bc93-4001-bbd4-7cacf3120ada','Dentista','stethoscope','#6b7280','EXPENSE','Essencial','ac3e25e2-a54a-47da-956b-d39aa02db88a',0,1797545778);
INSERT INTO categories VALUES('f5b6a2e1-d2dc-40d2-842d-8d5044d48202','fb07832b-bc93-4001-bbd4-7cacf3120ada','Terapia','hand-heart','#6b7280','EXPENSE','Essencial','ac3e25e2-a54a-47da-956b-d39aa02db88a',0,1797545778);
INSERT INTO categories VALUES('61e26972-15cc-40ea-a6c3-1c67aa50a79b','fb07832b-bc93-4001-bbd4-7cacf3120ada','Óculos/Lentes','shopping-bag','#6b7280','EXPENSE','Essencial','ac3e25e2-a54a-47da-956b-d39aa02db88a',0,1797545778);
INSERT INTO categories VALUES('917a7a2a-3f4f-4bb3-a50d-ac170e012e18','fb07832b-bc93-4001-bbd4-7cacf3120ada','Pet','paw-print','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('afd1d05e-ac1c-471d-8314-2f71e2207660','fb07832b-bc93-4001-bbd4-7cacf3120ada','Ração','bone','#6b7280','EXPENSE','Essencial','917a7a2a-3f4f-4bb3-a50d-ac170e012e18',0,1797545778);
INSERT INTO categories VALUES('79bfd802-14aa-4a51-ba48-5baa94fb43f8','fb07832b-bc93-4001-bbd4-7cacf3120ada','Areia/Higiene','brush','#6b7280','EXPENSE','Essencial','917a7a2a-3f4f-4bb3-a50d-ac170e012e18',0,1797545778);
INSERT INTO categories VALUES('254b2841-2d46-49ca-b20e-538baab59fff','fb07832b-bc93-4001-bbd4-7cacf3120ada','Veterinário','stethoscope','#6b7280','EXPENSE','Essencial','917a7a2a-3f4f-4bb3-a50d-ac170e012e18',0,1797545778);
INSERT INTO categories VALUES('de4601c8-456a-4b99-b8b1-7a384940c4b8','fb07832b-bc93-4001-bbd4-7cacf3120ada','Medicamentos','pill','#6b7280','EXPENSE','Essencial','917a7a2a-3f4f-4bb3-a50d-ac170e012e18',0,1797545778);
INSERT INTO categories VALUES('9c212bcf-cafe-456a-b7e3-f30e0e5fd350','fb07832b-bc93-4001-bbd4-7cacf3120ada','Vacinas','syringe','#6b7280','EXPENSE','Essencial','917a7a2a-3f4f-4bb3-a50d-ac170e012e18',0,1797545778);
INSERT INTO categories VALUES('814c0d54-68eb-43cd-96c7-b319de81bae7','fb07832b-bc93-4001-bbd4-7cacf3120ada','Plano de saúde pet','heart-pulse','#6b7280','EXPENSE','Essencial','917a7a2a-3f4f-4bb3-a50d-ac170e012e18',0,1797545778);
INSERT INTO categories VALUES('ae8ad618-bf65-4e6c-ac3f-957b2b332887','fb07832b-bc93-4001-bbd4-7cacf3120ada','Educação e Trabalho','graduation-cap','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('2aa3ca59-6576-47da-a27c-7920bb015430','fb07832b-bc93-4001-bbd4-7cacf3120ada','Escola/Faculdade','graduation-cap','#6b7280','EXPENSE','Essencial','ae8ad618-bf65-4e6c-ac3f-957b2b332887',0,1797545778);
INSERT INTO categories VALUES('22e95ea5-139a-4444-91d2-8fdb65c4cf6f','fb07832b-bc93-4001-bbd4-7cacf3120ada','Cursos profissionais','graduation-cap','#6b7280','EXPENSE','Essencial','ae8ad618-bf65-4e6c-ac3f-957b2b332887',0,1797545778);
INSERT INTO categories VALUES('1b662a2b-1f70-43f2-a877-e0c0f77bd7a3','fb07832b-bc93-4001-bbd4-7cacf3120ada','Material de estudo','book-open','#6b7280','EXPENSE','Essencial','ae8ad618-bf65-4e6c-ac3f-957b2b332887',0,1797545778);
INSERT INTO categories VALUES('ca171f85-1a57-4cd2-88bd-730189674cb2','fb07832b-bc93-4001-bbd4-7cacf3120ada','Livros técnicos','book-open','#6b7280','EXPENSE','Essencial','ae8ad618-bf65-4e6c-ac3f-957b2b332887',0,1797545778);
INSERT INTO categories VALUES('c6c022cd-4b05-47f2-9546-4680f6d49953','fb07832b-bc93-4001-bbd4-7cacf3120ada','Ferramentas de trabalho','briefcase','#6b7280','EXPENSE','Essencial','ae8ad618-bf65-4e6c-ac3f-957b2b332887',0,1797545778);
INSERT INTO categories VALUES('5d2d7a12-54cb-4212-9022-76a460290e54','fb07832b-bc93-4001-bbd4-7cacf3120ada','Certificações','graduation-cap','#6b7280','EXPENSE','Essencial','ae8ad618-bf65-4e6c-ac3f-957b2b332887',0,1797545778);
INSERT INTO categories VALUES('e6846b89-3cd7-476b-bfd0-04bb2288e248','fb07832b-bc93-4001-bbd4-7cacf3120ada','Financeiro','chart-column','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('47322b4c-f01f-492f-addf-ff211c1bda4c','fb07832b-bc93-4001-bbd4-7cacf3120ada','Tarifas bancárias','receipt','#6b7280','EXPENSE','Essencial','e6846b89-3cd7-476b-bfd0-04bb2288e248',0,1797545778);
INSERT INTO categories VALUES('cad977b5-927b-469d-9ec0-3dbd7214bea6','fb07832b-bc93-4001-bbd4-7cacf3120ada','Juros','percent','#6b7280','EXPENSE','Essencial','e6846b89-3cd7-476b-bfd0-04bb2288e248',0,1797545778);
INSERT INTO categories VALUES('2fd27196-65d5-4d74-9be4-6059c6a6366c','fb07832b-bc93-4001-bbd4-7cacf3120ada','Multas','receipt','#6b7280','EXPENSE','Essencial','e6846b89-3cd7-476b-bfd0-04bb2288e248',0,1797545778);
INSERT INTO categories VALUES('db26abfc-066c-4271-bc61-bc19d23f3e6b','fb07832b-bc93-4001-bbd4-7cacf3120ada','IOF','receipt','#6b7280','EXPENSE','Essencial','e6846b89-3cd7-476b-bfd0-04bb2288e248',0,1797545778);
INSERT INTO categories VALUES('359548df-25a4-49cf-9d7a-ad8e44b28719','fb07832b-bc93-4001-bbd4-7cacf3120ada','Anuidade de cartão','credit-card','#6b7280','EXPENSE','Essencial','e6846b89-3cd7-476b-bfd0-04bb2288e248',0,1797545778);
INSERT INTO categories VALUES('6ae0098c-3478-4785-b962-5583f92cc756','fb07832b-bc93-4001-bbd4-7cacf3120ada','Empréstimos','banknote','#6b7280','EXPENSE','Essencial','e6846b89-3cd7-476b-bfd0-04bb2288e248',0,1797545778);
INSERT INTO categories VALUES('39b8aa75-3f69-4750-9e99-d9a6747b1e68','fb07832b-bc93-4001-bbd4-7cacf3120ada','Financiamentos','banknote','#6b7280','EXPENSE','Essencial','e6846b89-3cd7-476b-bfd0-04bb2288e248',0,1797545778);
INSERT INTO categories VALUES('22373e15-46c9-47cd-9f3f-29bc920b5c44','fb07832b-bc93-4001-bbd4-7cacf3120ada','Obrigações e Documentos','briefcase','#6b7280','EXPENSE','Essencial',NULL,0,1797545778);
INSERT INTO categories VALUES('bf638098-96d7-47ed-8cbb-030a54e0fde7','fb07832b-bc93-4001-bbd4-7cacf3120ada','Imposto de renda','receipt','#6b7280','EXPENSE','Essencial','22373e15-46c9-47cd-9f3f-29bc920b5c44',0,1797545778);
INSERT INTO categories VALUES('76591726-4fb3-496b-8b52-1dff5900a1a1','fb07832b-bc93-4001-bbd4-7cacf3120ada','Taxas públicas','receipt','#6b7280','EXPENSE','Essencial','22373e15-46c9-47cd-9f3f-29bc920b5c44',0,1797545778);
INSERT INTO categories VALUES('b449e468-c6c5-4fa2-be9e-214c8e12f101','fb07832b-bc93-4001-bbd4-7cacf3120ada','Cartório','briefcase','#6b7280','EXPENSE','Essencial','22373e15-46c9-47cd-9f3f-29bc920b5c44',0,1797545778);
INSERT INTO categories VALUES('dfeb3f14-9f8a-48a9-9345-272f609a5dc1','fb07832b-bc93-4001-bbd4-7cacf3120ada','Documentos','briefcase','#6b7280','EXPENSE','Essencial','22373e15-46c9-47cd-9f3f-29bc920b5c44',0,1797545778);
INSERT INTO categories VALUES('00fd7ce3-d8aa-4773-bc63-fc019ac40f7b','fb07832b-bc93-4001-bbd4-7cacf3120ada','Seguro obrigatório','car','#6b7280','EXPENSE','Essencial','22373e15-46c9-47cd-9f3f-29bc920b5c44',0,1797545778);
INSERT INTO categories VALUES('97442d4e-276e-42c1-a068-bc63ee586c7a','fb07832b-bc93-4001-bbd4-7cacf3120ada','Refeições','utensils','#6b7280','EXPENSE','Estilo de Vida',NULL,0,1797545778);
INSERT INTO categories VALUES('5c2f3e3d-249d-47a5-9ff5-9ef55623b4e8','fb07832b-bc93-4001-bbd4-7cacf3120ada','Delivery','bike','#6b7280','EXPENSE','Estilo de Vida','97442d4e-276e-42c1-a068-bc63ee586c7a',0,1797545778);
INSERT INTO categories VALUES('26070514-383c-4d60-a335-edd7c8dbeb51','fb07832b-bc93-4001-bbd4-7cacf3120ada','Restaurante','utensils','#6b7280','EXPENSE','Estilo de Vida','97442d4e-276e-42c1-a068-bc63ee586c7a',0,1797545778);
INSERT INTO categories VALUES('09765dc7-c015-451b-9261-d3781c7b51c1','fb07832b-bc93-4001-bbd4-7cacf3120ada','Café','coffee','#6b7280','EXPENSE','Estilo de Vida','97442d4e-276e-42c1-a068-bc63ee586c7a',0,1797545778);
INSERT INTO categories VALUES('dc562252-37e8-4c99-8b23-a8b83655979a','fb07832b-bc93-4001-bbd4-7cacf3120ada','Bar','beer','#6b7280','EXPENSE','Estilo de Vida','97442d4e-276e-42c1-a068-bc63ee586c7a',0,1797545778);
INSERT INTO categories VALUES('72c680a5-5990-4f42-9bc1-141ae02e0159','fb07832b-bc93-4001-bbd4-7cacf3120ada','Marmitas','utensils','#6b7280','EXPENSE','Estilo de Vida','97442d4e-276e-42c1-a068-bc63ee586c7a',0,1797545778);
INSERT INTO categories VALUES('0b85780c-bf8f-4379-9f64-e3f2687c5c11','fb07832b-bc93-4001-bbd4-7cacf3120ada','Lanches','coffee','#6b7280','EXPENSE','Estilo de Vida','97442d4e-276e-42c1-a068-bc63ee586c7a',0,1797545778);
INSERT INTO categories VALUES('b238e6c1-43f4-48bf-b90b-b09e19c7508d','fb07832b-bc93-4001-bbd4-7cacf3120ada','Doces/Sobremesas','cake','#6b7280','EXPENSE','Estilo de Vida','97442d4e-276e-42c1-a068-bc63ee586c7a',0,1797545778);
INSERT INTO categories VALUES('ae70f4fa-5a25-4ebb-ae0a-cdecbc023055','fb07832b-bc93-4001-bbd4-7cacf3120ada','Lazer','popcorn','#6b7280','EXPENSE','Estilo de Vida',NULL,0,1797545778);
INSERT INTO categories VALUES('8e0057e9-2994-4dd3-b5d2-e018b7eddf09','fb07832b-bc93-4001-bbd4-7cacf3120ada','Cinema/Eventos','film','#6b7280','EXPENSE','Estilo de Vida','ae70f4fa-5a25-4ebb-ae0a-cdecbc023055',0,1797545778);
INSERT INTO categories VALUES('abff44d9-f193-4d45-809f-a8c1100d5df6','fb07832b-bc93-4001-bbd4-7cacf3120ada','Streaming','film','#6b7280','EXPENSE','Estilo de Vida','ae70f4fa-5a25-4ebb-ae0a-cdecbc023055',0,1797545778);
INSERT INTO categories VALUES('2c1a2242-af47-4d83-8a25-aba764adb8f4','fb07832b-bc93-4001-bbd4-7cacf3120ada','Passeios','footprints','#6b7280','EXPENSE','Estilo de Vida','ae70f4fa-5a25-4ebb-ae0a-cdecbc023055',0,1797545778);
INSERT INTO categories VALUES('fa299e6c-f8ef-4dd1-9ef6-6eaa91807b92','fb07832b-bc93-4001-bbd4-7cacf3120ada','Viagens','plane','#6b7280','EXPENSE','Estilo de Vida','ae70f4fa-5a25-4ebb-ae0a-cdecbc023055',0,1797545778);
INSERT INTO categories VALUES('f8e84649-b6a0-4260-af15-0621224d70ce','fb07832b-bc93-4001-bbd4-7cacf3120ada','Jogos','gamepad','#6b7280','EXPENSE','Estilo de Vida','ae70f4fa-5a25-4ebb-ae0a-cdecbc023055',0,1797545778);
INSERT INTO categories VALUES('cc985b9a-52de-4370-96ae-8985e66a42ed','fb07832b-bc93-4001-bbd4-7cacf3120ada','Hobbies','palette','#6b7280','EXPENSE','Estilo de Vida','ae70f4fa-5a25-4ebb-ae0a-cdecbc023055',0,1797545778);
INSERT INTO categories VALUES('77451cd7-3923-4b63-97b8-248d191e985d','fb07832b-bc93-4001-bbd4-7cacf3120ada','Clubes/Assinaturas','popcorn','#6b7280','EXPENSE','Estilo de Vida','ae70f4fa-5a25-4ebb-ae0a-cdecbc023055',0,1797545778);
INSERT INTO categories VALUES('e7ac1b11-4b70-4dca-accf-66d6420fbbe0','fb07832b-bc93-4001-bbd4-7cacf3120ada','Compras Pessoais','shopping-cart','#6b7280','EXPENSE','Estilo de Vida',NULL,0,1797545778);
INSERT INTO categories VALUES('1f1d6755-bf92-4b00-aa5d-0e6bd770fa8b','fb07832b-bc93-4001-bbd4-7cacf3120ada','Roupas','shirt','#6b7280','EXPENSE','Estilo de Vida','e7ac1b11-4b70-4dca-accf-66d6420fbbe0',0,1797545778);
INSERT INTO categories VALUES('d31aa0fe-5439-470e-a29d-ef73fca753ec','fb07832b-bc93-4001-bbd4-7cacf3120ada','Calçados','footprints','#6b7280','EXPENSE','Estilo de Vida','e7ac1b11-4b70-4dca-accf-66d6420fbbe0',0,1797545778);
INSERT INTO categories VALUES('7279f9f8-6902-491c-b956-8d600430e5e0','fb07832b-bc93-4001-bbd4-7cacf3120ada','Eletrônicos','laptop','#6b7280','EXPENSE','Estilo de Vida','e7ac1b11-4b70-4dca-accf-66d6420fbbe0',0,1797545778);
INSERT INTO categories VALUES('a656284c-685f-4d34-97b8-a15390bf3cb4','fb07832b-bc93-4001-bbd4-7cacf3120ada','Acessórios','shopping-bag','#6b7280','EXPENSE','Estilo de Vida','e7ac1b11-4b70-4dca-accf-66d6420fbbe0',0,1797545778);
INSERT INTO categories VALUES('e4b04a01-87b3-4b2d-81b2-59da61a68e6c','fb07832b-bc93-4001-bbd4-7cacf3120ada','Presentes','gift','#6b7280','EXPENSE','Estilo de Vida','e7ac1b11-4b70-4dca-accf-66d6420fbbe0',0,1797545778);
INSERT INTO categories VALUES('8ef80ad4-b151-4611-b068-b6a10a23fc24','fb07832b-bc93-4001-bbd4-7cacf3120ada','Cuidados pessoais','hand-heart','#6b7280','EXPENSE','Estilo de Vida','e7ac1b11-4b70-4dca-accf-66d6420fbbe0',0,1797545778);
INSERT INTO categories VALUES('802d2035-da61-423a-9480-4e4044a4fe18','fb07832b-bc93-4001-bbd4-7cacf3120ada','Perfumes/Cosméticos','scissors','#6b7280','EXPENSE','Estilo de Vida','e7ac1b11-4b70-4dca-accf-66d6420fbbe0',0,1797545778);
INSERT INTO categories VALUES('6e4d1840-981e-4597-8aff-8b62ec7c705d','fb07832b-bc93-4001-bbd4-7cacf3120ada','Casa e Decoração','house','#6b7280','EXPENSE','Estilo de Vida',NULL,0,1797545778);
INSERT INTO categories VALUES('56532051-900c-4b85-9955-5ceca66a2e25','fb07832b-bc93-4001-bbd4-7cacf3120ada','Móveis','house','#6b7280','EXPENSE','Estilo de Vida','6e4d1840-981e-4597-8aff-8b62ec7c705d',0,1797545778);
INSERT INTO categories VALUES('eb55a63b-ea47-4b5b-ba0d-a7496c86220f','fb07832b-bc93-4001-bbd4-7cacf3120ada','Decoração','house','#6b7280','EXPENSE','Estilo de Vida','6e4d1840-981e-4597-8aff-8b62ec7c705d',0,1797545778);
INSERT INTO categories VALUES('3bc50cda-4575-40c9-b357-309668b9678f','fb07832b-bc93-4001-bbd4-7cacf3120ada','Organização','shapes','#6b7280','EXPENSE','Estilo de Vida','6e4d1840-981e-4597-8aff-8b62ec7c705d',0,1797545778);
INSERT INTO categories VALUES('99b46386-9a1f-4957-b7f0-906fd2010288','fb07832b-bc93-4001-bbd4-7cacf3120ada','Utensílios não essenciais','utensils','#6b7280','EXPENSE','Estilo de Vida','6e4d1840-981e-4597-8aff-8b62ec7c705d',0,1797545778);
INSERT INTO categories VALUES('1eb2677d-24bd-4161-af50-deb66259e6f3','fb07832b-bc93-4001-bbd4-7cacf3120ada','Jardinagem','leaf','#6b7280','EXPENSE','Estilo de Vida','6e4d1840-981e-4597-8aff-8b62ec7c705d',0,1797545778);
INSERT INTO categories VALUES('f25426a6-d289-461d-a24b-f198689ccf05','fb07832b-bc93-4001-bbd4-7cacf3120ada','Automação residencial','house','#6b7280','EXPENSE','Estilo de Vida','6e4d1840-981e-4597-8aff-8b62ec7c705d',0,1797545778);
INSERT INTO categories VALUES('044c4bb9-ec72-4e8d-b3dd-9f139406b255','fb07832b-bc93-4001-bbd4-7cacf3120ada','Lazer Familiar','popcorn','#6b7280','EXPENSE','Estilo de Vida',NULL,0,1797545778);
INSERT INTO categories VALUES('cf73a642-79b3-4eaf-b80c-de92990740f0','fb07832b-bc93-4001-bbd4-7cacf3120ada','Passeios em família','footprints','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('f4d7a0f6-0ee5-4a57-ac5d-7db4643bc4b9','fb07832b-bc93-4001-bbd4-7cacf3120ada','Brinquedos','gamepad','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('4b6f31dc-3708-4a72-a986-0f04679ca4b9','fb07832b-bc93-4001-bbd4-7cacf3120ada','Presentes para família','gift','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('7a4c5b79-69fd-4712-8dbb-702cd3ce0297','fb07832b-bc93-4001-bbd4-7cacf3120ada','Banho e tosa pet','scissors','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('23ea77da-7e79-455a-abb8-beaa72d7b054','fb07832b-bc93-4001-bbd4-7cacf3120ada','Brinquedos pet','bone','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('cb1ddc3b-0e52-4dc6-b78c-7d1de22db234','fb07832b-bc93-4001-bbd4-7cacf3120ada','Petiscos pet','bone','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('a2d93c10-6394-4671-88dc-75c794b7539a','fb07832b-bc93-4001-bbd4-7cacf3120ada','Acessórios pet','bone','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('4cca204e-6807-4edb-8045-f75aeb351288','fb07832b-bc93-4001-bbd4-7cacf3120ada','Hotel/Creche pet','paw-print','#6b7280','EXPENSE','Estilo de Vida','044c4bb9-ec72-4e8d-b3dd-9f139406b255',0,1797545778);
INSERT INTO categories VALUES('03f40331-95a8-4ad1-9dcd-919f58050d36','fb07832b-bc93-4001-bbd4-7cacf3120ada','Esporte e Bem-estar','trophy','#6b7280','EXPENSE','Estilo de Vida',NULL,0,1797545778);
INSERT INTO categories VALUES('88ca6366-e35e-4ed8-b6c8-8f92b2848732','fb07832b-bc93-4001-bbd4-7cacf3120ada','Academia','dumbbell','#6b7280','EXPENSE','Estilo de Vida','03f40331-95a8-4ad1-9dcd-919f58050d36',0,1797545778);
INSERT INTO categories VALUES('7713d67a-c4d0-44fc-97d6-05be7e5e74de','fb07832b-bc93-4001-bbd4-7cacf3120ada','Personal trainer','dumbbell','#6b7280','EXPENSE','Estilo de Vida','03f40331-95a8-4ad1-9dcd-919f58050d36',0,1797545778);
INSERT INTO categories VALUES('8c3d6d51-afb7-45dc-afac-00f606f369cf','fb07832b-bc93-4001-bbd4-7cacf3120ada','Suplementos','dumbbell','#6b7280','EXPENSE','Estilo de Vida','03f40331-95a8-4ad1-9dcd-919f58050d36',0,1797545778);
INSERT INTO categories VALUES('2c30c9cd-2249-4bda-bf12-70e8dc4cf30b','fb07832b-bc93-4001-bbd4-7cacf3120ada','Esportes','trophy','#6b7280','EXPENSE','Estilo de Vida','03f40331-95a8-4ad1-9dcd-919f58050d36',0,1797545778);
INSERT INTO categories VALUES('303e0d03-3564-40fb-a6d5-f8637864cb77','fb07832b-bc93-4001-bbd4-7cacf3120ada','Massagem/Estética','hand-heart','#6b7280','EXPENSE','Estilo de Vida','03f40331-95a8-4ad1-9dcd-919f58050d36',0,1797545778);
INSERT INTO categories VALUES('be274824-36f4-4d3b-8d65-2019c48d43a2','fb07832b-bc93-4001-bbd4-7cacf3120ada','Doações e Apoio','hand-heart','#6b7280','EXPENSE','Estilo de Vida',NULL,0,1797545778);
INSERT INTO categories VALUES('cc02903f-1fff-4190-9a25-7a7bca9398a0','fb07832b-bc93-4001-bbd4-7cacf3120ada','Igreja','hand-heart','#6b7280','EXPENSE','Estilo de Vida','be274824-36f4-4d3b-8d65-2019c48d43a2',0,1797545778);
INSERT INTO categories VALUES('399c0b8b-994e-4953-bf8a-e1cc28bf2e85','fb07832b-bc93-4001-bbd4-7cacf3120ada','Caridade','hand-heart','#6b7280','EXPENSE','Estilo de Vida','be274824-36f4-4d3b-8d65-2019c48d43a2',0,1797545778);
INSERT INTO categories VALUES('8eb16eea-e152-4c15-ab01-6fcf2bd914a4','fb07832b-bc93-4001-bbd4-7cacf3120ada','Apoio familiar','hand-heart','#6b7280','EXPENSE','Estilo de Vida','be274824-36f4-4d3b-8d65-2019c48d43a2',0,1797545778);
INSERT INTO categories VALUES('2816c14d-2c16-495a-9e1e-4cfa403fcdfc','fb07832b-bc93-4001-bbd4-7cacf3120ada','Presentes especiais','gift','#6b7280','EXPENSE','Estilo de Vida','be274824-36f4-4d3b-8d65-2019c48d43a2',0,1797545778);
INSERT INTO categories VALUES('synth-cat-exp','fb07832b-bc93-4001-bbd4-7cacf3120ada','Despesa Sintetica','tag','#112233','EXPENSE','operacional',NULL,0,1770000000);
INSERT INTO categories VALUES('synth-cat-inc','fb07832b-bc93-4001-bbd4-7cacf3120ada','Receita Sintetica','tag','#223344','INCOME','operacional',NULL,0,1770000000);
CREATE TABLE IF NOT EXISTS "accounts" (
						id              TEXT PRIMARY KEY,
						workspace_id    TEXT NOT NULL,
						name            TEXT NOT NULL,
					type            TEXT NOT NULL CHECK (type IN ('CHECKING', 'SAVINGS', 'INVESTMENT', 'WALLET', 'CREDIT_CARD')),
					color           TEXT NOT NULL DEFAULT '#6B7280',
					icon            TEXT NOT NULL DEFAULT '',
					provider_slug   TEXT NOT NULL DEFAULT 'custom',
					initial_balance INTEGER NOT NULL DEFAULT 0,
						current_balance INTEGER NOT NULL DEFAULT 0,
						created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
						updated_at      INTEGER NOT NULL DEFAULT (unixepoch()), archived_at INTEGER NULL, sort_order INTEGER NOT NULL DEFAULT 0, balance_version INTEGER NOT NULL DEFAULT 0 CHECK (typeof(balance_version) = 'integer' AND balance_version >= 0), investment_valuation_source TEXT CHECK (investment_valuation_source IS NULL OR investment_valuation_source IN ('FINANCIAL','PATRIMONY')),
						FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
					);
INSERT INTO accounts VALUES('synth-acc-check','fb07832b-bc93-4001-bbd4-7cacf3120ada','Conta Sintetica','CHECKING','#6B7280','','custom',0,123456,1770000000,1770000000,NULL,0,0,NULL);
INSERT INTO accounts VALUES('synth-acc-sav','fb07832b-bc93-4001-bbd4-7cacf3120ada','Poupanca Sintetica','SAVINGS','#6B7280','','custom',10000,51000,1770000000,1770000000,NULL,0,0,NULL);
INSERT INTO accounts VALUES('synth-acc-card','fb07832b-bc93-4001-bbd4-7cacf3120ada','Cartao Sintetico','CREDIT_CARD','#6B7280','','custom',0,0,1770000000,1770000000,NULL,0,0,NULL);
INSERT INTO accounts VALUES('synth-acc-inv','fb07832b-bc93-4001-bbd4-7cacf3120ada','Investimento Sintetico A','INVESTMENT','#6B7280','','custom',250000,250000,1770000000,1770000000,NULL,0,0,NULL);
INSERT INTO accounts VALUES('synth-acc-inv-b','fb07832b-bc93-4001-bbd4-7cacf3120ada','Investimento Sintetico B','INVESTMENT','#6B7280','','custom',380000,380000,1770000000,1770000000,NULL,0,0,NULL);
INSERT INTO accounts VALUES('synth-acc-biz-check','synth-ws-biz','Conta Business','CHECKING','#6B7280','','custom',0,900000,1770000000,1770000000,NULL,0,0,NULL);
INSERT INTO accounts VALUES('synth-acc-biz-inv','synth-ws-biz','Investimento Business','INVESTMENT','#6B7280','','custom',100000,100000,1770000000,1770000000,NULL,0,0,NULL);
CREATE TABLE invoice_payments (
					id             TEXT PRIMARY KEY,
					workspace_id   TEXT NOT NULL,
					invoice_id     TEXT NOT NULL,
					account_id     TEXT NOT NULL,
					transaction_id TEXT,
					amount_cents   INTEGER NOT NULL CHECK(amount_cents > 0),
					paid_at        INTEGER NOT NULL,
					note           TEXT,
					source         TEXT NOT NULL DEFAULT 'manual',
					reversed_at    INTEGER,
					created_by     TEXT,
					created_at     INTEGER NOT NULL, paid_date_civil TEXT, reversed_by TEXT, reversal_reason TEXT, reversal_transaction_id TEXT REFERENCES transactions(id) ON DELETE RESTRICT, reversed_date_civil TEXT,
					FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
					FOREIGN KEY (invoice_id) REFERENCES invoices(id) ON DELETE CASCADE,
					FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE
				);
INSERT INTO invoice_payments VALUES('synth-invpay','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-invoice','synth-acc-check',NULL,30000,1773100000,'Pagamento sintetico','manual',NULL,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1773100000,'2026-03-10',NULL,NULL,NULL,NULL);
CREATE TABLE recurring_occurrence_blocks (
    workspace_id          TEXT    NOT NULL,
    series_id             TEXT    NOT NULL,
    recurring_rule_id     TEXT    NOT NULL,
    recurrence_sequence   INTEGER NOT NULL CHECK (recurrence_sequence > 0),
    occurrence_date_civil TEXT    NOT NULL,
    invoice_id            TEXT    NOT NULL,
    invoice_reference     TEXT    NOT NULL,
    invoice_status        TEXT    NOT NULL CHECK (invoice_status IN ('CLOSED', 'PAID')),
    reason                TEXT    NOT NULL CHECK (reason = 'frozen_invoice'),
    created_at            INTEGER NOT NULL,
    PRIMARY KEY (workspace_id, series_id, recurrence_sequence),
    UNIQUE (workspace_id, recurring_rule_id, recurrence_sequence)
);
CREATE TABLE transaction_refunds (
			id             TEXT PRIMARY KEY,
			workspace_id   TEXT    NOT NULL,
			transaction_id TEXT    NOT NULL,
			amount_cents   INTEGER NOT NULL CHECK (amount_cents > 0),
			description    TEXT    NOT NULL,
			created_by     TEXT    NOT NULL,
			created_at     INTEGER NOT NULL DEFAULT (unixepoch()),
			reversed_at    INTEGER,
			reversed_by    TEXT,
			FOREIGN KEY (workspace_id)   REFERENCES workspaces(id)   ON DELETE CASCADE,
			FOREIGN KEY (transaction_id) REFERENCES transactions(id) ON DELETE CASCADE,
			FOREIGN KEY (created_by)     REFERENCES users(id)        ON DELETE RESTRICT,
			FOREIGN KEY (reversed_by)    REFERENCES users(id)        ON DELETE RESTRICT,
			CHECK ((reversed_at IS NULL AND reversed_by IS NULL) OR (reversed_at IS NOT NULL AND reversed_by IS NOT NULL))
		);
CREATE TABLE invoice_refunds (
			id           TEXT PRIMARY KEY,
			workspace_id TEXT    NOT NULL,
			invoice_id   TEXT    NOT NULL,
			amount_cents INTEGER NOT NULL CHECK (amount_cents > 0),
			description  TEXT    NOT NULL,
			created_by   TEXT    NOT NULL,
			created_at   INTEGER NOT NULL DEFAULT (unixepoch()),
			reversed_at  INTEGER,
			reversed_by  TEXT,
			FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
			FOREIGN KEY (invoice_id)   REFERENCES invoices(id)   ON DELETE CASCADE,
			FOREIGN KEY (created_by)   REFERENCES users(id)      ON DELETE RESTRICT,
			FOREIGN KEY (reversed_by)  REFERENCES users(id)      ON DELETE RESTRICT,
			CHECK ((reversed_at IS NULL AND reversed_by IS NULL) OR (reversed_at IS NOT NULL AND reversed_by IS NOT NULL))
		);
CREATE TABLE account_balance_adjustments (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
			account_id TEXT NOT NULL,
			created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
			created_at INTEGER NOT NULL,
			expected_version INTEGER NOT NULL CHECK (typeof(expected_version) = 'integer' AND expected_version >= 0),
			before_balance INTEGER NOT NULL CHECK (typeof(before_balance) = 'integer'),
			after_balance INTEGER NOT NULL CHECK (typeof(after_balance) = 'integer'),
			delta_cents INTEGER NOT NULL CHECK (typeof(delta_cents) = 'integer' AND delta_cents != 0),
			reason TEXT NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500),
			UNIQUE (workspace_id, account_id, expected_version),
			FOREIGN KEY (account_id, workspace_id) REFERENCES accounts(id, workspace_id) ON DELETE CASCADE,
			CHECK (typeof(after_balance - before_balance) = 'integer' AND delta_cents = after_balance - before_balance)
		);
CREATE TABLE investments (
		id              TEXT    PRIMARY KEY,
		workspace_id    TEXT    NOT NULL,
		account_id      TEXT    NOT NULL,
		name            TEXT    NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 120),
		institution     TEXT    NOT NULL DEFAULT '',
		kind            TEXT    NOT NULL CHECK (typeof(kind) = 'text' AND length(trim(kind)) BETWEEN 1 AND 40),
		principal_cents INTEGER NOT NULL CHECK (typeof(principal_cents) = 'integer' AND principal_cents > 0),
		tax_regime      TEXT    NOT NULL CHECK (tax_regime IN ('IR_REGRESSIVO', 'ISENTO_PF', 'MANUAL')),
		applied_date    TEXT    NOT NULL CHECK ((
		length(applied_date) = 10 AND
		substr(applied_date, 5, 1) = '-' AND
		substr(applied_date, 8, 1) = '-' AND
		substr(applied_date, 1, 4) NOT GLOB '*[^0-9]*' AND
		substr(applied_date, 6, 2) NOT GLOB '*[^0-9]*' AND
		substr(applied_date, 9, 2) NOT GLOB '*[^0-9]*' AND
		CAST(substr(applied_date, 6, 2) AS INTEGER) BETWEEN 1 AND 12 AND
		CAST(substr(applied_date, 9, 2) AS INTEGER) BETWEEN 1 AND 31
	)),
		maturity_date   TEXT    NULL CHECK (maturity_date IS NULL OR ((
		length(maturity_date) = 10 AND
		substr(maturity_date, 5, 1) = '-' AND
		substr(maturity_date, 8, 1) = '-' AND
		substr(maturity_date, 1, 4) NOT GLOB '*[^0-9]*' AND
		substr(maturity_date, 6, 2) NOT GLOB '*[^0-9]*' AND
		substr(maturity_date, 9, 2) NOT GLOB '*[^0-9]*' AND
		CAST(substr(maturity_date, 6, 2) AS INTEGER) BETWEEN 1 AND 12 AND
		CAST(substr(maturity_date, 9, 2) AS INTEGER) BETWEEN 1 AND 31
	))),
		yield_note      TEXT    NOT NULL DEFAULT '',
		status          TEXT    NOT NULL DEFAULT 'ATIVA' CHECK (status IN ('ATIVA', 'RESGATADA')),
		redeemed_date   TEXT    NULL CHECK (redeemed_date IS NULL OR ((
		length(redeemed_date) = 10 AND
		substr(redeemed_date, 5, 1) = '-' AND
		substr(redeemed_date, 8, 1) = '-' AND
		substr(redeemed_date, 1, 4) NOT GLOB '*[^0-9]*' AND
		substr(redeemed_date, 6, 2) NOT GLOB '*[^0-9]*' AND
		substr(redeemed_date, 9, 2) NOT GLOB '*[^0-9]*' AND
		CAST(substr(redeemed_date, 6, 2) AS INTEGER) BETWEEN 1 AND 12 AND
		CAST(substr(redeemed_date, 9, 2) AS INTEGER) BETWEEN 1 AND 31
	))),
		redeemed_by     TEXT    NULL,
		archived_at     INTEGER NULL,
		created_by      TEXT    NOT NULL,
		created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
		updated_at      INTEGER NOT NULL DEFAULT (unixepoch()),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (account_id)   REFERENCES accounts(id)   ON DELETE RESTRICT,
		FOREIGN KEY (created_by)   REFERENCES users(id)      ON DELETE RESTRICT,
		FOREIGN KEY (redeemed_by)  REFERENCES users(id)      ON DELETE RESTRICT,
		CHECK (
			(status = 'ATIVA'     AND redeemed_date IS NULL     AND redeemed_by IS NULL)
			OR
			(status = 'RESGATADA' AND redeemed_date IS NOT NULL AND redeemed_by IS NOT NULL)
		),
		CHECK (archived_at IS NULL OR status = 'RESGATADA')
	);
INSERT INTO investments VALUES('synth-cdb','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-acc-inv','CDB Sintetico','Banco A','CDB',100000,'IR_REGRESSIVO','2026-01-10',NULL,'','ATIVA',NULL,NULL,NULL,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000,1770000000);
INSERT INTO investments VALUES('synth-tesouro','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-acc-inv-b','Tesouro Sintetico','Banco B','Tesouro',200000,'IR_REGRESSIVO','2026-02-10',NULL,'','ATIVA',NULL,NULL,NULL,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000,1770000000);
INSERT INTO investments VALUES('synth-withdraw','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-acc-inv-b','CDB Resgate Sintetico','Banco B','CDB',80000,'IR_REGRESSIVO','2026-04-01',NULL,'','ATIVA',NULL,NULL,NULL,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000,1770000000);
INSERT INTO investments VALUES('synth-biz-inv','synth-ws-biz','synth-acc-biz-inv','LCI Business','Banco C','LCI',90000,'ISENTO_PF','2026-01-05',NULL,'','ATIVA',NULL,NULL,NULL,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000,1770000000);
CREATE TABLE investment_valuations (
		id             TEXT    PRIMARY KEY,
		workspace_id   TEXT    NOT NULL,
		investment_id  TEXT    NOT NULL,
		valuation_date TEXT    NOT NULL CHECK ((
		length(valuation_date) = 10 AND
		substr(valuation_date, 5, 1) = '-' AND
		substr(valuation_date, 8, 1) = '-' AND
		substr(valuation_date, 1, 4) NOT GLOB '*[^0-9]*' AND
		substr(valuation_date, 6, 2) NOT GLOB '*[^0-9]*' AND
		substr(valuation_date, 9, 2) NOT GLOB '*[^0-9]*' AND
		CAST(substr(valuation_date, 6, 2) AS INTEGER) BETWEEN 1 AND 12 AND
		CAST(substr(valuation_date, 9, 2) AS INTEGER) BETWEEN 1 AND 31
	)),
		amount_cents   INTEGER NOT NULL CHECK (typeof(amount_cents) = 'integer' AND amount_cents >= 0),
		created_by     TEXT    NOT NULL,
		created_at     INTEGER NOT NULL DEFAULT (unixepoch()),
		updated_by     TEXT    NULL,
		updated_at     INTEGER NULL,
		UNIQUE (workspace_id, investment_id, valuation_date),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (investment_id, workspace_id) REFERENCES investments(id, workspace_id) ON DELETE CASCADE,
		FOREIGN KEY (created_by)   REFERENCES users(id) ON DELETE RESTRICT,
		FOREIGN KEY (updated_by)   REFERENCES users(id) ON DELETE RESTRICT,
		CHECK (
			(updated_by IS NULL     AND updated_at IS NULL)
			OR
			(updated_by IS NOT NULL AND updated_at IS NOT NULL)
		)
	);
INSERT INTO investment_valuations VALUES('synth-cdb-val','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-cdb','2026-02-01',108400,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000200,NULL,NULL);
INSERT INTO investment_valuations VALUES('synth-tesouro-val','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-tesouro','2026-02-20',205000,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000200,NULL,NULL);
INSERT INTO investment_valuations VALUES('synth-withdraw-val','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-withdraw','2026-04-10',85000,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000200,NULL,NULL);
INSERT INTO investment_valuations VALUES('synth-biz-val','synth-ws-biz','synth-biz-inv','2026-02-01',91000,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000200,NULL,NULL);
CREATE TABLE investment_purchases (
		id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		investment_id TEXT NOT NULL,
		purchase_date TEXT NOT NULL CHECK ((
		length(purchase_date) = 10 AND
		substr(purchase_date, 5, 1) = '-' AND
		substr(purchase_date, 8, 1) = '-' AND
		substr(purchase_date, 1, 4) NOT GLOB '*[^0-9]*' AND
		substr(purchase_date, 6, 2) NOT GLOB '*[^0-9]*' AND
		substr(purchase_date, 9, 2) NOT GLOB '*[^0-9]*' AND
		CAST(substr(purchase_date, 6, 2) AS INTEGER) BETWEEN 1 AND 12 AND
		CAST(substr(purchase_date, 9, 2) AS INTEGER) BETWEEN 1 AND 31
	)),
		principal_cents INTEGER NOT NULL CHECK (typeof(principal_cents) = 'integer' AND principal_cents > 0),
		note_reference TEXT NOT NULL DEFAULT '' CHECK (length(note_reference) <= 120),
		kind TEXT,
		institution TEXT,
		maturity_date TEXT CHECK (maturity_date IS NULL OR ((
		length(maturity_date) = 10 AND
		substr(maturity_date, 5, 1) = '-' AND
		substr(maturity_date, 8, 1) = '-' AND
		substr(maturity_date, 1, 4) NOT GLOB '*[^0-9]*' AND
		substr(maturity_date, 6, 2) NOT GLOB '*[^0-9]*' AND
		substr(maturity_date, 9, 2) NOT GLOB '*[^0-9]*' AND
		CAST(substr(maturity_date, 6, 2) AS INTEGER) BETWEEN 1 AND 12 AND
		CAST(substr(maturity_date, 9, 2) AS INTEGER) BETWEEN 1 AND 31
	))),
		tax_regime TEXT CHECK (tax_regime IN ('IR_REGRESSIVO', 'ISENTO_PF', 'MANUAL')),
		conditions_note TEXT,
		conditions_source TEXT NOT NULL CHECK (conditions_source IN ('LEGACY_UNKNOWN', 'RECORDED')),
		is_initial INTEGER NOT NULL CHECK (is_initial IN (0, 1)),
		created_by TEXT NOT NULL,
		created_at INTEGER NOT NULL DEFAULT (unixepoch()),
		PRIMARY KEY (workspace_id, id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (investment_id, workspace_id) REFERENCES investments(id, workspace_id) ON DELETE CASCADE,
		FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE RESTRICT,
		CHECK (maturity_date IS NULL OR maturity_date >= purchase_date),
		CHECK ((conditions_source = 'LEGACY_UNKNOWN' AND is_initial = 1 AND kind IS NULL AND institution IS NULL AND maturity_date IS NULL AND tax_regime IS NULL AND conditions_note IS NULL)
			OR (conditions_source = 'RECORDED' AND kind IS NOT NULL AND length(trim(kind)) BETWEEN 1 AND 40 AND institution IS NOT NULL AND tax_regime IS NOT NULL AND conditions_note IS NOT NULL))
	);
INSERT INTO investment_purchases VALUES('initial:synth-cdb','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-cdb','2026-01-10',100000,'','CDB','Banco A',NULL,'IR_REGRESSIVO','','RECORDED',1,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000);
INSERT INTO investment_purchases VALUES('synth-cdb-extra','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-cdb','2026-03-01',15000,'','CDB','Banco A',NULL,'IR_REGRESSIVO','','RECORDED',0,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000100);
INSERT INTO investment_purchases VALUES('initial:synth-tesouro','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-tesouro','2026-02-10',200000,'','Tesouro','Banco B',NULL,'IR_REGRESSIVO','','RECORDED',1,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000);
INSERT INTO investment_purchases VALUES('initial:synth-withdraw','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-withdraw','2026-04-01',80000,'','CDB','Banco B',NULL,'IR_REGRESSIVO','','RECORDED',1,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000);
INSERT INTO investment_purchases VALUES('initial:synth-biz-inv','synth-ws-biz','synth-biz-inv','2026-01-05',90000,'','LCI','Banco C',NULL,'ISENTO_PF','','RECORDED',1,'0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000000);
CREATE TABLE investment_withdrawals (
  id TEXT NOT NULL,
  workspace_id TEXT NOT NULL,
  investment_id TEXT NOT NULL,
  -- Explicit Gregorian calendar arithmetic avoids SQLite date normalization.
  withdrawal_date TEXT NOT NULL CHECK(COALESCE(
   typeof(withdrawal_date) = 'text' AND
   length(CAST(withdrawal_date AS BLOB)) = 10 AND
   withdrawal_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
   CAST(substr(withdrawal_date, 1, 4) AS INTEGER) BETWEEN 1 AND 9999 AND
   CAST(substr(withdrawal_date, 6, 2) AS INTEGER) BETWEEN 1 AND 12 AND
   CAST(substr(withdrawal_date, 9, 2) AS INTEGER) BETWEEN 1 AND
    CASE CAST(substr(withdrawal_date, 6, 2) AS INTEGER)
     WHEN 2 THEN 28 + (CAST(substr(withdrawal_date, 1, 4) AS INTEGER) % 4 = 0 AND
      (CAST(substr(withdrawal_date, 1, 4) AS INTEGER) % 100 != 0 OR
       CAST(substr(withdrawal_date, 1, 4) AS INTEGER) % 400 = 0))
     WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30
     ELSE 31
    END,
   0) = 1),
  received_cents INTEGER NOT NULL CHECK(typeof(received_cents) = 'integer' AND received_cents >= 0),
  mode TEXT NOT NULL CHECK(mode IN ('PARTIAL','TOTAL')),
  created_by TEXT NOT NULL,
  request_id TEXT NOT NULL CHECK(length(request_id) = 36),
  note TEXT NOT NULL DEFAULT '' CHECK(length(note) <= 2000),
  created_at INTEGER NOT NULL DEFAULT(unixepoch()),
  PRIMARY KEY(workspace_id, investment_id, id),
  UNIQUE(workspace_id, investment_id, created_by, request_id),
  FOREIGN KEY(investment_id, workspace_id) REFERENCES investments(id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE RESTRICT,
  CHECK(mode = 'TOTAL' OR received_cents > 0)
 );
INSERT INTO investment_withdrawals VALUES('synth-withdrawal','fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-withdraw','2026-05-01',20000,'PARTIAL','0c2df6ff-9423-4a6f-ac53-6167ed975cd9','11111111-1111-4111-8111-111111111111','',1770000300);
CREATE TABLE investment_withdrawal_allocations (
  workspace_id TEXT NOT NULL,
  investment_id TEXT NOT NULL,
  withdrawal_id TEXT NOT NULL,
  purchase_id TEXT NOT NULL,
  received_cents INTEGER NOT NULL CHECK(typeof(received_cents) = 'integer' AND received_cents >= 0),
  principal_cents INTEGER CHECK(principal_cents IS NULL OR (typeof(principal_cents) = 'integer' AND principal_cents >= 0)),
  closes_purchase INTEGER NOT NULL CHECK(closes_purchase IN (0,1)),
  PRIMARY KEY(workspace_id, investment_id, withdrawal_id, purchase_id),
  FOREIGN KEY(workspace_id, investment_id, withdrawal_id) REFERENCES investment_withdrawals(workspace_id, investment_id, id) ON DELETE CASCADE,
  FOREIGN KEY(workspace_id, investment_id, purchase_id) REFERENCES investment_purchases(workspace_id, investment_id, id) ON DELETE RESTRICT,
  CHECK(closes_purchase = 1 OR received_cents > 0)
 );
INSERT INTO investment_withdrawal_allocations VALUES('fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-withdraw','synth-withdrawal','initial:synth-withdraw',20000,20000,0);
CREATE TABLE investment_reference_revisions (
		 workspace_id TEXT NOT NULL,
		 investment_id TEXT NOT NULL,
		 account_id TEXT NOT NULL,
		 id TEXT NOT NULL,
		 reference_id TEXT NOT NULL,
		 previous_revision_id TEXT,
		 version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
		 expected_version INTEGER NOT NULL CHECK(typeof(expected_version)='integer' AND expected_version>=0 AND expected_version=version-1),
		 position_id TEXT NOT NULL,
		 position_version INTEGER NOT NULL CHECK(typeof(position_version)='integer' AND position_version>0),
		 economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
		 represented_cents INTEGER CHECK(represented_cents IS NULL OR (typeof(represented_cents)='integer' AND represented_cents>=0)),
		 confirmed INTEGER NOT NULL CHECK(confirmed IN (0,1)),
		 day_closed INTEGER NOT NULL CHECK(day_closed IN (0,1)),
		 confirmed_at INTEGER,
		 created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
		 created_at INTEGER NOT NULL CHECK(typeof(created_at)='integer' AND created_at>0),
		 request_id TEXT NOT NULL CHECK(length(request_id)=36),
		 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
		 origin TEXT NOT NULL DEFAULT 'MANUAL_REFERENCE' CHECK(origin='MANUAL_REFERENCE'),
		 integration_state TEXT NOT NULL DEFAULT 'PREPARED' CHECK(integration_state='PREPARED'),
		 snapshot_json TEXT NOT NULL CHECK(json_valid(snapshot_json)),
		 coverage_token TEXT NOT NULL CHECK(length(coverage_token)=64),
		 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)),
		 PRIMARY KEY(workspace_id,investment_id,id),
		 UNIQUE(workspace_id,investment_id,version),
		 UNIQUE(workspace_id,investment_id,request_id),
		 UNIQUE(workspace_id,investment_id,id,version),
		 UNIQUE(workspace_id,investment_id,position_id,position_version),
		 FOREIGN KEY(investment_id,workspace_id) REFERENCES investments(id,workspace_id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,account_id) REFERENCES investments(workspace_id,id,account_id) ON DELETE RESTRICT,
		 FOREIGN KEY(account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,position_id) REFERENCES investment_valuations(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,reference_id) REFERENCES investment_reference_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,previous_revision_id,expected_version) REFERENCES investment_reference_revisions(workspace_id,investment_id,id,version) ON DELETE RESTRICT,
		 CHECK((version=1 AND previous_revision_id IS NULL AND reference_id=id) OR (version>1 AND previous_revision_id IS NOT NULL)),
		 CHECK((confirmed=0 AND confirmed_at IS NULL) OR (confirmed=1 AND represented_cents IS NOT NULL AND confirmed_at IS NOT NULL AND confirmed_at=created_at AND typeof(confirmed_at)='integer'))
		);
CREATE TABLE investment_reference_coverage (
		 workspace_id TEXT NOT NULL,
		 investment_id TEXT NOT NULL,
		 revision_id TEXT NOT NULL,
		 operation_id TEXT NOT NULL,
		 kind TEXT NOT NULL CHECK(kind IN ('PURCHASE','WITHDRAWAL')),
		 purchase_id TEXT,
		 withdrawal_id TEXT,
		 PRIMARY KEY(workspace_id,investment_id,revision_id,kind,operation_id),
		 FOREIGN KEY(workspace_id,investment_id,revision_id) REFERENCES investment_reference_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,purchase_id) REFERENCES investment_purchases(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,withdrawal_id) REFERENCES investment_withdrawals(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 CHECK((kind='PURCHASE' AND purchase_id IS NOT NULL AND purchase_id=operation_id AND withdrawal_id IS NULL) OR
		       (kind='WITHDRAWAL' AND withdrawal_id IS NOT NULL AND withdrawal_id=operation_id AND purchase_id IS NULL))
		);
CREATE TABLE investment_financial_revisions (
		 workspace_id TEXT NOT NULL, investment_id TEXT NOT NULL, account_id TEXT NOT NULL,
		 id TEXT NOT NULL, reference_revision_id TEXT NOT NULL, previous_id TEXT,
		 version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
		 request_id TEXT NOT NULL CHECK(length(request_id)=36),
		 created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
		 created_at INTEGER NOT NULL CHECK(typeof(created_at)='integer' AND created_at>0),
		 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)),
		 result_json TEXT NOT NULL CHECK(json_valid(result_json)),
		 chain_json TEXT NOT NULL CHECK(json_valid(chain_json)),
		 PRIMARY KEY(workspace_id,investment_id,id),
		 UNIQUE(workspace_id,investment_id,version), UNIQUE(workspace_id,investment_id,request_id),
		 UNIQUE(workspace_id,investment_id,account_id,id),
		 FOREIGN KEY(workspace_id,investment_id,account_id) REFERENCES investments(workspace_id,id,account_id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,reference_revision_id) REFERENCES investment_reference_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,previous_id) REFERENCES investment_financial_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 CHECK((version=1 AND previous_id IS NULL) OR (version>1 AND previous_id IS NOT NULL))
		);
CREATE TABLE investment_financial_adjustments (
		 workspace_id TEXT NOT NULL, investment_id TEXT NOT NULL, account_id TEXT NOT NULL,
		 revision_id TEXT NOT NULL, adjustment_id TEXT NOT NULL, position_id TEXT NOT NULL,
		 reverses_id TEXT, economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
		 economic_at INTEGER NOT NULL CHECK(typeof(economic_at)='integer' AND economic_at=unixepoch(economic_date||' 23:59:59')),
		 PRIMARY KEY(workspace_id,account_id,adjustment_id), UNIQUE(adjustment_id), UNIQUE(workspace_id,reverses_id),
		 UNIQUE(workspace_id,investment_id,account_id,adjustment_id),
		 FOREIGN KEY(workspace_id,investment_id,account_id,revision_id) REFERENCES investment_financial_revisions(workspace_id,investment_id,account_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,account_id,adjustment_id) REFERENCES account_balance_adjustments(workspace_id,account_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,account_id,reverses_id) REFERENCES investment_financial_adjustments(workspace_id,investment_id,account_id,adjustment_id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,position_id) REFERENCES investment_valuations(workspace_id,investment_id,id) ON DELETE RESTRICT
		);
CREATE TABLE investment_purchase_funding (
		 workspace_id TEXT NOT NULL, investment_id TEXT NOT NULL, purchase_id TEXT NOT NULL,
		 transaction_id TEXT NOT NULL, revision_id TEXT NOT NULL,
		 amount_cents INTEGER NOT NULL CHECK(typeof(amount_cents)='integer' AND amount_cents>0), snapshot_json TEXT NOT NULL CHECK(json_valid(snapshot_json)),
		 PRIMARY KEY(workspace_id,investment_id,purchase_id,transaction_id),
		 FOREIGN KEY(workspace_id,transaction_id) REFERENCES transactions(workspace_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,purchase_id) REFERENCES investment_purchases(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,revision_id) REFERENCES investment_financial_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT
		);
CREATE TABLE investment_settlement_revisions (
		 workspace_id TEXT NOT NULL, investment_id TEXT NOT NULL, withdrawal_id TEXT NOT NULL,
		 id TEXT NOT NULL, previous_id TEXT, version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
		 account_id TEXT NOT NULL, destination_account_id TEXT NOT NULL,
		 economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
		 gross_cents INTEGER CHECK(gross_cents IS NULL OR (typeof(gross_cents)='integer' AND gross_cents>=0)),
		 ir_cents INTEGER CHECK(ir_cents IS NULL OR (typeof(ir_cents)='integer' AND ir_cents>=0)),
		 iof_cents INTEGER CHECK(iof_cents IS NULL OR (typeof(iof_cents)='integer' AND iof_cents>=0)),
		 fees_cents INTEGER CHECK(fees_cents IS NULL OR (typeof(fees_cents)='integer' AND fees_cents>=0)),
		 net_cents INTEGER NOT NULL CHECK(typeof(net_cents)='integer' AND net_cents>=0),
		 principal_cents INTEGER CHECK(principal_cents IS NULL OR (typeof(principal_cents)='integer' AND principal_cents>=0)),
		 result_cents INTEGER CHECK(result_cents IS NULL OR typeof(result_cents)='integer'),
		 patrimony_cents INTEGER CHECK(patrimony_cents IS NULL OR (typeof(patrimony_cents)='integer' AND patrimony_cents>=0)),
		 patrimony_evidence TEXT NOT NULL, receipt_evidence TEXT NOT NULL,
		 state TEXT NOT NULL CHECK(state IN ('PENDENTE','REGISTRADA','CONCILIADA')),
		 effects_state TEXT NOT NULL DEFAULT 'NOT_ACTIVATED' CHECK(effects_state='NOT_ACTIVATED'),
		 reference_revision_id TEXT, financial_revision_id TEXT,
		 request_id TEXT NOT NULL CHECK(length(request_id)=36),
		 created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
		 created_at INTEGER NOT NULL CHECK(typeof(created_at)='integer' AND created_at>0),
		 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
		 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)),
		 result_json TEXT NOT NULL CHECK(json_valid(result_json)),
		 withdrawal_json TEXT NOT NULL CHECK(json_valid(withdrawal_json)),
		 PRIMARY KEY(workspace_id,investment_id,withdrawal_id,id),
		 UNIQUE(workspace_id,investment_id,withdrawal_id,version), UNIQUE(workspace_id,request_id),
		 FOREIGN KEY(workspace_id,investment_id,withdrawal_id) REFERENCES investment_withdrawals(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,account_id) REFERENCES investments(workspace_id,id,account_id) ON DELETE RESTRICT,
		 FOREIGN KEY(destination_account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,withdrawal_id,previous_id) REFERENCES investment_settlement_revisions(workspace_id,investment_id,withdrawal_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,reference_revision_id) REFERENCES investment_reference_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,investment_id,financial_revision_id) REFERENCES investment_financial_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT,
		 CHECK((version=1 AND previous_id IS NULL) OR (version>1 AND previous_id IS NOT NULL)),
		 CHECK((principal_cents IS NULL AND result_cents IS NULL) OR (principal_cents IS NOT NULL AND result_cents IS NOT NULL AND result_cents=net_cents-principal_cents)),
		 CHECK(patrimony_cents IS NULL OR length(trim(patrimony_evidence))>0),
		 CHECK(state='PENDENTE' OR (gross_cents IS NOT NULL AND ir_cents IS NOT NULL AND iof_cents IS NOT NULL AND fees_cents IS NOT NULL AND patrimony_cents IS NOT NULL)),
		 CHECK(state!='CONCILIADA' OR length(trim(receipt_evidence))>0),
		 CHECK(gross_cents IS NULL OR ir_cents IS NULL OR iof_cents IS NULL OR fees_cents IS NULL OR
		  (ir_cents<=gross_cents AND iof_cents<=gross_cents-ir_cents AND fees_cents<=gross_cents-ir_cents-iof_cents AND net_cents=gross_cents-ir_cents-iof_cents-fees_cents))
		);
CREATE TABLE investment_settlement_receipts (
		 workspace_id TEXT NOT NULL, investment_id TEXT NOT NULL, withdrawal_id TEXT NOT NULL, revision_id TEXT NOT NULL,
		 transaction_id TEXT NOT NULL, source_account_id TEXT, destination_account_id TEXT NOT NULL,
		 amount_cents INTEGER NOT NULL CHECK(typeof(amount_cents)='integer' AND amount_cents>0),
		 evidence TEXT NOT NULL CHECK(length(trim(evidence)) BETWEEN 1 AND 2000),
		 snapshot_json TEXT NOT NULL CHECK(json_valid(snapshot_json)),
		 PRIMARY KEY(workspace_id,investment_id,withdrawal_id,transaction_id),
		 FOREIGN KEY(workspace_id,investment_id,withdrawal_id,revision_id) REFERENCES investment_settlement_revisions(workspace_id,investment_id,withdrawal_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(workspace_id,transaction_id) REFERENCES transactions(workspace_id,id) ON DELETE RESTRICT,
		 FOREIGN KEY(source_account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT,
		 FOREIGN KEY(destination_account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT
		);
CREATE TABLE investment_settlement_applications (
 workspace_id TEXT NOT NULL, investment_id TEXT NOT NULL, withdrawal_id TEXT NOT NULL,
 id TEXT NOT NULL, settlement_revision_id TEXT NOT NULL, account_id TEXT NOT NULL,
 destination_account_id TEXT NOT NULL, reference_revision_id TEXT NOT NULL, financial_revision_id TEXT NOT NULL,
 settlement_version INTEGER NOT NULL CHECK(typeof(settlement_version)='integer' AND settlement_version>0),
 financial_version INTEGER NOT NULL CHECK(typeof(financial_version)='integer' AND financial_version>0),
 net_cents INTEGER NOT NULL CHECK(typeof(net_cents)='integer' AND net_cents>=0),
 patrimony_cents INTEGER NOT NULL CHECK(typeof(patrimony_cents)='integer' AND patrimony_cents>=0),
 prior_effect_cents INTEGER NOT NULL CHECK(typeof(prior_effect_cents)='integer'),
 residual_cents INTEGER NOT NULL CHECK(typeof(residual_cents)='integer'),
 adjustment_id TEXT,
 economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 economic_at INTEGER NOT NULL CHECK(typeof(economic_at)='integer' AND economic_at=unixepoch(economic_date||' 23:59:59')),
 coverage_date TEXT NOT NULL CHECK(COALESCE(typeof(coverage_date)='text' AND length(CAST(coverage_date AS BLOB))=10 AND
	 coverage_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(coverage_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(coverage_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(coverage_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(coverage_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(coverage_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(coverage_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(coverage_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 created_at INTEGER NOT NULL CHECK(typeof(created_at)='integer' AND created_at>0),
 created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 expected_balance_version INTEGER NOT NULL CHECK(typeof(expected_balance_version)='integer' AND expected_balance_version>=0),
 expected_destination_version INTEGER NOT NULL CHECK(typeof(expected_destination_version)='integer' AND expected_destination_version>=0),
 state TEXT NOT NULL CHECK(state='FINANCIAL_APPLIED_CLASSIFICATION_PENDING'),
 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)),
 result_json TEXT NOT NULL CHECK(json_valid(result_json)),
 proof_json TEXT NOT NULL CHECK(json_valid(proof_json)),
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,request_id),
 UNIQUE(workspace_id,investment_id,withdrawal_id),
 UNIQUE(workspace_id,investment_id,withdrawal_id,settlement_revision_id),
 UNIQUE(adjustment_id),
 FOREIGN KEY(workspace_id,investment_id,withdrawal_id,settlement_revision_id) REFERENCES investment_settlement_revisions(workspace_id,investment_id,withdrawal_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,account_id,financial_revision_id) REFERENCES investment_financial_revisions(workspace_id,investment_id,account_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,reference_revision_id) REFERENCES investment_reference_revisions(workspace_id,investment_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,account_id,adjustment_id) REFERENCES account_balance_adjustments(workspace_id,account_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(destination_account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT,
 CHECK((residual_cents=0 AND adjustment_id IS NULL) OR (residual_cents!=0 AND adjustment_id IS NOT NULL))
 );
CREATE TABLE investment_settlement_prior_effects (
 workspace_id TEXT NOT NULL, application_id TEXT NOT NULL, account_id TEXT NOT NULL,
 adjustment_id TEXT, transaction_id TEXT,
 delta_cents INTEGER NOT NULL CHECK(typeof(delta_cents)='integer' AND delta_cents!=0),
 evidence TEXT NOT NULL CHECK(length(trim(evidence)) BETWEEN 1 AND 2000),
 snapshot_json TEXT NOT NULL CHECK(json_valid(snapshot_json)),
 CHECK((adjustment_id IS NULL)!=(transaction_id IS NULL)),
 UNIQUE(workspace_id,adjustment_id), UNIQUE(workspace_id,transaction_id),
 FOREIGN KEY(workspace_id,application_id) REFERENCES investment_settlement_applications(workspace_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,account_id,adjustment_id) REFERENCES account_balance_adjustments(workspace_id,account_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,transaction_id) REFERENCES transactions(workspace_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT
 );
CREATE TABLE investment_result_classifications (
 workspace_id TEXT NOT NULL, id TEXT NOT NULL, investment_id TEXT NOT NULL, withdrawal_id TEXT NOT NULL,
 settlement_revision_id TEXT NOT NULL, application_id TEXT NOT NULL,
 settlement_version INTEGER NOT NULL CHECK(typeof(settlement_version)='integer' AND settlement_version>0),
 version INTEGER NOT NULL CHECK(version=1),
 transaction_id TEXT, category_id TEXT,
 principal_cents INTEGER CHECK(principal_cents IS NULL OR (typeof(principal_cents)='integer' AND principal_cents>=0)),
 result_cents INTEGER CHECK(result_cents IS NULL OR typeof(result_cents)='integer'),
 nature TEXT NOT NULL CHECK(nature IN ('REALIZED_GAIN','REALIZED_LOSS','ZERO','UNKNOWN')),
 state TEXT NOT NULL CHECK(state IN ('COMPLETED','UNAVAILABLE')),
 economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 economic_at INTEGER NOT NULL CHECK(typeof(economic_at)='integer' AND economic_at=unixepoch(economic_date||' 12:00:00')),
 created_at INTEGER NOT NULL CHECK(typeof(created_at)='integer' AND created_at>0),
 created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)), result_json TEXT NOT NULL CHECK(json_valid(result_json)),
 PRIMARY KEY(workspace_id,id), UNIQUE(workspace_id,request_id),
 UNIQUE(workspace_id,investment_id,withdrawal_id), UNIQUE(workspace_id,settlement_revision_id),
 UNIQUE(workspace_id,application_id), UNIQUE(workspace_id,transaction_id),
 FOREIGN KEY(workspace_id,investment_id,withdrawal_id,settlement_revision_id) REFERENCES investment_settlement_revisions(workspace_id,investment_id,withdrawal_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,application_id) REFERENCES investment_settlement_applications(workspace_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,transaction_id) REFERENCES transactions(workspace_id,id) ON DELETE RESTRICT DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(category_id,workspace_id) REFERENCES categories(id,workspace_id) ON DELETE RESTRICT,
 CHECK((nature='UNKNOWN' AND state='UNAVAILABLE' AND principal_cents IS NULL AND result_cents IS NULL AND transaction_id IS NULL AND category_id IS NULL)
 OR (state='COMPLETED' AND principal_cents IS NOT NULL AND result_cents IS NOT NULL AND
 ((nature='ZERO' AND result_cents=0 AND transaction_id IS NULL AND category_id IS NULL)
 OR (nature='REALIZED_GAIN' AND result_cents>0 AND transaction_id IS NOT NULL AND category_id IS NOT NULL)
 OR (nature='REALIZED_LOSS' AND result_cents<0 AND result_cents>=-9223372036854775807 AND transaction_id IS NOT NULL AND category_id IS NOT NULL))))
 );
CREATE TABLE investment_adoption_confirmations (
 workspace_id TEXT NOT NULL, account_id TEXT NOT NULL, id TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
 previous_id TEXT, previous_version INTEGER NOT NULL CHECK(previous_version=version-1),
 cut_date TEXT NOT NULL CHECK(COALESCE(typeof(cut_date)='text' AND length(CAST(cut_date AS BLOB))=10 AND
	 cut_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(cut_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(cut_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(cut_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(cut_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(cut_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(cut_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(cut_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
 created_at INTEGER NOT NULL CHECK(typeof(created_at)='integer' AND created_at>0),
 request_id TEXT NOT NULL CHECK(length(request_id)=36), reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 evidence_version INTEGER NOT NULL CHECK(evidence_version=1), declaration_version INTEGER NOT NULL CHECK(declaration_version=1),
 evidence_token TEXT NOT NULL CHECK(length(evidence_token)=64), source_token TEXT NOT NULL CHECK(length(source_token)=64),
 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)), evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json)),
 result_json TEXT NOT NULL CHECK(CASE WHEN json_valid(result_json) THEN COALESCE((json_type(result_json)='object' AND json_type(result_json,'$.ID')='text' AND json_extract(result_json,'$.ID')=id AND json_type(result_json,'$.WorkspaceID')='text' AND json_extract(result_json,'$.WorkspaceID')=workspace_id AND json_type(result_json,'$.AccountID')='text' AND json_extract(result_json,'$.AccountID')=account_id AND json_type(result_json,'$.Version')='integer' AND json_extract(result_json,'$.Version')=version AND json_type(result_json,'$.CutDate')='text' AND json_extract(result_json,'$.CutDate')=cut_date AND json_type(result_json,'$.CreatedBy')='text' AND json_extract(result_json,'$.CreatedBy')=created_by AND json_type(result_json,'$.CreatedAt')='integer' AND json_extract(result_json,'$.CreatedAt')=created_at AND json_type(result_json,'$.RequestID')='text' AND json_extract(result_json,'$.RequestID')=request_id AND json_type(result_json,'$.Reason')='text' AND json_extract(result_json,'$.Reason')=reason AND json_type(result_json,'$.IntegrationAdmission')='text' AND json_extract(result_json,'$.IntegrationAdmission')=integration_admission AND json_type(result_json,'$.FinancialEffectCents')='integer' AND json_extract(result_json,'$.FinancialEffectCents')=financial_effect_cents AND json_type(result_json,'$.Declaration.WorkspaceID')='text' AND json_extract(result_json,'$.Declaration.WorkspaceID')=workspace_id AND json_type(result_json,'$.Declaration.AccountID')='text' AND json_extract(result_json,'$.Declaration.AccountID')=account_id AND json_type(result_json,'$.Declaration.CutDate')='text' AND json_extract(result_json,'$.Declaration.CutDate')=cut_date AND json_type(result_json,'$.Declaration.CreatedBy')='text' AND json_extract(result_json,'$.Declaration.CreatedBy')=created_by AND json_type(result_json,'$.Declaration.RequestID')='text' AND json_extract(result_json,'$.Declaration.RequestID')=request_id AND json_type(result_json,'$.Declaration.Reason')='text' AND json_extract(result_json,'$.Declaration.Reason')=reason AND json_type(result_json,'$.Declaration.ExpectedAdoptionVersion')='integer' AND json_extract(result_json,'$.Declaration.ExpectedAdoptionVersion')=previous_version AND json_type(result_json,'$.Declaration.EvidenceVersion')='integer' AND json_extract(result_json,'$.Declaration.EvidenceVersion')=evidence_version AND json_type(result_json,'$.Declaration.DeclarationVersion')='integer' AND json_extract(result_json,'$.Declaration.DeclarationVersion')=declaration_version AND json_type(result_json,'$.Declaration.EvidenceToken')='text' AND json_extract(result_json,'$.Declaration.EvidenceToken')=evidence_token AND json_type(result_json,'$.Diagnostic.WorkspaceID')='text' AND json_extract(result_json,'$.Diagnostic.WorkspaceID')=workspace_id AND json_type(result_json,'$.Diagnostic.AccountID')='text' AND json_extract(result_json,'$.Diagnostic.AccountID')=account_id AND json_type(result_json,'$.Diagnostic.CutDate')='text' AND json_extract(result_json,'$.Diagnostic.CutDate')=cut_date AND json_type(result_json,'$.ObservedBalanceCents')='integer' AND json_extract(result_json,'$.ObservedBalanceCents')>=0 AND json_type(result_json,'$.ObservedBalanceVersion')='integer' AND json_extract(result_json,'$.ObservedBalanceVersion')>=0 AND json_type(result_json,'$.Coverage')='text' AND json_extract(result_json,'$.Coverage') IN ('PARTIAL','ALL_IDENTIFIED') AND json_type(result_json,'$.Items')='array' AND json_array_length(result_json,'$.Items')>0 AND json_type(result_json,'$.Declaration')='object' AND json_type(result_json,'$.Diagnostic')='object' AND json_type(result_json,'$.Declaration.ExpectedBalanceVersion')='integer' AND json_extract(result_json,'$.Declaration.ExpectedBalanceVersion')=json_extract(result_json,'$.ObservedBalanceVersion') AND json_type(result_json,'$.Diagnostic.CurrentBalanceCents')='integer' AND json_extract(result_json,'$.Diagnostic.CurrentBalanceCents')=json_extract(result_json,'$.ObservedBalanceCents') AND json_type(result_json,'$.Diagnostic.BalanceVersion')='integer' AND json_extract(result_json,'$.Diagnostic.BalanceVersion')=json_extract(result_json,'$.ObservedBalanceVersion') AND json_type(result_json,'$.Declaration.Coverage')='text' AND json_extract(result_json,'$.Declaration.Coverage')=json_extract(result_json,'$.Coverage') AND json_type(result_json,'$.Cash')='object' AND json_type(result_json,'$.Cash.Evidence')='object' AND ((json_extract(result_json,'$.Cash.Evidence.State')='UNKNOWN' AND json_type(result_json,'$.Cash.Cents')='null') OR
 (json_extract(result_json,'$.Cash.Evidence.State')='DECLARED' AND json_type(result_json,'$.Cash.Cents')='integer' AND json_extract(result_json,'$.Cash.Cents')>=0)) AND (json_type(result_json,'$.DeclaredBalanceAtCutCents') IS NULL OR json_type(result_json,'$.DeclaredBalanceAtCutCents')='null' OR (json_type(result_json,'$.DeclaredBalanceAtCutCents')='integer' AND json_extract(result_json,'$.DeclaredBalanceAtCutCents')>=0))),0) ELSE 0 END=1),
 integration_admission TEXT NOT NULL DEFAULT 'PENDING' CHECK(integration_admission='PENDING'),
 financial_effect_cents INTEGER NOT NULL DEFAULT 0 CHECK(typeof(financial_effect_cents)='integer' AND financial_effect_cents=0),
 PRIMARY KEY(workspace_id,account_id,id), UNIQUE(workspace_id,account_id,version), UNIQUE(workspace_id,account_id,request_id),
 UNIQUE(workspace_id,account_id,id,version),
 FOREIGN KEY(account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,account_id,previous_id,previous_version) REFERENCES investment_adoption_confirmations(workspace_id,account_id,id,version) ON DELETE RESTRICT,
 CHECK((version=1 AND previous_id IS NULL) OR (version>1 AND previous_id IS NOT NULL))
 );
CREATE TABLE investment_adoption_items (
 workspace_id TEXT NOT NULL, account_id TEXT NOT NULL, confirmation_id TEXT NOT NULL,
 investment_id TEXT NOT NULL, position_id TEXT NOT NULL, reference_revision_id TEXT NOT NULL,
 represented_cents INTEGER NOT NULL CHECK(typeof(represented_cents)='integer' AND represented_cents>=0),
 economic_identity TEXT NOT NULL CHECK(length(trim(economic_identity)) BETWEEN 1 AND 200),
 identity_basis TEXT NOT NULL CHECK(length(trim(identity_basis)) BETWEEN 1 AND 500),
 PRIMARY KEY(workspace_id,investment_id), UNIQUE(workspace_id,account_id,economic_identity),
 FOREIGN KEY(workspace_id,account_id,confirmation_id) REFERENCES investment_adoption_confirmations(workspace_id,account_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,account_id) REFERENCES investments(workspace_id,id,account_id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,position_id) REFERENCES investment_valuations(workspace_id,investment_id,id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,account_id,reference_revision_id) REFERENCES investment_reference_revisions(workspace_id,investment_id,account_id,id) ON DELETE RESTRICT
 );
CREATE TABLE investment_adoption_attempts (
 workspace_id TEXT NOT NULL, account_id TEXT NOT NULL, id TEXT NOT NULL, request_id TEXT NOT NULL CHECK(length(request_id)=36),
 created_by TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
 created_at INTEGER NOT NULL CHECK(typeof(created_at)='integer' AND created_at>0),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 code TEXT NOT NULL CHECK(code IN ('CONFLICT','VALIDATION','NOT_FOUND','INVALID_STATUS','ADMISSION_PENDING')),
 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)), conflicting_confirmation_id TEXT,
 PRIMARY KEY(workspace_id,account_id,id),
 FOREIGN KEY(account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT,
 FOREIGN KEY(workspace_id,account_id,conflicting_confirmation_id) REFERENCES investment_adoption_confirmations(workspace_id,account_id,id) ON DELETE RESTRICT
 );
CREATE TABLE investment_cancellations (
 workspace_id TEXT NOT NULL, id TEXT NOT NULL, investment_id TEXT NOT NULL, purchase_id TEXT NOT NULL,
 original_transaction_id TEXT NOT NULL, compensation_transaction_id TEXT NOT NULL,
 investment_account_id TEXT NOT NULL, origin_account_id TEXT NOT NULL,
 amount_cents INTEGER NOT NULL CHECK(typeof(amount_cents)='integer' AND amount_cents>0),
 investment_before_cents INTEGER NOT NULL, investment_after_cents INTEGER NOT NULL,
 origin_before_cents INTEGER NOT NULL, origin_after_cents INTEGER NOT NULL,
 investment_before_version INTEGER NOT NULL, investment_after_version INTEGER NOT NULL,
 origin_before_version INTEGER NOT NULL, origin_after_version INTEGER NOT NULL,
 created_by TEXT NOT NULL, confirmed_at INTEGER NOT NULL,
 economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason=trim(reason)),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 preview_id TEXT NOT NULL CHECK(length(preview_id)=64 AND preview_id NOT GLOB '*[^0-9a-f]*'),
 preview_issued_at INTEGER NOT NULL, preview_expires_at INTEGER NOT NULL,
 evidence_hash TEXT NOT NULL CHECK(length(evidence_hash)=64 AND evidence_hash NOT GLOB '*[^0-9a-f]*'),
 payload_version INTEGER NOT NULL CHECK(typeof(payload_version)='integer' AND payload_version=1),
 receipt_version INTEGER NOT NULL CHECK(typeof(receipt_version)='integer' AND receipt_version=1),
 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)),
 evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json)),
 PRIMARY KEY(workspace_id,id),
 UNIQUE(workspace_id,investment_id), UNIQUE(workspace_id,purchase_id),
 UNIQUE(workspace_id,original_transaction_id), UNIQUE(workspace_id,compensation_transaction_id),
 UNIQUE(workspace_id,request_id), UNIQUE(workspace_id,preview_id),
 FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,investment_account_id) REFERENCES investments(workspace_id,id,account_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,purchase_id) REFERENCES investment_purchases(workspace_id,investment_id,id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(investment_account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(origin_account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,original_transaction_id) REFERENCES transactions(workspace_id,id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,compensation_transaction_id) REFERENCES transactions(workspace_id,id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 CHECK(length(workspace_id)>0 AND length(id)>0 AND length(investment_id)>0 AND length(purchase_id)>0),
 CHECK(investment_account_id<>origin_account_id AND original_transaction_id<>compensation_transaction_id),
 CHECK(typeof(investment_before_cents)='integer' AND typeof(investment_after_cents)='integer'
   AND typeof(origin_before_cents)='integer' AND typeof(origin_after_cents)='integer'),
 CHECK(typeof(investment_before_cents-amount_cents)='integer' AND investment_after_cents=investment_before_cents-amount_cents),
 CHECK(typeof(origin_before_cents+amount_cents)='integer' AND origin_after_cents=origin_before_cents+amount_cents),
 CHECK(typeof(investment_before_version)='integer' AND investment_before_version BETWEEN 0 AND 9223372036854775806
   AND typeof(investment_after_version)='integer' AND investment_after_version=investment_before_version+1),
 CHECK(typeof(origin_before_version)='integer' AND origin_before_version BETWEEN 0 AND 9223372036854775806
   AND typeof(origin_after_version)='integer' AND origin_after_version=origin_before_version+1),
 CHECK(typeof(confirmed_at)='integer' AND confirmed_at>0 AND typeof(preview_issued_at)='integer' AND preview_issued_at>0),
 CHECK(typeof(preview_expires_at)='integer' AND typeof(preview_issued_at+900)='integer'
   AND preview_expires_at=preview_issued_at+900 AND confirmed_at>=preview_issued_at AND confirmed_at<preview_expires_at)
) WITHOUT ROWID;
CREATE TABLE investment_purchase_reversals (
 workspace_id TEXT NOT NULL, id TEXT NOT NULL, investment_id TEXT NOT NULL, purchase_id TEXT NOT NULL,
 movement TEXT NOT NULL CHECK(movement IN ('TRANSFER','RECORD')),
 original_transaction_id TEXT NOT NULL, compensation_transaction_id TEXT NOT NULL,
 investment_account_id TEXT NOT NULL, origin_account_id TEXT NOT NULL,
 amount_cents INTEGER NOT NULL CHECK(typeof(amount_cents)='integer' AND amount_cents>0),
 investment_before_cents INTEGER NOT NULL, investment_after_cents INTEGER NOT NULL,
 origin_before_cents INTEGER NOT NULL, origin_after_cents INTEGER NOT NULL,
 investment_before_version INTEGER NOT NULL, investment_after_version INTEGER NOT NULL,
 origin_before_version INTEGER NOT NULL, origin_after_version INTEGER NOT NULL,
 created_by TEXT NOT NULL, confirmed_at INTEGER NOT NULL,
 economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason=trim(reason)),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 preview_id TEXT NOT NULL CHECK(length(preview_id)=64 AND preview_id NOT GLOB '*[^0-9a-f]*'),
 preview_issued_at INTEGER NOT NULL, preview_expires_at INTEGER NOT NULL,
 evidence_hash TEXT NOT NULL CHECK(length(evidence_hash)=64 AND evidence_hash NOT GLOB '*[^0-9a-f]*'),
 payload_version INTEGER NOT NULL CHECK(typeof(payload_version)='integer' AND payload_version=1),
 receipt_version INTEGER NOT NULL CHECK(typeof(receipt_version)='integer' AND receipt_version=1),
 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)),
 evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json)),
 PRIMARY KEY(workspace_id,id),
 UNIQUE(workspace_id,purchase_id), UNIQUE(workspace_id,request_id), UNIQUE(workspace_id,preview_id),
 FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,investment_account_id) REFERENCES investments(workspace_id,id,account_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,purchase_id) REFERENCES investment_purchases(workspace_id,investment_id,id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 CHECK(length(workspace_id)>0 AND length(id)>0 AND length(investment_id)>0 AND length(purchase_id)>0),
 CHECK(length(investment_account_id)>0 AND purchase_id<>'initial:'||investment_id),
 CHECK(typeof(investment_before_cents)='integer' AND typeof(investment_after_cents)='integer'
   AND typeof(origin_before_cents)='integer' AND typeof(origin_after_cents)='integer'),
 CHECK(typeof(investment_before_version)='integer' AND investment_before_version BETWEEN 0 AND 9223372036854775806
   AND typeof(investment_after_version)='integer' AND investment_after_version BETWEEN 0 AND 9223372036854775806
   AND typeof(origin_before_version)='integer' AND origin_before_version BETWEEN 0 AND 9223372036854775806
   AND typeof(origin_after_version)='integer' AND origin_after_version BETWEEN 0 AND 9223372036854775806),
 CHECK((movement='RECORD' AND original_transaction_id='' AND compensation_transaction_id='' AND origin_account_id=''
   AND investment_before_cents=investment_after_cents AND origin_before_cents=origin_after_cents
   AND investment_before_version=investment_after_version AND origin_before_version=origin_after_version)
  OR (movement='TRANSFER' AND length(original_transaction_id)>0 AND length(compensation_transaction_id)>0
   AND investment_account_id<>origin_account_id AND original_transaction_id<>compensation_transaction_id
   AND typeof(investment_before_cents-amount_cents)='integer' AND investment_after_cents=investment_before_cents-amount_cents
   AND typeof(origin_before_cents+amount_cents)='integer' AND origin_after_cents=origin_before_cents+amount_cents
   AND investment_after_version=investment_before_version+1 AND origin_after_version=origin_before_version+1)),
 CHECK(typeof(confirmed_at)='integer' AND confirmed_at>0 AND typeof(preview_issued_at)='integer' AND preview_issued_at>0),
 CHECK(typeof(preview_expires_at)='integer' AND typeof(preview_issued_at+900)='integer'
   AND preview_expires_at=preview_issued_at+900 AND confirmed_at>=preview_issued_at AND confirmed_at<preview_expires_at)
) WITHOUT ROWID;
CREATE TABLE investment_record_cancellations (
 workspace_id TEXT NOT NULL, id TEXT NOT NULL, investment_id TEXT NOT NULL, purchase_id TEXT NOT NULL,
 investment_account_id TEXT NOT NULL,
 amount_cents INTEGER NOT NULL CHECK(typeof(amount_cents)='integer' AND amount_cents>0),
 investment_before_cents INTEGER NOT NULL, investment_after_cents INTEGER NOT NULL,
 investment_before_version INTEGER NOT NULL, investment_after_version INTEGER NOT NULL,
 created_by TEXT NOT NULL, confirmed_at INTEGER NOT NULL,
 economic_date TEXT NOT NULL CHECK(COALESCE(typeof(economic_date)='text' AND length(CAST(economic_date AS BLOB))=10 AND
	 economic_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(economic_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(economic_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(economic_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(economic_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(economic_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(economic_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(economic_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason=trim(reason)),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 preview_id TEXT NOT NULL CHECK(length(preview_id)=64 AND preview_id NOT GLOB '*[^0-9a-f]*'),
 preview_issued_at INTEGER NOT NULL, preview_expires_at INTEGER NOT NULL,
 evidence_hash TEXT NOT NULL CHECK(length(evidence_hash)=64 AND evidence_hash NOT GLOB '*[^0-9a-f]*'),
 payload_version INTEGER NOT NULL CHECK(typeof(payload_version)='integer' AND payload_version=1),
 receipt_version INTEGER NOT NULL CHECK(typeof(receipt_version)='integer' AND receipt_version=1),
 payload_json TEXT NOT NULL CHECK(json_valid(payload_json)),
 evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json)),
 PRIMARY KEY(workspace_id,id),
 UNIQUE(workspace_id,investment_id), UNIQUE(workspace_id,purchase_id),
 UNIQUE(workspace_id,request_id), UNIQUE(workspace_id,preview_id),
 FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,investment_account_id) REFERENCES investments(workspace_id,id,account_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,purchase_id) REFERENCES investment_purchases(workspace_id,investment_id,id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 CHECK(length(workspace_id)>0 AND length(id)>0 AND length(investment_id)>0 AND length(purchase_id)>0),
 CHECK(length(investment_account_id)>0 AND purchase_id='initial:'||investment_id),
 CHECK(typeof(investment_before_cents)='integer' AND typeof(investment_after_cents)='integer'
   AND investment_after_cents=investment_before_cents),
 CHECK(typeof(investment_before_version)='integer' AND investment_before_version BETWEEN 0 AND 9223372036854775806
   AND typeof(investment_after_version)='integer' AND investment_after_version=investment_before_version),
 CHECK(typeof(confirmed_at)='integer' AND confirmed_at>0 AND typeof(preview_issued_at)='integer' AND preview_issued_at>0),
 CHECK(typeof(preview_expires_at)='integer' AND typeof(preview_issued_at+900)='integer'
   AND preview_expires_at=preview_issued_at+900 AND confirmed_at>=preview_issued_at AND confirmed_at<preview_expires_at)
) WITHOUT ROWID;
CREATE TABLE investment_account_coverage_confirmations (
 workspace_id TEXT NOT NULL,
 account_id TEXT NOT NULL,
 id TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
 effective_date TEXT NOT NULL CHECK(COALESCE(typeof(effective_date)='text' AND length(CAST(effective_date AS BLOB))=10 AND
	 effective_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(effective_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(effective_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(effective_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(effective_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(effective_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(effective_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(effective_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1),
 confirmed_by TEXT NOT NULL,
 confirmed_at INTEGER NOT NULL CHECK(typeof(confirmed_at)='integer' AND confirmed_at>0),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 statement TEXT NOT NULL CHECK(statement IN ('ALL_RESOURCES_REPRESENTED','REVOKED')),
 evidence_version INTEGER NOT NULL CHECK(evidence_version=1),
 evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json) AND json_type(evidence_json)='object'),
 coverage_token TEXT NOT NULL CHECK(length(coverage_token)=64 AND coverage_token NOT GLOB '*[^0-9a-f]*'),
 PRIMARY KEY(workspace_id,account_id,version),
 UNIQUE(workspace_id,id),
 UNIQUE(workspace_id,request_id),
 FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(confirmed_by) REFERENCES users(id) ON DELETE RESTRICT ON UPDATE RESTRICT
) WITHOUT ROWID;
INSERT INTO investment_account_coverage_confirmations VALUES('fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-acc-inv','synth-cov',1,'2026-02-01','0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000400,'22222222-2222-4222-8222-222222222222','ALL_RESOURCES_REPRESENTED',1,'{}','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa');
CREATE TABLE investment_valuation_closures (
 workspace_id TEXT NOT NULL,
 investment_id TEXT NOT NULL,
 valuation_id TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
 id TEXT NOT NULL,
 position_amount_cents INTEGER NOT NULL CHECK(typeof(position_amount_cents)='integer' AND position_amount_cents>=0),
 prior_operations_token TEXT NOT NULL CHECK(length(prior_operations_token)=64 AND prior_operations_token NOT GLOB '*[^0-9a-f]*'),
 operation_decisions_json TEXT NOT NULL CHECK(json_valid(operation_decisions_json) AND json_type(operation_decisions_json)='array'),
 operations_fingerprint TEXT NOT NULL CHECK(length(operations_fingerprint)=64 AND operations_fingerprint NOT GLOB '*[^0-9a-f]*'),
 evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json) AND json_type(evidence_json)='object'),
 confirmed_by TEXT NOT NULL,
 confirmed_at INTEGER NOT NULL CHECK(typeof(confirmed_at)='integer' AND confirmed_at>0),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 PRIMARY KEY(workspace_id,investment_id,valuation_id,version),
 UNIQUE(workspace_id,id),
 UNIQUE(workspace_id,request_id),
 FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,valuation_id) REFERENCES investment_valuations(workspace_id,investment_id,id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(confirmed_by) REFERENCES users(id) ON DELETE RESTRICT ON UPDATE RESTRICT
) WITHOUT ROWID;
INSERT INTO investment_valuation_closures VALUES('fb07832b-bc93-4001-bbd4-7cacf3120ada','synth-cdb','synth-cdb-val',1,'synth-closure',108400,'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb','[]','cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc','{}','0c2df6ff-9423-4a6f-ac53-6167ed975cd9',1770000400,'33333333-3333-4333-8333-333333333333');
CREATE VIEW investment_adjustment_economic_dates AS
 SELECT workspace_id,account_id,adjustment_id,economic_at FROM investment_financial_adjustments
 UNION ALL SELECT workspace_id,account_id,adjustment_id,economic_at FROM investment_settlement_applications WHERE adjustment_id IS NOT NULL;
CREATE VIEW financial_transactions AS SELECT * FROM transactions WHERE effect_mode='STANDARD';
CREATE TRIGGER trg_recurring_rules_no_active_parent_insert
BEFORE INSERT ON recurring_rules
WHEN NEW.parent_rule_id IS NOT NULL AND (
    SELECT active FROM recurring_rules WHERE id = NEW.parent_rule_id
) = 1
BEGIN
    SELECT RAISE(ABORT, 'active rule cannot have children');
END;
CREATE TRIGGER trg_recurring_rules_no_active_parent_update
BEFORE UPDATE OF parent_rule_id ON recurring_rules
WHEN NEW.parent_rule_id IS NOT NULL
 AND NEW.parent_rule_id != COALESCE(OLD.parent_rule_id, '')
 AND (
    SELECT active FROM recurring_rules WHERE id = NEW.parent_rule_id
) = 1
BEGIN
    SELECT RAISE(ABORT, 'active rule cannot have children');
END;
CREATE TRIGGER trg_recurring_rules_no_reactivation_with_children
BEFORE UPDATE OF active ON recurring_rules
WHEN NEW.active = 1 AND OLD.active = 0 AND (
    SELECT COUNT(1) FROM recurring_rules WHERE parent_rule_id = OLD.id
) > 0
BEGIN
    SELECT RAISE(ABORT, 'active rule cannot have children');
END;
CREATE TRIGGER trg_recurring_occurrence_blocks_no_transaction
BEFORE INSERT ON recurring_occurrence_blocks
WHEN EXISTS (
    SELECT 1 FROM transactions t
    WHERE t.workspace_id = NEW.workspace_id
      AND t.series_id = NEW.series_id
      AND t.recurrence_sequence = NEW.recurrence_sequence
)
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence terminal conflict: transaction exists');
END;
CREATE TRIGGER trg_recurring_occurrence_blocks_no_skip
BEFORE INSERT ON recurring_occurrence_blocks
WHEN EXISTS (
    SELECT 1 FROM recurring_occurrence_skips s
    WHERE s.workspace_id = NEW.workspace_id
      AND s.series_id = NEW.series_id
      AND s.recurrence_sequence = NEW.recurrence_sequence
)
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence terminal conflict: manual skip exists');
END;
CREATE TRIGGER trg_transactions_no_recurring_terminal_insert
BEFORE INSERT ON transactions
WHEN NEW.series_id IS NOT NULL
 AND NEW.recurrence_sequence IS NOT NULL
 AND (
    EXISTS (
        SELECT 1 FROM recurring_occurrence_skips s
        WHERE s.workspace_id = NEW.workspace_id
          AND s.series_id = NEW.series_id
          AND s.recurrence_sequence = NEW.recurrence_sequence
    )
    OR EXISTS (
        SELECT 1 FROM recurring_occurrence_blocks b
        WHERE b.workspace_id = NEW.workspace_id
          AND b.series_id = NEW.series_id
          AND b.recurrence_sequence = NEW.recurrence_sequence
    )
 )
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence terminal conflict: tombstone exists');
END;
CREATE TRIGGER trg_transactions_no_recurring_terminal_update
BEFORE UPDATE OF workspace_id, series_id, recurrence_sequence ON transactions
WHEN NEW.series_id IS NOT NULL
 AND NEW.recurrence_sequence IS NOT NULL
 AND (
    EXISTS (
        SELECT 1 FROM recurring_occurrence_skips s
        WHERE s.workspace_id = NEW.workspace_id
          AND s.series_id = NEW.series_id
          AND s.recurrence_sequence = NEW.recurrence_sequence
    )
    OR EXISTS (
        SELECT 1 FROM recurring_occurrence_blocks b
        WHERE b.workspace_id = NEW.workspace_id
          AND b.series_id = NEW.series_id
          AND b.recurrence_sequence = NEW.recurrence_sequence
    )
 )
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence terminal conflict: tombstone exists');
END;
CREATE TRIGGER trg_recurring_occurrence_skips_no_block_insert
BEFORE INSERT ON recurring_occurrence_skips
WHEN EXISTS (
    SELECT 1 FROM recurring_occurrence_blocks b
    WHERE b.workspace_id = NEW.workspace_id
      AND b.series_id = NEW.series_id
      AND b.recurrence_sequence = NEW.recurrence_sequence
)
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence terminal conflict: frozen block exists');
END;
CREATE TRIGGER trg_recurring_occurrence_skips_no_block_update
BEFORE UPDATE OF workspace_id, series_id, recurrence_sequence ON recurring_occurrence_skips
WHEN EXISTS (
    SELECT 1 FROM recurring_occurrence_blocks b
    WHERE b.workspace_id = NEW.workspace_id
      AND b.series_id = NEW.series_id
      AND b.recurrence_sequence = NEW.recurrence_sequence
)
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence terminal conflict: frozen block exists');
END;
CREATE TRIGGER trg_recurring_occurrence_blocks_immutable_update
BEFORE UPDATE ON recurring_occurrence_blocks
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence block is immutable');
END;
CREATE TRIGGER trg_recurring_occurrence_blocks_immutable_delete
BEFORE DELETE ON recurring_occurrence_blocks
BEGIN
    SELECT RAISE(ABORT, 'recurring occurrence block is immutable');
END;
CREATE TRIGGER trg_invoice_refunds_validate_insert
		BEFORE INSERT ON invoice_refunds
		FOR EACH ROW
		WHEN NEW.reversed_at IS NULL AND NOT EXISTS (
			SELECT 1
			FROM invoices i
			JOIN accounts a ON a.id = i.account_id
			WHERE i.id = NEW.invoice_id
			  AND a.workspace_id = NEW.workspace_id
			  AND a.type = 'CREDIT_CARD'
			  AND i.status IN ('OPEN', 'CLOSED')
		)
		BEGIN
			SELECT RAISE(ABORT, 'invalid invoice refund');
		END;
CREATE TRIGGER trg_invoice_refunds_no_overpay
		BEFORE INSERT ON invoice_refunds
		FOR EACH ROW
		WHEN NEW.reversed_at IS NULL AND NEW.amount_cents + COALESCE((
			SELECT SUM(ir.amount_cents)
			FROM invoice_refunds ir
			WHERE ir.workspace_id = NEW.workspace_id
			  AND ir.invoice_id = NEW.invoice_id
			  AND ir.reversed_at IS NULL
		), 0) > COALESCE((
			SELECT SUM(t.amount - COALESCE((
				SELECT SUM(tr.amount_cents)
				FROM transaction_refunds tr
				WHERE tr.workspace_id = t.workspace_id
				  AND tr.transaction_id = t.id
				  AND tr.reversed_at IS NULL
			), 0))
			FROM transactions t
			WHERE t.workspace_id = NEW.workspace_id
			  AND t.invoice_id = NEW.invoice_id
			  AND t.type = 'EXPENSE'
		), 0) - COALESCE((
			SELECT CASE
				WHEN EXISTS (
					SELECT 1 FROM invoice_payments ip_lineage
					WHERE ip_lineage.workspace_id = NEW.workspace_id
					  AND ip_lineage.invoice_id = NEW.invoice_id
				) THEN COALESCE((
					SELECT SUM(ip_active.amount_cents)
					FROM invoice_payments ip_active
					WHERE ip_active.workspace_id = NEW.workspace_id
					  AND ip_active.invoice_id = NEW.invoice_id
					  AND ip_active.reversed_at IS NULL
				), 0)
				ELSE COALESCE(i.paid_amount, 0)
			END
			FROM invoices i
			WHERE i.id = NEW.invoice_id
		), 0)
		BEGIN
			SELECT RAISE(ABORT, 'invoice refund exceeds pending balance');
		END;
CREATE TRIGGER trg_invoice_refunds_immutable_update
		BEFORE UPDATE OF workspace_id, invoice_id, amount_cents, description, created_by, created_at ON invoice_refunds
		FOR EACH ROW
		BEGIN
			SELECT RAISE(ABORT, 'invoice refund audit fields are immutable');
		END;
CREATE TRIGGER trg_invoice_refunds_no_delete
		BEFORE DELETE ON invoice_refunds
		FOR EACH ROW
		BEGIN
			SELECT RAISE(ABORT, 'invoice refunds must be reversed, not deleted');
		END;
CREATE TRIGGER trg_accounts_balance_version_limit
		BEFORE UPDATE OF current_balance ON accounts
		WHEN OLD.balance_version >= 9223372036854775807
		BEGIN SELECT RAISE(ABORT, 'account balance version exhausted'); END;
CREATE TRIGGER trg_accounts_balance_version
		AFTER UPDATE OF current_balance ON accounts
		BEGIN
			UPDATE accounts SET balance_version = OLD.balance_version + 1 WHERE id = NEW.id;
		END;
CREATE TRIGGER trg_balance_adjustments_validate
		BEFORE INSERT ON account_balance_adjustments
		WHEN NOT EXISTS (
			SELECT 1 FROM accounts a WHERE a.id = NEW.account_id AND a.workspace_id = NEW.workspace_id
			AND a.type != 'CREDIT_CARD' AND a.archived_at IS NULL
			AND a.balance_version = NEW.expected_version AND a.current_balance = NEW.before_balance
		)
		BEGIN SELECT RAISE(ABORT, 'stale account balance adjustment'); END;
CREATE TRIGGER trg_balance_adjustments_immutable
		BEFORE UPDATE ON account_balance_adjustments
		BEGIN SELECT RAISE(ABORT, 'account balance adjustment is immutable'); END;
CREATE TRIGGER trg_balance_adjustments_no_delete
		BEFORE DELETE ON account_balance_adjustments
		WHEN EXISTS (SELECT 1 FROM accounts WHERE id = OLD.account_id)
		AND EXISTS (SELECT 1 FROM workspaces WHERE id = OLD.workspace_id)
		BEGIN SELECT RAISE(ABORT, 'account balance adjustment is immutable'); END;
CREATE TRIGGER trg_investments_validate_insert
		BEFORE INSERT ON investments
		FOR EACH ROW
		WHEN NOT EXISTS (
			SELECT 1
			FROM accounts a
			WHERE a.id = NEW.account_id
			  AND a.workspace_id = NEW.workspace_id
			  AND a.type = 'INVESTMENT'
		)
		BEGIN
			SELECT RAISE(ABORT, 'invalid investment account');
		END;
CREATE TRIGGER trg_investments_immutable_keys
		BEFORE UPDATE ON investments
		FOR EACH ROW
		WHEN NEW.id              IS NOT OLD.id
		  OR NEW.workspace_id    IS NOT OLD.workspace_id
		  OR NEW.account_id      IS NOT OLD.account_id
		  OR NEW.principal_cents IS NOT OLD.principal_cents
		  OR NEW.applied_date    IS NOT OLD.applied_date
		  OR NEW.created_by      IS NOT OLD.created_by
		  OR NEW.created_at      IS NOT OLD.created_at
		BEGIN
			SELECT RAISE(ABORT, 'investment identity is immutable');
		END;
CREATE TRIGGER trg_investment_valuations_validate_insert
		BEFORE INSERT ON investment_valuations
		FOR EACH ROW
		WHEN NOT EXISTS (
			SELECT 1
			FROM investments i
			WHERE i.id = NEW.investment_id
			  AND i.workspace_id = NEW.workspace_id
			  AND i.status = 'ATIVA'
			  AND NEW.valuation_date >= i.applied_date
		)
		BEGIN
			SELECT RAISE(ABORT, 'invalid investment valuation');
		END;
CREATE TRIGGER trg_investment_valuations_validate_update
		BEFORE UPDATE ON investment_valuations
		FOR EACH ROW
		WHEN NOT EXISTS (
			SELECT 1
			FROM investments i
			WHERE i.id = NEW.investment_id
			  AND i.workspace_id = NEW.workspace_id
			  AND i.status = 'ATIVA'
			  AND NEW.valuation_date >= i.applied_date
		)
		BEGIN
			SELECT RAISE(ABORT, 'invalid investment valuation');
		END;
CREATE TRIGGER trg_investment_valuations_immutable_keys
		BEFORE UPDATE ON investment_valuations
		FOR EACH ROW
		WHEN NEW.id             IS NOT OLD.id
		  OR NEW.workspace_id   IS NOT OLD.workspace_id
		  OR NEW.investment_id  IS NOT OLD.investment_id
		  OR NEW.valuation_date IS NOT OLD.valuation_date
		  OR NEW.created_by     IS NOT OLD.created_by
		  OR NEW.created_at     IS NOT OLD.created_at
		BEGIN
			SELECT RAISE(ABORT, 'investment valuation identity is immutable');
		END;
CREATE TRIGGER trg_transaction_refunds_immutable_identity
		BEFORE UPDATE OF amount_cents, workspace_id, transaction_id ON transaction_refunds
		FOR EACH ROW
		BEGIN
			SELECT RAISE(ABORT, 'transaction refund identity and amount are immutable');
		END;
CREATE TRIGGER trg_transaction_refunds_no_reactivation
		BEFORE UPDATE OF reversed_at, reversed_by ON transaction_refunds
		FOR EACH ROW WHEN OLD.reversed_at IS NOT NULL
		BEGIN
			SELECT RAISE(ABORT, 'reversed transaction refund is immutable');
		END;
CREATE TRIGGER trg_transaction_refunds_no_direct_delete
		BEFORE DELETE ON transaction_refunds
		FOR EACH ROW
		WHEN EXISTS (
			SELECT 1 FROM transactions t
			WHERE t.id = OLD.transaction_id AND t.workspace_id = OLD.workspace_id
		)
		BEGIN
			SELECT RAISE(ABORT, 'direct transaction refund delete not allowed');
		END;
CREATE TRIGGER trg_transaction_refunds_validate_insert
		BEFORE INSERT ON transaction_refunds
		FOR EACH ROW
		WHEN typeof(NEW.amount_cents) != 'integer'
		  OR NEW.amount_cents <= 0
		  OR NEW.reversed_at IS NOT NULL
		  OR NEW.reversed_by IS NOT NULL
		  OR NOT EXISTS (
			SELECT 1 FROM transactions t
			JOIN invoices i ON i.id = t.invoice_id AND i.account_id = t.account_id
			JOIN accounts a ON a.id = i.account_id AND a.workspace_id = t.workspace_id
			WHERE t.id = NEW.transaction_id AND t.workspace_id = NEW.workspace_id
			  AND t.type = 'EXPENSE'
			  AND typeof(t.amount) = 'integer' AND t.amount > 0
		  )
		  OR NOT (COALESCE((
		WITH RECURSIVE
		ordered AS (
			SELECT ROW_NUMBER() OVER (ORDER BY source_order, id) AS n, amount_cents
			FROM (SELECT 0 AS source_order, '' AS id, NEW.amount_cents AS amount_cents UNION ALL SELECT 1 AS source_order, r.id, r.amount_cents
		FROM transaction_refunds r
		WHERE r.transaction_id = NEW.transaction_id AND r.workspace_id = NEW.workspace_id
		  AND r.reversed_at IS NULL)
		),
		remaining(n, cents) AS (
			SELECT 0, (SELECT t.amount FROM transactions t WHERE t.id = NEW.transaction_id AND t.workspace_id = NEW.workspace_id)
			UNION ALL
			SELECT o.n, CASE
				WHEN typeof(o.amount_cents) = 'integer'
				 AND o.amount_cents > 0 AND o.amount_cents <= remaining.cents
				THEN remaining.cents - o.amount_cents ELSE -1 END
			FROM remaining JOIN ordered o ON o.n = remaining.n + 1
			WHERE remaining.cents >= 0
		)
		SELECT (SELECT MAX(n) FROM remaining) = (SELECT COUNT(*) FROM ordered)
		  AND NOT EXISTS (SELECT 1 FROM remaining WHERE cents < 0)
	), 0))
		BEGIN
			SELECT RAISE(ABORT, 'invalid transaction refund');
		END;
CREATE TRIGGER trg_transactions_refund_floor
		BEFORE UPDATE OF amount ON transactions
		FOR EACH ROW
		WHEN EXISTS (
			SELECT 1 FROM transaction_refunds r
			WHERE r.transaction_id = OLD.id AND r.workspace_id = OLD.workspace_id
		)
		AND (typeof(NEW.amount) != 'integer' OR NEW.amount <= 0 OR NOT (COALESCE((
		WITH RECURSIVE
		ordered AS (
			SELECT ROW_NUMBER() OVER (ORDER BY source_order, id) AS n, amount_cents
			FROM (SELECT 1 AS source_order, r.id, r.amount_cents
		FROM transaction_refunds r
		WHERE r.transaction_id = OLD.id AND r.workspace_id = OLD.workspace_id
		  AND r.reversed_at IS NULL)
		),
		remaining(n, cents) AS (
			SELECT 0, NEW.amount
			UNION ALL
			SELECT o.n, CASE
				WHEN typeof(o.amount_cents) = 'integer'
				 AND o.amount_cents > 0 AND o.amount_cents <= remaining.cents
				THEN remaining.cents - o.amount_cents ELSE -1 END
			FROM remaining JOIN ordered o ON o.n = remaining.n + 1
			WHERE remaining.cents >= 0
		)
		SELECT (SELECT MAX(n) FROM remaining) = (SELECT COUNT(*) FROM ordered)
		  AND NOT EXISTS (SELECT 1 FROM remaining WHERE cents < 0)
	), 0)))
		BEGIN
			SELECT RAISE(ABORT, 'transaction amount below active refunds or invalid type');
		END;
CREATE TRIGGER trg_transactions_refund_parent_identity
		BEFORE UPDATE OF workspace_id, type, invoice_id, account_id ON transactions
		FOR EACH ROW
		WHEN EXISTS (
			SELECT 1 FROM transaction_refunds r
			WHERE r.transaction_id = OLD.id AND r.workspace_id = OLD.workspace_id
		)
		AND (
			NEW.workspace_id != OLD.workspace_id
			OR NEW.type != 'EXPENSE'
			OR NEW.invoice_id IS NULL
			OR NOT EXISTS (
				SELECT 1 FROM invoices i
				JOIN accounts a ON a.id = i.account_id AND a.workspace_id = NEW.workspace_id
				WHERE i.id = NEW.invoice_id AND i.account_id = NEW.account_id
			)
		)
		BEGIN
			SELECT RAISE(ABORT, 'transaction refund parent identity would become invalid');
		END;
CREATE TRIGGER trg_accounts_refund_workspace_identity
		BEFORE UPDATE OF workspace_id ON accounts
		FOR EACH ROW WHEN NEW.workspace_id IS NOT OLD.workspace_id
		BEGIN
			SELECT RAISE(ABORT, 'account workspace is immutable');
		END;
CREATE TRIGGER trg_invoices_refund_account_identity
		BEFORE UPDATE OF account_id ON invoices
		FOR EACH ROW WHEN NEW.account_id IS NOT OLD.account_id
		BEGIN
			SELECT RAISE(ABORT, 'invoice account is immutable');
		END;
CREATE TRIGGER trg_investment_purchases_validate_insert
	BEFORE INSERT ON investment_purchases FOR EACH ROW
	WHEN EXISTS (SELECT 1 FROM investment_purchases p WHERE p.workspace_id = NEW.workspace_id AND (p.id = NEW.id OR (NEW.is_initial = 1 AND p.investment_id = NEW.investment_id AND p.is_initial = 1)))
	OR NOT EXISTS (SELECT 1 FROM investments i WHERE i.workspace_id = NEW.workspace_id AND i.id = NEW.investment_id
		AND ((NEW.is_initial = 1 AND NEW.purchase_date = i.applied_date AND NEW.principal_cents = i.principal_cents AND NEW.created_by = i.created_by AND NEW.created_at = i.created_at)
		OR (NEW.is_initial = 0 AND NEW.conditions_source = 'RECORDED' AND i.status = 'ATIVA' AND i.archived_at IS NULL AND NEW.purchase_date >= i.applied_date)))
	OR COALESCE((SELECT SUM(p.principal_cents) FROM investment_purchases p WHERE p.workspace_id = NEW.workspace_id AND p.investment_id = NEW.investment_id), 0) > 9223372036854775807 - NEW.principal_cents
	BEGIN SELECT RAISE(ABORT, 'invalid investment purchase'); END;
CREATE TRIGGER trg_investment_purchases_immutable
	BEFORE UPDATE ON investment_purchases FOR EACH ROW
	BEGIN SELECT RAISE(ABORT, 'investment purchase is immutable'); END;
CREATE TRIGGER trg_investments_initial_purchase
	AFTER INSERT ON investments FOR EACH ROW
	BEGIN
		INSERT INTO investment_purchases (id, workspace_id, investment_id, purchase_date, principal_cents, kind, institution, maturity_date, tax_regime, conditions_note, conditions_source, is_initial, created_by, created_at)
		VALUES ('initial:' || NEW.id, NEW.workspace_id, NEW.id, NEW.applied_date, NEW.principal_cents, NEW.kind, NEW.institution, NEW.maturity_date, NEW.tax_regime, NEW.yield_note, 'RECORDED', 1, NEW.created_by, NEW.created_at);
	END;
CREATE TRIGGER trg_reference_revision_insert BEFORE INSERT ON investment_reference_revisions
		 WHEN EXISTS(SELECT 1 FROM investment_reference_revisions r WHERE r.workspace_id=NEW.workspace_id AND r.investment_id=NEW.investment_id AND
		 (r.id=NEW.id OR r.version=NEW.version OR r.request_id=NEW.request_id OR (r.position_id=NEW.position_id AND r.position_version=NEW.position_version)))
		 OR (NEW.version>1 AND NOT EXISTS(SELECT 1 FROM investment_reference_revisions p WHERE p.workspace_id=NEW.workspace_id AND p.investment_id=NEW.investment_id AND p.id=NEW.previous_revision_id AND p.reference_id=NEW.reference_id AND p.version=NEW.expected_version))
		 BEGIN SELECT RAISE(ABORT,'invalid reference revision chain'); END;
CREATE TRIGGER trg_reference_coverage_insert BEFORE INSERT ON investment_reference_coverage
		 WHEN EXISTS(SELECT 1 FROM investment_reference_coverage c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id AND c.revision_id=NEW.revision_id AND c.kind=NEW.kind AND c.operation_id=NEW.operation_id)
		 BEGIN SELECT RAISE(ABORT,'immutable reference coverage'); END;
CREATE TRIGGER trg_investment_reference_revisions_UPDATE BEFORE UPDATE ON investment_reference_revisions BEGIN SELECT RAISE(ABORT,'immutable investment reference'); END;
CREATE TRIGGER trg_investment_reference_revisions_DELETE BEFORE DELETE ON investment_reference_revisions BEGIN SELECT RAISE(ABORT,'immutable investment reference'); END;
CREATE TRIGGER trg_investment_reference_coverage_UPDATE BEFORE UPDATE ON investment_reference_coverage BEGIN SELECT RAISE(ABORT,'immutable investment reference'); END;
CREATE TRIGGER trg_investment_reference_coverage_DELETE BEFORE DELETE ON investment_reference_coverage BEGIN SELECT RAISE(ABORT,'immutable investment reference'); END;
CREATE TRIGGER trg_financial_revision_chain BEFORE INSERT ON investment_financial_revisions
		 WHEN EXISTS(SELECT 1 FROM investment_financial_revisions WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id AND (id=NEW.id OR request_id=NEW.request_id))
		 OR NEW.version != (SELECT COALESCE(MAX(version),0)+1 FROM investment_financial_revisions WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id)
		 OR (NEW.version>1 AND NOT EXISTS(SELECT 1 FROM investment_financial_revisions p WHERE p.workspace_id=NEW.workspace_id AND p.investment_id=NEW.investment_id AND p.id=NEW.previous_id AND p.version=NEW.version-1 AND p.reference_revision_id=NEW.reference_revision_id))
		 BEGIN SELECT RAISE(ABORT,'invalid financial revision chain'); END;
CREATE TRIGGER trg_investment_financial_revisions_UPDATE BEFORE UPDATE ON investment_financial_revisions BEGIN SELECT RAISE(ABORT,'immutable investment integration'); END;
CREATE TRIGGER trg_investment_financial_revisions_DELETE BEFORE DELETE ON investment_financial_revisions BEGIN SELECT RAISE(ABORT,'immutable investment integration'); END;
CREATE TRIGGER trg_investment_financial_adjustments_UPDATE BEFORE UPDATE ON investment_financial_adjustments BEGIN SELECT RAISE(ABORT,'immutable investment integration'); END;
CREATE TRIGGER trg_investment_financial_adjustments_DELETE BEFORE DELETE ON investment_financial_adjustments BEGIN SELECT RAISE(ABORT,'immutable investment integration'); END;
CREATE TRIGGER trg_investment_purchase_funding_UPDATE BEFORE UPDATE ON investment_purchase_funding BEGIN SELECT RAISE(ABORT,'immutable investment integration'); END;
CREATE TRIGGER trg_investment_purchase_funding_DELETE BEFORE DELETE ON investment_purchase_funding BEGIN SELECT RAISE(ABORT,'immutable investment integration'); END;
CREATE TRIGGER trg_financial_adjustment_insert BEFORE INSERT ON investment_financial_adjustments WHEN EXISTS(SELECT 1 FROM investment_financial_adjustments WHERE adjustment_id=NEW.adjustment_id OR (workspace_id=NEW.workspace_id AND reverses_id=NEW.reverses_id)) BEGIN SELECT RAISE(ABORT,'immutable integration link'); END;
CREATE TRIGGER trg_purchase_funding_insert BEFORE INSERT ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_purchase_funding WHERE workspace_id=NEW.workspace_id AND transaction_id=NEW.transaction_id AND investment_id=NEW.investment_id AND purchase_id=NEW.purchase_id) BEGIN SELECT RAISE(ABORT,'immutable purchase funding'); END;
CREATE TRIGGER trg_settlement_chain BEFORE INSERT ON investment_settlement_revisions
		 WHEN EXISTS(SELECT 1 FROM investment_settlement_revisions WHERE workspace_id=NEW.workspace_id AND (request_id=NEW.request_id OR id=NEW.id))
		 OR NEW.version!=(SELECT COALESCE(MAX(version),0)+1 FROM investment_settlement_revisions WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id AND withdrawal_id=NEW.withdrawal_id)
		 OR (NEW.version>1 AND NOT EXISTS(SELECT 1 FROM investment_settlement_revisions p WHERE p.workspace_id=NEW.workspace_id AND p.investment_id=NEW.investment_id AND p.withdrawal_id=NEW.withdrawal_id AND p.id=NEW.previous_id AND p.version=NEW.version-1 AND p.state!='CONCILIADA'))
		 BEGIN SELECT RAISE(ABORT,'invalid settlement revision chain'); END;
CREATE TRIGGER trg_settlement_receipt_insert BEFORE INSERT ON investment_settlement_receipts
		 WHEN EXISTS(SELECT 1 FROM investment_settlement_receipts WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id AND withdrawal_id=NEW.withdrawal_id AND transaction_id=NEW.transaction_id)
		 BEGIN SELECT RAISE(ABORT,'immutable settlement receipt'); END;
CREATE TRIGGER trg_settlement_receipt_capacity BEFORE INSERT ON investment_settlement_receipts
		 WHEN NEW.amount_cents > (SELECT amount FROM transactions WHERE workspace_id=NEW.workspace_id AND id=NEW.transaction_id) -
		 COALESCE((SELECT SUM(amount_cents) FROM investment_settlement_receipts WHERE workspace_id=NEW.workspace_id AND transaction_id=NEW.transaction_id),0)
		 OR EXISTS(SELECT 1 FROM investment_settlement_receipts WHERE workspace_id=NEW.workspace_id AND transaction_id=NEW.transaction_id AND snapshot_json!=NEW.snapshot_json)
		 BEGIN SELECT RAISE(ABORT,'settlement receipt capacity or evidence conflict'); END;
CREATE TRIGGER trg_investment_settlement_revisions_UPDATE BEFORE UPDATE ON investment_settlement_revisions BEGIN SELECT RAISE(ABORT,'immutable settlement evidence'); END;
CREATE TRIGGER trg_investment_settlement_revisions_DELETE BEFORE DELETE ON investment_settlement_revisions BEGIN SELECT RAISE(ABORT,'immutable settlement evidence'); END;
CREATE TRIGGER trg_investment_settlement_receipts_UPDATE BEFORE UPDATE ON investment_settlement_receipts BEGIN SELECT RAISE(ABORT,'immutable settlement evidence'); END;
CREATE TRIGGER trg_investment_settlement_receipts_DELETE BEFORE DELETE ON investment_settlement_receipts BEGIN SELECT RAISE(ABORT,'immutable settlement evidence'); END;
CREATE TRIGGER trg_settlement_application_insert BEFORE INSERT ON investment_settlement_applications
 WHEN EXISTS(SELECT 1 FROM investment_settlement_applications WHERE workspace_id=NEW.workspace_id AND (id=NEW.id OR request_id=NEW.request_id OR (investment_id=NEW.investment_id AND withdrawal_id=NEW.withdrawal_id)))
 OR EXISTS(SELECT 1 FROM investment_financial_adjustments WHERE adjustment_id=NEW.adjustment_id)
 OR EXISTS(SELECT 1 FROM investment_settlement_prior_effects WHERE adjustment_id=NEW.adjustment_id)
 BEGIN SELECT RAISE(ABORT,'settlement already applied'); END;
CREATE TRIGGER trg_settlement_effect_insert BEFORE INSERT ON investment_settlement_prior_effects
 WHEN EXISTS(SELECT 1 FROM investment_settlement_prior_effects WHERE workspace_id=NEW.workspace_id AND (adjustment_id=NEW.adjustment_id OR transaction_id=NEW.transaction_id))
 OR EXISTS(SELECT 1 FROM investment_financial_adjustments WHERE adjustment_id=NEW.adjustment_id)
 OR EXISTS(SELECT 1 FROM investment_settlement_applications WHERE adjustment_id=NEW.adjustment_id)
 BEGIN SELECT RAISE(ABORT,'effect already attributed'); END;
CREATE TRIGGER trg_settlement_protect_financial_chain BEFORE INSERT ON investment_financial_revisions
 WHEN EXISTS(SELECT 1 FROM investment_settlement_applications WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id)
 BEGIN SELECT RAISE(ABORT,'applied settlement requires coordinated compensation'); END;
CREATE TRIGGER trg_settlement_protect_reference BEFORE INSERT ON investment_reference_revisions
 WHEN EXISTS(SELECT 1 FROM investment_settlement_applications WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id)
 BEGIN SELECT RAISE(ABORT,'applied settlement reference is sealed'); END;
CREATE TRIGGER trg_investment_settlement_applications_UPDATE BEFORE UPDATE ON investment_settlement_applications BEGIN SELECT RAISE(ABORT,'immutable settlement application'); END;
CREATE TRIGGER trg_investment_settlement_applications_DELETE BEFORE DELETE ON investment_settlement_applications BEGIN SELECT RAISE(ABORT,'immutable settlement application'); END;
CREATE TRIGGER trg_investment_settlement_prior_effects_UPDATE BEFORE UPDATE ON investment_settlement_prior_effects BEGIN SELECT RAISE(ABORT,'immutable settlement application'); END;
CREATE TRIGGER trg_investment_settlement_prior_effects_DELETE BEFORE DELETE ON investment_settlement_prior_effects BEGIN SELECT RAISE(ABORT,'immutable settlement application'); END;
CREATE TRIGGER trg_c2a_investment_purchases_INSERT BEFORE INSERT ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=NEW.workspace_id AND a.investment_id=NEW.investment_id AND NEW.purchase_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_purchases_UPDATE BEFORE UPDATE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=OLD.workspace_id AND a.investment_id=OLD.investment_id AND OLD.purchase_date<=a.coverage_date) OR EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=NEW.workspace_id AND a.investment_id=NEW.investment_id AND NEW.purchase_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_purchases_DELETE BEFORE DELETE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=OLD.workspace_id AND a.investment_id=OLD.investment_id AND OLD.purchase_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_withdrawals_INSERT BEFORE INSERT ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=NEW.workspace_id AND a.investment_id=NEW.investment_id AND NEW.withdrawal_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_withdrawals_UPDATE BEFORE UPDATE ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=OLD.workspace_id AND a.investment_id=OLD.investment_id AND OLD.withdrawal_date<=a.coverage_date) OR EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=NEW.workspace_id AND a.investment_id=NEW.investment_id AND NEW.withdrawal_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_withdrawals_DELETE BEFORE DELETE ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=OLD.workspace_id AND a.investment_id=OLD.investment_id AND OLD.withdrawal_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_valuations_INSERT BEFORE INSERT ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=NEW.workspace_id AND a.investment_id=NEW.investment_id AND NEW.valuation_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_valuations_UPDATE BEFORE UPDATE ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=OLD.workspace_id AND a.investment_id=OLD.investment_id AND OLD.valuation_date<=a.coverage_date) OR EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=NEW.workspace_id AND a.investment_id=NEW.investment_id AND NEW.valuation_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_investment_valuations_DELETE BEFORE DELETE ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a WHERE a.workspace_id=OLD.workspace_id AND a.investment_id=OLD.investment_id AND OLD.valuation_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement source is sealed'); END;
CREATE TRIGGER trg_c2a_allocations_INSERT BEFORE INSERT ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_withdrawals w ON w.workspace_id=a.workspace_id AND w.investment_id=a.investment_id WHERE w.workspace_id=NEW.workspace_id AND w.investment_id=NEW.investment_id AND w.id=NEW.withdrawal_id AND w.withdrawal_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement allocation is sealed'); END;
CREATE TRIGGER trg_c2a_allocations_UPDATE BEFORE UPDATE ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_withdrawals w ON w.workspace_id=a.workspace_id AND w.investment_id=a.investment_id WHERE w.workspace_id=OLD.workspace_id AND w.investment_id=OLD.investment_id AND w.id=OLD.withdrawal_id AND w.withdrawal_date<=a.coverage_date) OR EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_withdrawals w ON w.workspace_id=a.workspace_id AND w.investment_id=a.investment_id WHERE w.workspace_id=NEW.workspace_id AND w.investment_id=NEW.investment_id AND w.id=NEW.withdrawal_id AND w.withdrawal_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement allocation is sealed'); END;
CREATE TRIGGER trg_c2a_allocations_DELETE BEFORE DELETE ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_withdrawals w ON w.workspace_id=a.workspace_id AND w.investment_id=a.investment_id WHERE w.workspace_id=OLD.workspace_id AND w.investment_id=OLD.investment_id AND w.id=OLD.withdrawal_id AND w.withdrawal_date<=a.coverage_date) BEGIN SELECT RAISE(ABORT,'settlement allocation is sealed'); END;
CREATE TRIGGER trg_c2a_transaction_INSERT BEFORE INSERT ON transactions WHEN 
 EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_settlement_receipts r ON r.workspace_id=a.workspace_id AND r.investment_id=a.investment_id AND r.withdrawal_id=a.withdrawal_id WHERE r.workspace_id=NEW.workspace_id AND r.transaction_id=NEW.id)
 OR EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_purchase_funding f ON f.workspace_id=a.workspace_id AND f.investment_id=a.investment_id WHERE f.workspace_id=NEW.workspace_id AND f.transaction_id=NEW.id)
 OR EXISTS(SELECT 1 FROM investment_settlement_prior_effects e WHERE e.workspace_id=NEW.workspace_id AND e.transaction_id=NEW.id) BEGIN SELECT RAISE(ABORT,'applied settlement transaction is sealed'); END;
CREATE TRIGGER trg_c2a_transaction_UPDATE BEFORE UPDATE OF id,workspace_id,account_id,destination_account_id,type,status,amount,date,date_civil,paid_at,paid_date_civil ON transactions WHEN 
 EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_settlement_receipts r ON r.workspace_id=a.workspace_id AND r.investment_id=a.investment_id AND r.withdrawal_id=a.withdrawal_id WHERE r.workspace_id=OLD.workspace_id AND r.transaction_id=OLD.id)
 OR EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_purchase_funding f ON f.workspace_id=a.workspace_id AND f.investment_id=a.investment_id WHERE f.workspace_id=OLD.workspace_id AND f.transaction_id=OLD.id)
 OR EXISTS(SELECT 1 FROM investment_settlement_prior_effects e WHERE e.workspace_id=OLD.workspace_id AND e.transaction_id=OLD.id) BEGIN SELECT RAISE(ABORT,'applied settlement transaction is sealed'); END;
CREATE TRIGGER trg_c2a_transaction_DELETE BEFORE DELETE ON transactions WHEN 
 EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_settlement_receipts r ON r.workspace_id=a.workspace_id AND r.investment_id=a.investment_id AND r.withdrawal_id=a.withdrawal_id WHERE r.workspace_id=OLD.workspace_id AND r.transaction_id=OLD.id)
 OR EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_purchase_funding f ON f.workspace_id=a.workspace_id AND f.investment_id=a.investment_id WHERE f.workspace_id=OLD.workspace_id AND f.transaction_id=OLD.id)
 OR EXISTS(SELECT 1 FROM investment_settlement_prior_effects e WHERE e.workspace_id=OLD.workspace_id AND e.transaction_id=OLD.id) BEGIN SELECT RAISE(ABORT,'applied settlement transaction is sealed'); END;
CREATE TRIGGER trg_c2a_effect_refund BEFORE INSERT ON transaction_refunds
 WHEN EXISTS(SELECT 1 FROM investment_settlement_prior_effects WHERE workspace_id=NEW.workspace_id AND transaction_id=NEW.transaction_id)
 BEGIN SELECT RAISE(ABORT,'applied settlement effect is sealed'); END;
CREATE TRIGGER trg_c2b_origin BEFORE INSERT ON investment_result_classifications
 WHEN EXISTS(SELECT 1 FROM investment_result_classifications WHERE workspace_id=NEW.workspace_id AND
 (id=NEW.id OR request_id=NEW.request_id OR settlement_revision_id=NEW.settlement_revision_id OR application_id=NEW.application_id OR transaction_id=NEW.transaction_id))
 OR EXISTS(SELECT 1 FROM transactions WHERE workspace_id=NEW.workspace_id AND id=NEW.transaction_id)
 OR NOT EXISTS(SELECT 1 FROM investment_settlement_applications a JOIN investment_settlement_revisions s
 ON s.workspace_id=a.workspace_id AND s.investment_id=a.investment_id AND s.withdrawal_id=a.withdrawal_id AND s.id=a.settlement_revision_id
 WHERE a.workspace_id=NEW.workspace_id AND a.id=NEW.application_id AND a.investment_id=NEW.investment_id AND a.withdrawal_id=NEW.withdrawal_id
 AND a.settlement_revision_id=NEW.settlement_revision_id AND a.settlement_version=NEW.settlement_version AND s.version=NEW.settlement_version
 AND a.state='FINANCIAL_APPLIED_CLASSIFICATION_PENDING' AND s.state='CONCILIADA' AND s.economic_date=NEW.economic_date
 AND s.principal_cents IS NEW.principal_cents AND s.result_cents IS NEW.result_cents)
 BEGIN SELECT RAISE(ABORT,'invalid or duplicate investment classification'); END;
CREATE TRIGGER trg_c2b_transaction_insert BEFORE INSERT ON transactions
 WHEN (NEW.effect_mode='STANDARD' AND EXISTS(SELECT 1 FROM investment_result_classifications c WHERE c.workspace_id=NEW.workspace_id AND c.transaction_id=NEW.id))
 OR (NEW.effect_mode='CLASSIFICATION_ONLY' AND NOT EXISTS(
 SELECT 1 FROM investment_result_classifications c JOIN investment_settlement_revisions s
 ON s.workspace_id=c.workspace_id AND s.investment_id=c.investment_id AND s.withdrawal_id=c.withdrawal_id AND s.id=c.settlement_revision_id
 JOIN categories cat ON cat.workspace_id=c.workspace_id AND cat.id=c.category_id
 WHERE c.workspace_id=NEW.workspace_id AND c.transaction_id=NEW.id AND c.state='COMPLETED'
 AND NEW.user_id=c.created_by AND NEW.category_id=c.category_id AND NEW.account_id=s.account_id
 AND NEW.type=cat.type AND ((c.nature='REALIZED_GAIN' AND NEW.type='INCOME' AND NEW.amount=c.result_cents)
 OR (c.nature='REALIZED_LOSS' AND NEW.type='EXPENSE' AND NEW.amount=-c.result_cents))
 AND typeof(NEW.amount)='integer' AND NEW.date=c.economic_at AND NEW.date_civil=c.economic_date
 AND NEW.created_at=c.created_at AND NEW.status='paid' AND NEW.paid_at IS NULL AND NEW.paid_date_civil IS NULL
 AND NEW.destination_account_id IS NULL AND NEW.invoice_id IS NULL AND NEW.invoice_override_id IS NULL
 AND NEW.parent_id IS NULL AND NEW.recurring_rule_id IS NULL AND NEW.series_id IS NULL AND NEW.recurrence_sequence IS NULL
 AND NEW.installment_number=1 AND NEW.total_installments=1 AND NEW.is_recurring_exception=0
 AND NEW.scheduled_payment_at IS NULL AND NEW.scheduled_payment_created_by IS NULL AND NEW.scheduled_payment_executed_at IS NULL
 AND NEW.due_date IS NULL AND NEW.due_date_civil IS NULL AND NEW.contact_id IS NULL))
 OR EXISTS(SELECT 1 FROM transactions t WHERE t.workspace_id=NEW.workspace_id AND t.id=NEW.id AND t.effect_mode='CLASSIFICATION_ONLY')
 BEGIN SELECT RAISE(ABORT,'classification requires immutable settlement origin'); END;
CREATE TRIGGER trg_c2b_transaction_update BEFORE UPDATE ON transactions
 WHEN OLD.effect_mode='CLASSIFICATION_ONLY' OR NEW.effect_mode!=OLD.effect_mode
 BEGIN SELECT RAISE(ABORT,'investment classification is immutable'); END;
CREATE TRIGGER trg_c2b_transaction_delete BEFORE DELETE ON transactions
 WHEN OLD.effect_mode='CLASSIFICATION_ONLY'
 BEGIN SELECT RAISE(ABORT,'investment classification is immutable'); END;
CREATE TRIGGER trg_c2b_refund BEFORE INSERT ON transaction_refunds
 WHEN EXISTS(SELECT 1 FROM transactions t WHERE t.workspace_id=NEW.workspace_id AND t.id=NEW.transaction_id AND t.effect_mode='CLASSIFICATION_ONLY')
 BEGIN SELECT RAISE(ABORT,'investment classification cannot be refunded'); END;
CREATE TRIGGER trg_c2b_classification_UPDATE BEFORE UPDATE ON investment_result_classifications BEGIN SELECT RAISE(ABORT,'immutable investment classification'); END;
CREATE TRIGGER trg_c2b_classification_DELETE BEFORE DELETE ON investment_result_classifications BEGIN SELECT RAISE(ABORT,'immutable investment classification'); END;
CREATE TRIGGER trg_adoption_confirmation_insert BEFORE INSERT ON investment_adoption_confirmations
 WHEN EXISTS(SELECT 1 FROM investment_adoption_confirmations c WHERE c.workspace_id=NEW.workspace_id AND c.account_id=NEW.account_id AND (c.id=NEW.id OR c.version=NEW.version OR c.request_id=NEW.request_id))
 OR NEW.version!=(SELECT COALESCE(MAX(version),0)+1 FROM investment_adoption_confirmations WHERE workspace_id=NEW.workspace_id AND account_id=NEW.account_id)
 OR (NEW.version>1 AND NOT EXISTS(SELECT 1 FROM investment_adoption_confirmations c WHERE c.workspace_id=NEW.workspace_id AND c.account_id=NEW.account_id AND c.id=NEW.previous_id AND c.version=NEW.previous_version AND c.cut_date=NEW.cut_date))
 BEGIN SELECT RAISE(ABORT,'invalid adoption chain'); END;
CREATE TRIGGER trg_adoption_item_insert BEFORE INSERT ON investment_adoption_items
 WHEN EXISTS(SELECT 1 FROM investment_adoption_items i WHERE i.workspace_id=NEW.workspace_id AND (i.investment_id=NEW.investment_id OR (i.account_id=NEW.account_id AND i.economic_identity=NEW.economic_identity)))
 OR NOT EXISTS(SELECT 1 FROM investment_reference_revisions r JOIN investment_adoption_confirmations c ON c.workspace_id=NEW.workspace_id AND c.account_id=NEW.account_id AND c.id=NEW.confirmation_id
 WHERE r.workspace_id=NEW.workspace_id AND r.investment_id=NEW.investment_id AND r.account_id=NEW.account_id AND r.id=NEW.reference_revision_id AND r.position_id=NEW.position_id AND r.economic_date=c.cut_date AND r.confirmed=1 AND r.represented_cents=NEW.represented_cents AND r.represented_cents=json_extract(r.snapshot_json,'$.Position.amount_cents'))
 BEGIN SELECT RAISE(ABORT,'invalid adoption item'); END;
CREATE TRIGGER trg_adoption_attempt_insert BEFORE INSERT ON investment_adoption_attempts
 WHEN EXISTS(SELECT 1 FROM investment_adoption_attempts a WHERE a.workspace_id=NEW.workspace_id AND a.account_id=NEW.account_id AND a.id=NEW.id)
 BEGIN SELECT RAISE(ABORT,'immutable adoption attempt'); END;
CREATE TRIGGER trg_adoption_reference_seal BEFORE INSERT ON investment_reference_revisions
 WHEN EXISTS(SELECT 1 FROM investment_adoption_items i WHERE i.workspace_id=NEW.workspace_id AND i.investment_id=NEW.investment_id)
 BEGIN SELECT RAISE(ABORT,'adopted reference sealed'); END;
CREATE TRIGGER trg_investment_adoption_confirmations_UPDATE BEFORE UPDATE ON investment_adoption_confirmations BEGIN SELECT RAISE(ABORT,'immutable investment adoption'); END;
CREATE TRIGGER trg_investment_adoption_confirmations_DELETE BEFORE DELETE ON investment_adoption_confirmations BEGIN SELECT RAISE(ABORT,'immutable investment adoption'); END;
CREATE TRIGGER trg_investment_adoption_items_UPDATE BEFORE UPDATE ON investment_adoption_items BEGIN SELECT RAISE(ABORT,'immutable investment adoption'); END;
CREATE TRIGGER trg_investment_adoption_items_DELETE BEFORE DELETE ON investment_adoption_items BEGIN SELECT RAISE(ABORT,'immutable investment adoption'); END;
CREATE TRIGGER trg_investment_adoption_attempts_UPDATE BEFORE UPDATE ON investment_adoption_attempts BEGIN SELECT RAISE(ABORT,'immutable investment adoption'); END;
CREATE TRIGGER trg_investment_adoption_attempts_DELETE BEFORE DELETE ON investment_adoption_attempts BEGIN SELECT RAISE(ABORT,'immutable investment adoption'); END;
CREATE TRIGGER trg_cancellation79_receipt_update BEFORE UPDATE ON investment_cancellations BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_investments_update BEFORE UPDATE ON investments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_investment_purchases_update BEFORE UPDATE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.purchase_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_transactions_update BEFORE UPDATE ON transactions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_receipt_delete BEFORE DELETE ON investment_cancellations BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_investments_delete BEFORE DELETE ON investments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_investment_purchases_delete BEFORE DELETE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.purchase_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_transactions_delete BEFORE DELETE ON transactions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_purchases_insert BEFORE INSERT ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_purchases_update BEFORE UPDATE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_purchases_delete BEFORE DELETE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_valuations_insert BEFORE INSERT ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_valuations_update BEFORE UPDATE ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_valuations_delete BEFORE DELETE ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_withdrawals_insert BEFORE INSERT ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_withdrawals_update BEFORE UPDATE ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_withdrawals_delete BEFORE DELETE ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_withdrawal_allocations_insert BEFORE INSERT ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_withdrawal_allocations_update BEFORE UPDATE ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_withdrawal_allocations_delete BEFORE DELETE ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_reference_revisions_insert BEFORE INSERT ON investment_reference_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_reference_revisions_update BEFORE UPDATE ON investment_reference_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_reference_revisions_delete BEFORE DELETE ON investment_reference_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_reference_coverage_insert BEFORE INSERT ON investment_reference_coverage WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_reference_coverage_update BEFORE UPDATE ON investment_reference_coverage WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_reference_coverage_delete BEFORE DELETE ON investment_reference_coverage WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_financial_revisions_insert BEFORE INSERT ON investment_financial_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_financial_revisions_update BEFORE UPDATE ON investment_financial_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_financial_revisions_delete BEFORE DELETE ON investment_financial_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_financial_adjustments_insert BEFORE INSERT ON investment_financial_adjustments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_financial_adjustments_update BEFORE UPDATE ON investment_financial_adjustments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_financial_adjustments_delete BEFORE DELETE ON investment_financial_adjustments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_purchase_funding_insert BEFORE INSERT ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_purchase_funding_update BEFORE UPDATE ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_purchase_funding_delete BEFORE DELETE ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_revisions_insert BEFORE INSERT ON investment_settlement_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_revisions_update BEFORE UPDATE ON investment_settlement_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_revisions_delete BEFORE DELETE ON investment_settlement_revisions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_receipts_insert BEFORE INSERT ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_receipts_update BEFORE UPDATE ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_receipts_delete BEFORE DELETE ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_applications_insert BEFORE INSERT ON investment_settlement_applications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_applications_update BEFORE UPDATE ON investment_settlement_applications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_settlement_applications_delete BEFORE DELETE ON investment_settlement_applications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_result_classifications_insert BEFORE INSERT ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_result_classifications_update BEFORE UPDATE ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_result_classifications_delete BEFORE DELETE ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_adoption_items_insert BEFORE INSERT ON investment_adoption_items WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_adoption_items_update BEFORE UPDATE ON investment_adoption_items WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_child_investment_adoption_items_delete BEFORE DELETE ON investment_adoption_items WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_purchase_funding_transaction_id_insert BEFORE INSERT ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_purchase_funding_transaction_id_update BEFORE UPDATE ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_settlement_receipts_transaction_id_insert BEFORE INSERT ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_settlement_receipts_transaction_id_update BEFORE UPDATE ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_settlement_prior_effects_transaction_id_insert BEFORE INSERT ON investment_settlement_prior_effects WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_settlement_prior_effects_transaction_id_update BEFORE UPDATE ON investment_settlement_prior_effects WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_result_classifications_transaction_id_insert BEFORE INSERT ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_investment_result_classifications_transaction_id_update BEFORE UPDATE ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_transaction_refunds_transaction_id_insert BEFORE INSERT ON transaction_refunds WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_transaction_refunds_transaction_id_update BEFORE UPDATE ON transaction_refunds WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_transaction_status_history_transaction_id_insert BEFORE INSERT ON transaction_status_history WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_transaction_status_history_transaction_id_update BEFORE UPDATE ON transaction_status_history WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_transactions_parent_id_insert BEFORE INSERT ON transactions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.parent_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_transactions_parent_id_update BEFORE UPDATE ON transactions WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.parent_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.parent_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_invoice_payments_transaction_id_insert BEFORE INSERT ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_invoice_payments_transaction_id_update BEFORE UPDATE ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_invoice_payments_reversal_transaction_id_insert BEFORE INSERT ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.reversal_transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_link_invoice_payments_reversal_transaction_id_update BEFORE UPDATE ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.reversal_transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.reversal_transaction_id IN(c.original_transaction_id,c.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_adoption_insert BEFORE INSERT ON investment_adoption_confirmations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_account_id=NEW.account_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_cancellation79_adoption_update BEFORE UPDATE ON investment_adoption_confirmations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_account_id=NEW.account_id) OR EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_account_id=OLD.account_id) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_reversal80_receipt_update BEFORE UPDATE ON investment_purchase_reversals BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_investment_purchases_update BEFORE UPDATE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND r.purchase_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_transactions_update BEFORE UPDATE ON transactions WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_receipt_delete BEFORE DELETE ON investment_purchase_reversals BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_investments_delete BEFORE DELETE ON investments WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND r.investment_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_investment_purchases_delete BEFORE DELETE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND r.purchase_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_accounts_delete BEFORE DELETE ON accounts WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.id IN(r.investment_account_id,r.origin_account_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_transactions_delete BEFORE DELETE ON transactions WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_allocation_insert BEFORE INSERT ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND r.purchase_id=NEW.purchase_id) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_allocation_update BEFORE UPDATE ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND r.purchase_id=NEW.purchase_id) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND r.purchase_id=OLD.purchase_id) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_purchase_funding_transaction_id_insert BEFORE INSERT ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_purchase_funding_transaction_id_update BEFORE UPDATE ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_settlement_receipts_transaction_id_insert BEFORE INSERT ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_settlement_receipts_transaction_id_update BEFORE UPDATE ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_settlement_prior_effects_transaction_id_insert BEFORE INSERT ON investment_settlement_prior_effects WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_settlement_prior_effects_transaction_id_update BEFORE UPDATE ON investment_settlement_prior_effects WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_result_classifications_transaction_id_insert BEFORE INSERT ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_investment_result_classifications_transaction_id_update BEFORE UPDATE ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_transaction_refunds_transaction_id_insert BEFORE INSERT ON transaction_refunds WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_transaction_refunds_transaction_id_update BEFORE UPDATE ON transaction_refunds WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_transaction_status_history_transaction_id_insert BEFORE INSERT ON transaction_status_history WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_transaction_status_history_transaction_id_update BEFORE UPDATE ON transaction_status_history WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_transactions_parent_id_insert BEFORE INSERT ON transactions WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.parent_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_transactions_parent_id_update BEFORE UPDATE ON transactions WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.parent_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.parent_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_invoice_payments_transaction_id_insert BEFORE INSERT ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_invoice_payments_transaction_id_update BEFORE UPDATE ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_invoice_payments_reversal_transaction_id_insert BEFORE INSERT ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.reversal_transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal80_link_invoice_payments_reversal_transaction_id_update BEFORE UPDATE ON invoice_payments WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.reversal_transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) OR EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=NEW.workspace_id AND NEW.reversal_transaction_id IN(r.original_transaction_id,r.compensation_transaction_id)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_recordcancel81_insert BEFORE INSERT ON investment_record_cancellations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations x WHERE x.workspace_id=NEW.workspace_id AND
 (x.id=NEW.id OR x.investment_id=NEW.investment_id OR x.purchase_id=NEW.purchase_id OR x.request_id=NEW.request_id OR x.preview_id=NEW.preview_id)) OR NOT (EXISTS(SELECT 1 FROM investments i
 JOIN investment_purchases p ON p.workspace_id=i.workspace_id AND p.investment_id=i.id AND p.id=NEW.purchase_id
 JOIN accounts a ON a.workspace_id=i.workspace_id AND a.id=i.account_id AND a.id=NEW.investment_account_id
 WHERE i.workspace_id=NEW.workspace_id AND i.id=NEW.investment_id AND i.account_id=a.id
 AND i.status='ATIVA' AND i.archived_at IS NULL AND p.is_initial=1 AND p.id='initial:'||i.id
 AND p.principal_cents=i.principal_cents AND p.principal_cents=NEW.amount_cents
 AND p.purchase_date=i.applied_date AND p.created_by=i.created_by AND p.created_at=i.created_at
 AND p.purchase_date<=NEW.economic_date
 AND (SELECT count(*) FROM investment_purchases x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id)=1
 AND NOT EXISTS(SELECT 1 FROM transactions o WHERE o.workspace_id=i.workspace_id AND o.id='investment-purchase:'||p.id)
 AND NOT EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
 AND NOT EXISTS(SELECT 1 FROM investment_purchase_reversals v WHERE v.workspace_id=i.workspace_id AND v.investment_id=i.id)
 AND NOT EXISTS(SELECT 1 FROM account_balance_adjustments x WHERE x.workspace_id=i.workspace_id AND x.account_id=a.id)
 AND NOT EXISTS(SELECT 1 FROM investment_adoption_confirmations x WHERE x.workspace_id=i.workspace_id AND x.account_id=a.id) AND a.current_balance=NEW.investment_before_cents AND a.balance_version=NEW.investment_before_version AND NOT EXISTS(SELECT 1 FROM investment_valuations x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_withdrawals x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_withdrawal_allocations x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_reference_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_reference_coverage x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_adjustments x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_purchase_funding x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_receipts x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_applications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_result_classifications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_adoption_items x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id))) OR NOT ((json_type(NEW.payload_json) IS 'object' AND json_type(NEW.evidence_json) IS 'object' AND json_extract(NEW.payload_json,'$.version') IS 1 AND json_extract(NEW.payload_json,'$.operation') IS 'CANCEL_INITIAL_RECORD_INVESTMENT' AND json_type(NEW.payload_json,'$.confirmed') IS 'true' AND json_type(NEW.payload_json,'$.preview_token') IS 'text' AND length(json_extract(NEW.payload_json,'$.preview_token'))>0 AND json_extract(NEW.payload_json,'$.workspace_id') IS NEW.workspace_id AND json_extract(NEW.payload_json,'$.acting_user_id') IS NEW.created_by AND json_extract(NEW.payload_json,'$.investment_id') IS NEW.investment_id AND json_extract(NEW.payload_json,'$.request_id') IS NEW.request_id AND json_extract(NEW.payload_json,'$.reason') IS NEW.reason AND json_extract(NEW.evidence_json,'$.workspace_id') IS NEW.workspace_id AND json_extract(NEW.evidence_json,'$.investment_id') IS NEW.investment_id AND json_extract(NEW.evidence_json,'$.purchase_id') IS NEW.purchase_id AND json_extract(NEW.evidence_json,'$.investment_account_id') IS NEW.investment_account_id AND json_extract(NEW.evidence_json,'$.amount_cents') IS NEW.amount_cents AND json_extract(NEW.evidence_json,'$.economic_date') IS NEW.economic_date AND json_extract(NEW.evidence_json,'$.evidence_hash') IS NEW.evidence_hash)) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_receipt_update BEFORE UPDATE ON investment_record_cancellations BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_investments_update BEFORE UPDATE ON investments WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_investment_purchases_update BEFORE UPDATE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.purchase_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_receipt_delete BEFORE DELETE ON investment_record_cancellations BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_investments_delete BEFORE DELETE ON investments WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_investment_purchases_delete BEFORE DELETE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.purchase_id=OLD.id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_purchases_insert BEFORE INSERT ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_purchases_update BEFORE UPDATE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_purchases_delete BEFORE DELETE ON investment_purchases WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_valuations_insert BEFORE INSERT ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_valuations_update BEFORE UPDATE ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_valuations_delete BEFORE DELETE ON investment_valuations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_withdrawals_insert BEFORE INSERT ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_withdrawals_update BEFORE UPDATE ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_withdrawals_delete BEFORE DELETE ON investment_withdrawals WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_withdrawal_allocations_insert BEFORE INSERT ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_withdrawal_allocations_update BEFORE UPDATE ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_withdrawal_allocations_delete BEFORE DELETE ON investment_withdrawal_allocations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_reference_revisions_insert BEFORE INSERT ON investment_reference_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_reference_revisions_update BEFORE UPDATE ON investment_reference_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_reference_revisions_delete BEFORE DELETE ON investment_reference_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_reference_coverage_insert BEFORE INSERT ON investment_reference_coverage WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_reference_coverage_update BEFORE UPDATE ON investment_reference_coverage WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_reference_coverage_delete BEFORE DELETE ON investment_reference_coverage WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_financial_revisions_insert BEFORE INSERT ON investment_financial_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_financial_revisions_update BEFORE UPDATE ON investment_financial_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_financial_revisions_delete BEFORE DELETE ON investment_financial_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_financial_adjustments_insert BEFORE INSERT ON investment_financial_adjustments WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_financial_adjustments_update BEFORE UPDATE ON investment_financial_adjustments WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_financial_adjustments_delete BEFORE DELETE ON investment_financial_adjustments WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_purchase_funding_insert BEFORE INSERT ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_purchase_funding_update BEFORE UPDATE ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_purchase_funding_delete BEFORE DELETE ON investment_purchase_funding WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_revisions_insert BEFORE INSERT ON investment_settlement_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_revisions_update BEFORE UPDATE ON investment_settlement_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_revisions_delete BEFORE DELETE ON investment_settlement_revisions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_receipts_insert BEFORE INSERT ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_receipts_update BEFORE UPDATE ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_receipts_delete BEFORE DELETE ON investment_settlement_receipts WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_applications_insert BEFORE INSERT ON investment_settlement_applications WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_applications_update BEFORE UPDATE ON investment_settlement_applications WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_settlement_applications_delete BEFORE DELETE ON investment_settlement_applications WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_result_classifications_insert BEFORE INSERT ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_result_classifications_update BEFORE UPDATE ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_result_classifications_delete BEFORE DELETE ON investment_result_classifications WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_adoption_items_insert BEFORE INSERT ON investment_adoption_items WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_adoption_items_update BEFORE UPDATE ON investment_adoption_items WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_child_investment_adoption_items_delete BEFORE DELETE ON investment_adoption_items WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_id=OLD.investment_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_adoption_insert BEFORE INSERT ON investment_adoption_confirmations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_account_id=NEW.account_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_adoption_update BEFORE UPDATE ON investment_adoption_confirmations WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_account_id=NEW.account_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND c.investment_account_id=OLD.account_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_funding_insert BEFORE INSERT ON transactions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.id='investment-purchase:'||c.purchase_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_recordcancel81_funding_update BEFORE UPDATE ON transactions WHEN EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND NEW.id='investment-purchase:'||c.purchase_id) OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=OLD.workspace_id AND OLD.id='investment-purchase:'||c.purchase_id) BEGIN SELECT RAISE(ABORT,'investment record cancellation integrity'); END;
CREATE TRIGGER trg_reversal82_accounts_update BEFORE UPDATE ON accounts WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND OLD.id IN(r.investment_account_id,r.origin_account_id))
 AND (OLD.id<>NEW.id OR OLD.workspace_id<>NEW.workspace_id OR OLD.type<>NEW.type) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_reversal82_investments_update BEFORE UPDATE ON investments WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=OLD.workspace_id AND r.investment_id=OLD.id)
 AND (OLD.id<>NEW.id OR OLD.workspace_id<>NEW.workspace_id OR OLD.account_id<>NEW.account_id
  OR OLD.principal_cents<>NEW.principal_cents OR OLD.applied_date<>NEW.applied_date
  OR OLD.created_by<>NEW.created_by OR OLD.created_at<>NEW.created_at) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_cancellation79_insert BEFORE INSERT ON investment_cancellations WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND
 (c.id=NEW.id OR c.investment_id=NEW.investment_id OR c.purchase_id=NEW.purchase_id OR c.request_id=NEW.request_id OR c.preview_id=NEW.preview_id
 OR c.original_transaction_id IN(NEW.original_transaction_id,NEW.compensation_transaction_id)
 OR c.compensation_transaction_id IN(NEW.original_transaction_id,NEW.compensation_transaction_id))) OR NOT (EXISTS(SELECT 1 FROM investments i
 JOIN investment_purchases p ON p.workspace_id=i.workspace_id AND p.investment_id=i.id AND p.id=NEW.purchase_id
 JOIN transactions o ON o.workspace_id=i.workspace_id AND o.id=NEW.original_transaction_id
 JOIN transactions t ON t.workspace_id=i.workspace_id AND t.id=NEW.compensation_transaction_id
 JOIN accounts a ON a.workspace_id=i.workspace_id AND a.id=NEW.investment_account_id
 JOIN accounts s ON s.workspace_id=i.workspace_id AND s.id=NEW.origin_account_id
 WHERE i.workspace_id=NEW.workspace_id AND i.id=NEW.investment_id AND i.account_id=a.id
 AND i.status='ATIVA' AND i.archived_at IS NULL AND p.is_initial=1 AND p.id='initial:'||i.id
 AND p.principal_cents=i.principal_cents AND p.principal_cents=NEW.amount_cents
 AND p.purchase_date=i.applied_date AND p.created_by=i.created_by AND p.created_at=i.created_at
 AND p.purchase_date<=NEW.economic_date
 AND (SELECT count(*) FROM investment_purchases x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id)=1
 AND o.id='investment-purchase:'||p.id AND o.type='TRANSFER' AND o.status='paid' AND o.effect_mode='STANDARD'
 AND o.user_id=p.created_by AND o.account_id=s.id AND o.destination_account_id=a.id AND o.amount=p.principal_cents
 AND o.date_civil=p.purchase_date AND o.paid_date_civil=p.purchase_date
 AND o.date=unixepoch(p.purchase_date||' 12:00:00') AND o.paid_at=o.date
 AND t.id='investment-cancellation:'||NEW.id AND t.type='TRANSFER' AND t.status='paid' AND t.effect_mode='STANDARD'
 AND t.user_id=NEW.created_by AND t.account_id=a.id AND t.destination_account_id=s.id AND t.amount=NEW.amount_cents
 AND t.date_civil=NEW.economic_date AND t.paid_date_civil=NEW.economic_date
 AND t.date=unixepoch(NEW.economic_date||' 12:00:00') AND t.paid_at=t.date
 AND t.created_at=NEW.confirmed_at AND t.updated_at=t.created_at
 AND t.category_id IS NULL AND t.invoice_id IS NULL AND t.invoice_override_id IS NULL
 AND t.parent_id IS NULL AND t.installment_number=1 AND t.total_installments=1
 AND t.recurring_rule_id IS NULL AND t.recurrence_sequence IS NULL AND t.series_id IS NULL AND t.is_recurring_exception=0
 AND t.scheduled_payment_at IS NULL AND t.scheduled_payment_created_by IS NULL AND t.scheduled_payment_executed_at IS NULL
 AND t.due_date IS NULL AND t.due_date_civil IS NULL AND t.scheduled_payment_date_civil IS NULL AND t.contact_id IS NULL AND a.type='INVESTMENT' AND a.archived_at IS NULL AND s.type IN('CHECKING','SAVINGS','WALLET') AND s.archived_at IS NULL
 AND a.current_balance=NEW.investment_after_cents AND a.balance_version=NEW.investment_after_version
 AND s.current_balance=NEW.origin_after_cents AND s.balance_version=NEW.origin_after_version
 AND NOT EXISTS(SELECT 1 FROM account_balance_adjustments x WHERE x.workspace_id=i.workspace_id AND x.account_id IN(a.id,s.id))
 AND NOT EXISTS(SELECT 1 FROM investment_adoption_confirmations x WHERE x.workspace_id=i.workspace_id AND x.account_id=a.id) AND NOT EXISTS(SELECT 1 FROM investment_valuations x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_withdrawals x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_withdrawal_allocations x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_reference_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_reference_coverage x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_adjustments x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_purchase_funding x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_receipts x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_applications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_result_classifications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_adoption_items x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_purchase_funding x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM investment_settlement_receipts x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM investment_settlement_prior_effects x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM investment_result_classifications x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM transaction_refunds x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM transaction_status_history x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM transactions x WHERE x.workspace_id=i.workspace_id AND x.parent_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM invoice_payments x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM invoice_payments x WHERE x.workspace_id=i.workspace_id AND x.reversal_transaction_id IN(o.id,t.id)))) OR NOT ((json_type(NEW.payload_json) IS 'object' AND json_type(NEW.evidence_json) IS 'object' AND json_extract(NEW.payload_json,'$.version') IS 1 AND json_extract(NEW.payload_json,'$.operation') IS 'CANCEL_INITIAL_FUNDED_INVESTMENT' AND json_type(NEW.payload_json,'$.confirmed') IS 'true' AND json_type(NEW.payload_json,'$.preview_token') IS 'text' AND length(json_extract(NEW.payload_json,'$.preview_token'))>0 AND json_extract(NEW.payload_json,'$.workspace_id') IS NEW.workspace_id AND json_extract(NEW.payload_json,'$.acting_user_id') IS NEW.created_by AND json_extract(NEW.payload_json,'$.investment_id') IS NEW.investment_id AND json_extract(NEW.payload_json,'$.request_id') IS NEW.request_id AND json_extract(NEW.payload_json,'$.reason') IS NEW.reason AND json_extract(NEW.evidence_json,'$.workspace_id') IS NEW.workspace_id AND json_extract(NEW.evidence_json,'$.investment_id') IS NEW.investment_id AND json_extract(NEW.evidence_json,'$.purchase_id') IS NEW.purchase_id AND json_extract(NEW.evidence_json,'$.original_transaction_id') IS NEW.original_transaction_id AND json_extract(NEW.evidence_json,'$.investment_account_id') IS NEW.investment_account_id AND json_extract(NEW.evidence_json,'$.origin_account_id') IS NEW.origin_account_id AND json_extract(NEW.evidence_json,'$.amount_cents') IS NEW.amount_cents AND json_extract(NEW.evidence_json,'$.economic_date') IS NEW.economic_date AND json_extract(NEW.evidence_json,'$.evidence_hash') IS NEW.evidence_hash)) BEGIN SELECT RAISE(ABORT,'investment cancellation integrity'); END;
CREATE TRIGGER trg_reversal80_insert BEFORE INSERT ON investment_purchase_reversals WHEN EXISTS(SELECT 1 FROM investment_purchase_reversals x WHERE x.workspace_id=NEW.workspace_id AND
 (x.id=NEW.id OR x.purchase_id=NEW.purchase_id OR x.request_id=NEW.request_id OR x.preview_id=NEW.preview_id
 OR (length(NEW.original_transaction_id)>0 AND NEW.original_transaction_id IN(x.original_transaction_id,x.compensation_transaction_id))
 OR (length(NEW.compensation_transaction_id)>0 AND NEW.compensation_transaction_id IN(x.original_transaction_id,x.compensation_transaction_id)))) OR NOT ((EXISTS(SELECT 1 FROM investments i
 JOIN investment_purchases p ON p.workspace_id=i.workspace_id AND p.investment_id=i.id AND p.id=NEW.purchase_id
 JOIN accounts a ON a.workspace_id=i.workspace_id AND a.id=i.account_id AND a.id=NEW.investment_account_id
 JOIN transactions o ON o.workspace_id=i.workspace_id AND o.id='investment-purchase:'||p.id
 JOIN transactions t ON t.workspace_id=i.workspace_id AND t.id='investment-reversal:'||NEW.id
 JOIN accounts s ON s.workspace_id=i.workspace_id AND s.id=NEW.origin_account_id WHERE i.workspace_id=NEW.workspace_id AND i.id=NEW.investment_id AND i.account_id=a.id
 AND i.status='ATIVA' AND i.archived_at IS NULL
 AND p.is_initial=0 AND p.principal_cents=NEW.amount_cents AND p.purchase_date<=NEW.economic_date
 AND NOT EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
 AND NOT EXISTS(SELECT 1 FROM investment_purchase_reversals x WHERE x.workspace_id=i.workspace_id AND x.purchase_id=p.id AND x.id<>NEW.id)
 AND NOT EXISTS(SELECT 1 FROM investment_withdrawal_allocations w WHERE w.workspace_id=i.workspace_id AND w.investment_id=i.id AND w.purchase_id=p.id) AND NOT EXISTS(SELECT 1 FROM investment_valuations v WHERE v.workspace_id=i.workspace_id AND v.investment_id=i.id AND v.valuation_date>=p.purchase_date) AND NOT EXISTS(SELECT 1 FROM investment_reference_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_reference_coverage x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_adjustments x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_purchase_funding x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_receipts x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_applications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_result_classifications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_adoption_items x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id)
 AND o.type='TRANSFER' AND o.status='paid' AND o.effect_mode='STANDARD'
 AND o.user_id=p.created_by AND o.account_id=s.id AND o.destination_account_id=a.id AND o.amount=p.principal_cents
 AND o.date_civil=p.purchase_date AND o.paid_date_civil=p.purchase_date
 AND o.date=unixepoch(p.purchase_date||' 12:00:00') AND o.paid_at=o.date
 AND t.type='TRANSFER' AND t.status='paid' AND t.effect_mode='STANDARD'
 AND t.user_id=NEW.created_by AND t.account_id=a.id AND t.destination_account_id=s.id AND t.amount=NEW.amount_cents
 AND t.date_civil=NEW.economic_date AND t.paid_date_civil=NEW.economic_date
 AND t.date=unixepoch(NEW.economic_date||' 12:00:00') AND t.paid_at=t.date
 AND t.created_at=NEW.confirmed_at AND t.updated_at=t.created_at
 AND t.category_id IS NULL AND t.invoice_id IS NULL AND t.invoice_override_id IS NULL
 AND t.parent_id IS NULL AND t.installment_number=1 AND t.total_installments=1
 AND t.recurring_rule_id IS NULL AND t.recurrence_sequence IS NULL AND t.series_id IS NULL AND t.is_recurring_exception=0
 AND t.scheduled_payment_at IS NULL AND t.scheduled_payment_created_by IS NULL AND t.scheduled_payment_executed_at IS NULL
 AND t.due_date IS NULL AND t.due_date_civil IS NULL AND t.scheduled_payment_date_civil IS NULL AND t.contact_id IS NULL AND a.type='INVESTMENT' AND a.archived_at IS NULL AND s.type IN('CHECKING','SAVINGS','WALLET') AND s.archived_at IS NULL
 AND a.current_balance=NEW.investment_after_cents AND a.balance_version=NEW.investment_after_version
 AND s.current_balance=NEW.origin_after_cents AND s.balance_version=NEW.origin_after_version
 AND NOT EXISTS(SELECT 1 FROM account_balance_adjustments x WHERE x.workspace_id=i.workspace_id AND x.account_id IN(a.id,s.id))
 AND NOT EXISTS(SELECT 1 FROM investment_adoption_confirmations x WHERE x.workspace_id=i.workspace_id AND x.account_id=a.id) AND NOT EXISTS(SELECT 1 FROM investment_purchase_funding x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM investment_settlement_receipts x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM investment_settlement_prior_effects x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM investment_result_classifications x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM transaction_refunds x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM transaction_status_history x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM transactions x WHERE x.workspace_id=i.workspace_id AND x.parent_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM invoice_payments x WHERE x.workspace_id=i.workspace_id AND x.transaction_id IN(o.id,t.id)) AND NOT EXISTS(SELECT 1 FROM invoice_payments x WHERE x.workspace_id=i.workspace_id AND x.reversal_transaction_id IN(o.id,t.id))) OR EXISTS(SELECT 1 FROM investments i
 JOIN investment_purchases p ON p.workspace_id=i.workspace_id AND p.investment_id=i.id AND p.id=NEW.purchase_id
 JOIN accounts a ON a.workspace_id=i.workspace_id AND a.id=i.account_id AND a.id=NEW.investment_account_id WHERE i.workspace_id=NEW.workspace_id AND i.id=NEW.investment_id AND i.account_id=a.id
 AND i.status='ATIVA' AND i.archived_at IS NULL
 AND p.is_initial=0 AND p.principal_cents=NEW.amount_cents AND p.purchase_date<=NEW.economic_date
 AND NOT EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
 AND NOT EXISTS(SELECT 1 FROM investment_purchase_reversals x WHERE x.workspace_id=i.workspace_id AND x.purchase_id=p.id AND x.id<>NEW.id)
 AND NOT EXISTS(SELECT 1 FROM investment_withdrawal_allocations w WHERE w.workspace_id=i.workspace_id AND w.investment_id=i.id AND w.purchase_id=p.id) AND NOT EXISTS(SELECT 1 FROM investment_valuations v WHERE v.workspace_id=i.workspace_id AND v.investment_id=i.id AND v.valuation_date>=p.purchase_date) AND NOT EXISTS(SELECT 1 FROM investment_reference_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_reference_coverage x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_financial_adjustments x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_purchase_funding x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_revisions x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_receipts x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_settlement_applications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_result_classifications x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id) AND NOT EXISTS(SELECT 1 FROM investment_adoption_items x WHERE x.workspace_id=i.workspace_id AND x.investment_id=i.id)
 AND NEW.origin_account_id='' AND NEW.original_transaction_id='' AND NEW.compensation_transaction_id=''
 AND NOT EXISTS(SELECT 1 FROM transactions o WHERE o.workspace_id=i.workspace_id AND o.id='investment-purchase:'||p.id) AND a.current_balance=NEW.investment_before_cents AND a.balance_version=NEW.investment_before_version))) OR NOT ((json_type(NEW.payload_json) IS 'object' AND json_type(NEW.evidence_json) IS 'object' AND json_extract(NEW.payload_json,'$.version') IS 1 AND json_extract(NEW.payload_json,'$.operation') IS 'REVERSE_INVESTMENT_PURCHASE' AND json_type(NEW.payload_json,'$.confirmed') IS 'true' AND json_type(NEW.payload_json,'$.preview_token') IS 'text' AND length(json_extract(NEW.payload_json,'$.preview_token'))>0 AND json_extract(NEW.payload_json,'$.workspace_id') IS NEW.workspace_id AND json_extract(NEW.payload_json,'$.acting_user_id') IS NEW.created_by AND json_extract(NEW.payload_json,'$.investment_id') IS NEW.investment_id AND json_extract(NEW.payload_json,'$.purchase_id') IS NEW.purchase_id AND json_extract(NEW.payload_json,'$.request_id') IS NEW.request_id AND json_extract(NEW.payload_json,'$.reason') IS NEW.reason AND json_extract(NEW.evidence_json,'$.workspace_id') IS NEW.workspace_id AND json_extract(NEW.evidence_json,'$.investment_id') IS NEW.investment_id AND json_extract(NEW.evidence_json,'$.purchase_id') IS NEW.purchase_id AND json_extract(NEW.evidence_json,'$.movement') IS NEW.movement AND json_extract(NEW.evidence_json,'$.original_transaction_id') IS NEW.original_transaction_id AND json_extract(NEW.evidence_json,'$.investment_account_id') IS NEW.investment_account_id AND json_extract(NEW.evidence_json,'$.origin_account_id') IS NEW.origin_account_id AND json_extract(NEW.evidence_json,'$.amount_cents') IS NEW.amount_cents AND json_extract(NEW.evidence_json,'$.economic_date') IS NEW.economic_date AND json_extract(NEW.evidence_json,'$.evidence_hash') IS NEW.evidence_hash)) BEGIN SELECT RAISE(ABORT,'investment purchase reversal integrity'); END;
CREATE TRIGGER trg_accounts_investment_type_guard BEFORE UPDATE OF type ON accounts
 WHEN OLD.type='INVESTMENT' AND NEW.type<>'INVESTMENT'
  AND (EXISTS(SELECT 1 FROM investments i WHERE i.workspace_id=OLD.workspace_id AND i.account_id=OLD.id)
   OR EXISTS(SELECT 1 FROM investment_account_coverage_confirmations c WHERE c.workspace_id=OLD.workspace_id AND c.account_id=OLD.id))
 BEGIN SELECT RAISE(ABORT,'investment account history prevents type change'); END;
CREATE TRIGGER trg_accounts_investment_source_guard BEFORE UPDATE OF type,investment_valuation_source ON accounts
 WHEN NEW.type<>'INVESTMENT' AND NEW.investment_valuation_source IS NOT NULL
 BEGIN SELECT RAISE(ABORT,'investment valuation source requires investment account'); END;
CREATE TRIGGER trg_accounts_investment_source_insert BEFORE INSERT ON accounts
 WHEN NEW.type<>'INVESTMENT' AND NEW.investment_valuation_source IS NOT NULL
 BEGIN SELECT RAISE(ABORT,'investment valuation source requires investment account'); END;
CREATE TRIGGER trg_coverage84_collision BEFORE INSERT ON investment_account_coverage_confirmations
 WHEN EXISTS(SELECT 1 FROM investment_account_coverage_confirmations c
  WHERE c.workspace_id=NEW.workspace_id AND (c.id=NEW.id OR c.request_id=NEW.request_id))
  OR EXISTS(SELECT 1 FROM investment_account_coverage_confirmations c
  WHERE c.workspace_id=NEW.workspace_id AND c.account_id=NEW.account_id AND c.version=NEW.version)
 BEGIN SELECT RAISE(ABORT,'coverage confirmation already exists'); END;
CREATE TRIGGER trg_coverage84_version BEFORE INSERT ON investment_account_coverage_confirmations
 WHEN NEW.version != (SELECT COALESCE(MAX(version),0)+1 FROM investment_account_coverage_confirmations
  WHERE workspace_id=NEW.workspace_id AND account_id=NEW.account_id)
 BEGIN SELECT RAISE(ABORT,'invalid coverage version'); END;
CREATE TRIGGER trg_coverage84_account BEFORE INSERT ON investment_account_coverage_confirmations
 WHEN NOT EXISTS(SELECT 1 FROM accounts a WHERE a.workspace_id=NEW.workspace_id AND a.id=NEW.account_id AND a.type='INVESTMENT')
  OR NOT EXISTS(SELECT 1 FROM workspace_members wm WHERE wm.workspace_id=NEW.workspace_id AND wm.user_id=NEW.confirmed_by)
 BEGIN SELECT RAISE(ABORT,'invalid coverage account or author'); END;
CREATE TRIGGER trg_coverage84_no_update BEFORE UPDATE ON investment_account_coverage_confirmations
 BEGIN SELECT RAISE(ABORT,'immutable coverage confirmation'); END;
CREATE TRIGGER trg_coverage84_no_delete BEFORE DELETE ON investment_account_coverage_confirmations
 BEGIN SELECT RAISE(ABORT,'immutable coverage confirmation'); END;
CREATE TRIGGER trg_closure84_collision BEFORE INSERT ON investment_valuation_closures
 WHEN EXISTS(SELECT 1 FROM investment_valuation_closures c
  WHERE c.workspace_id=NEW.workspace_id AND (c.id=NEW.id OR c.request_id=NEW.request_id))
  OR EXISTS(SELECT 1 FROM investment_valuation_closures c
  WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id AND c.valuation_id=NEW.valuation_id AND c.version=NEW.version)
 BEGIN SELECT RAISE(ABORT,'valuation closure already exists'); END;
CREATE TRIGGER trg_closure84_version BEFORE INSERT ON investment_valuation_closures
 WHEN NEW.version != (SELECT COALESCE(MAX(version),0)+1 FROM investment_valuation_closures
  WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id AND valuation_id=NEW.valuation_id)
 BEGIN SELECT RAISE(ABORT,'invalid valuation closure version'); END;
CREATE TRIGGER trg_closure84_relation BEFORE INSERT ON investment_valuation_closures
 WHEN NOT EXISTS(SELECT 1 FROM investment_valuations v
   WHERE v.workspace_id=NEW.workspace_id AND v.investment_id=NEW.investment_id AND v.id=NEW.valuation_id
    AND v.amount_cents=NEW.position_amount_cents)
  OR NOT EXISTS(SELECT 1 FROM workspace_members wm WHERE wm.workspace_id=NEW.workspace_id AND wm.user_id=NEW.confirmed_by)
 BEGIN SELECT RAISE(ABORT,'invalid valuation closure relation'); END;
CREATE TRIGGER trg_closure84_cancelled BEFORE INSERT ON investment_valuation_closures
 WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id)
  OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id)
 BEGIN SELECT RAISE(ABORT,'cancelled investment cannot receive closures'); END;
CREATE TRIGGER trg_closure84_no_update BEFORE UPDATE ON investment_valuation_closures
 BEGIN SELECT RAISE(ABORT,'immutable valuation closure'); END;
CREATE TRIGGER trg_closure84_no_delete BEFORE DELETE ON investment_valuation_closures
 BEGIN SELECT RAISE(ABORT,'immutable valuation closure'); END;
CREATE INDEX idx_workspace_members_user      ON workspace_members(user_id);
CREATE INDEX idx_user_notification_dismissals_workspace ON user_notification_dismissals(workspace_id, user_id);
CREATE INDEX idx_sessions_user_id        ON sessions(user_id);
CREATE INDEX idx_sessions_expires_at     ON sessions(expires_at);
CREATE INDEX idx_pre_auth_sessions_user_id ON pre_auth_sessions(user_id);
CREATE INDEX idx_pre_auth_sessions_expires_at ON pre_auth_sessions(expires_at);
CREATE INDEX idx_mfa_setup_challenges_user_id ON mfa_setup_challenges(user_id);
CREATE INDEX idx_mfa_setup_challenges_expires_at ON mfa_setup_challenges(expires_at);
CREATE INDEX idx_auth_audit_events_user_created ON auth_audit_events(user_id, created_at DESC);
CREATE INDEX idx_auth_audit_events_type_created ON auth_audit_events(event_type, created_at DESC);
CREATE INDEX idx_auth_lockouts_locked_until ON auth_lockouts(locked_until);
CREATE INDEX idx_security_logs_workspace_created ON security_logs(workspace_id, created_at DESC);
CREATE INDEX idx_security_logs_event_created ON security_logs(event_type, created_at DESC);
CREATE INDEX idx_user_notifications_user_read ON user_notifications(user_id, is_read);
CREATE INDEX idx_invoices_account            ON invoices(account_id);
CREATE INDEX idx_invoices_status             ON invoices(status);
CREATE INDEX idx_invoices_account_reference_status ON invoices(account_id, reference, status);
CREATE INDEX idx_recurring_rules_workspace   ON recurring_rules(workspace_id);
CREATE INDEX idx_recurring_rules_active      ON recurring_rules(active);
CREATE INDEX idx_recurring_rules_start_date  ON recurring_rules(start_date);
CREATE INDEX idx_recurring_materialization_state_locked_until ON recurring_materialization_state(locked_until);
CREATE INDEX idx_contacts_workspace_name_created ON contacts(workspace_id, name COLLATE NOCASE, created_at DESC);
CREATE INDEX idx_transactions_workspace      ON transactions(workspace_id);
CREATE INDEX idx_transactions_account        ON transactions(account_id);
CREATE INDEX idx_transactions_category       ON transactions(category_id);
CREATE INDEX idx_transactions_invoice        ON transactions(invoice_id);
CREATE INDEX idx_transactions_date           ON transactions(date);
CREATE INDEX idx_transactions_type           ON transactions(type);
CREATE INDEX idx_transactions_parent         ON transactions(parent_id);
CREATE INDEX idx_transactions_workspace_parent ON transactions(workspace_id, parent_id);
CREATE INDEX idx_transactions_workspace_parent_date ON transactions(workspace_id, parent_id, date);
CREATE INDEX idx_transactions_workspace_date_created ON transactions(workspace_id, date DESC, created_at DESC);
CREATE INDEX idx_transactions_workspace_type_date ON transactions(workspace_id, type, date);
CREATE INDEX idx_transactions_workspace_category_type_date ON transactions(workspace_id, category_id, type, date);
CREATE INDEX idx_transactions_workspace_invoice_date ON transactions(workspace_id, invoice_id, date DESC);
CREATE INDEX idx_tsh_transaction ON transaction_status_history(transaction_id);
CREATE INDEX idx_tsh_workspace_created ON transaction_status_history(workspace_id, created_at);
CREATE INDEX idx_cost_limits_workspace       ON cost_limits(workspace_id);
CREATE UNIQUE INDEX idx_invoices_account_reference_unique ON invoices(account_id, reference);
CREATE INDEX idx_transactions_workspace_status_date ON transactions(workspace_id, status, date);
CREATE INDEX idx_transactions_recurring_rule ON transactions(recurring_rule_id);
CREATE INDEX idx_users_activation_token_hash ON users(activation_token_hash);
CREATE INDEX idx_transactions_workspace_status_type_due_created ON transactions(workspace_id, status, type, due_date, created_at);
CREATE INDEX idx_transactions_workspace_contact ON transactions(workspace_id, contact_id);
CREATE INDEX idx_categories_workspace ON categories(workspace_id);
CREATE INDEX idx_categories_parent ON categories(parent_id);
CREATE UNIQUE INDEX idx_contacts_workspace_custom_client_id_unique ON contacts(workspace_id, custom_client_id);
CREATE INDEX idx_transactions_workspace_recurring_date ON transactions(workspace_id, recurring_rule_id, date);
CREATE INDEX idx_user_notifications_user_workspace_created ON user_notifications(user_id, workspace_id, created_at);
CREATE INDEX idx_accounts_workspace_archived ON accounts(workspace_id, archived_at);
CREATE INDEX idx_invoice_payments_workspace_invoice ON invoice_payments(workspace_id, invoice_id);
CREATE INDEX idx_invoice_payments_workspace_account ON invoice_payments(workspace_id, account_id);
CREATE INDEX idx_invoice_payments_transaction ON invoice_payments(transaction_id);
CREATE INDEX idx_accounts_workspace_sort ON accounts(workspace_id, sort_order);
CREATE INDEX idx_transactions_scheduled_due ON transactions(workspace_id, scheduled_payment_at, scheduled_payment_executed_at) WHERE scheduled_payment_at IS NOT NULL;
CREATE UNIQUE INDEX idx_user_notifications_dedupe ON user_notifications(user_id, workspace_id, dedupe_key) WHERE dedupe_key IS NOT NULL AND dedupe_key <> '';
CREATE INDEX idx_recurring_series_workspace ON recurring_series(workspace_id);
CREATE INDEX idx_recurring_rules_workspace_series_start ON recurring_rules(workspace_id, series_id, effective_start_sequence);
CREATE INDEX idx_recurring_rules_workspace_series_dates ON recurring_rules(workspace_id, series_id, starts_at, end_date);
CREATE UNIQUE INDEX idx_transactions_workspace_recurring_sequence_unique ON transactions(workspace_id, recurring_rule_id, recurrence_sequence) WHERE recurring_rule_id IS NOT NULL AND recurrence_sequence IS NOT NULL;
CREATE INDEX idx_transactions_workspace_series_sequence ON transactions(workspace_id, series_id, recurrence_sequence);
CREATE INDEX idx_transactions_workspace_series_date ON transactions(workspace_id, series_id, date);
CREATE INDEX idx_transactions_workspace_series ON transactions(workspace_id, series_id);
CREATE INDEX idx_transactions_workspace_recurring_sequence ON transactions(workspace_id, recurring_rule_id, recurrence_sequence);
CREATE INDEX idx_transactions_workspace_date_civil ON transactions(workspace_id, date_civil);
CREATE INDEX idx_transactions_workspace_due_date_civil ON transactions(workspace_id, due_date_civil);
CREATE INDEX idx_transactions_workspace_paid_date_civil ON transactions(workspace_id, paid_date_civil);
CREATE INDEX idx_transactions_workspace_scheduled_payment_date_civil ON transactions(workspace_id, scheduled_payment_date_civil);
CREATE INDEX idx_recurring_rules_workspace_start_date_civil ON recurring_rules(workspace_id, start_date_civil);
CREATE INDEX idx_recurring_rules_workspace_starts_at_civil ON recurring_rules(workspace_id, starts_at_civil);
CREATE INDEX idx_recurring_rules_workspace_end_date_civil ON recurring_rules(workspace_id, end_date_civil);
CREATE INDEX idx_recurring_materialization_state_workspace_materialized_until_civil ON recurring_materialization_state(workspace_id, materialized_until_civil);
CREATE INDEX idx_invoice_payments_workspace_paid_date_civil ON invoice_payments(workspace_id, paid_date_civil);
CREATE INDEX idx_invoices_closing_date_civil ON invoices(closing_date_civil);
CREATE INDEX idx_invoices_due_date_civil ON invoices(due_date_civil);
CREATE INDEX idx_recurring_rules_parent_rule_id ON recurring_rules(parent_rule_id);
CREATE UNIQUE INDEX uq_invoice_payments_workspace_transaction
			ON invoice_payments(workspace_id, transaction_id)
			WHERE transaction_id IS NOT NULL;
CREATE UNIQUE INDEX uq_invoice_payments_workspace_reversal_transaction
			ON invoice_payments(workspace_id, reversal_transaction_id)
			WHERE reversal_transaction_id IS NOT NULL;
CREATE INDEX idx_transaction_refunds_transaction_active ON transaction_refunds(transaction_id, reversed_at);
CREATE INDEX idx_transaction_refunds_workspace_created ON transaction_refunds(workspace_id, created_at DESC);
CREATE INDEX idx_invoice_refunds_invoice_active ON invoice_refunds(invoice_id, reversed_at);
CREATE INDEX idx_invoice_refunds_workspace_created ON invoice_refunds(workspace_id, created_at DESC);
CREATE UNIQUE INDEX idx_accounts_id_workspace ON accounts(id, workspace_id);
CREATE INDEX idx_balance_adjustments_history ON account_balance_adjustments(workspace_id, account_id, created_at DESC);
CREATE UNIQUE INDEX idx_investments_id_workspace ON investments(id, workspace_id);
CREATE INDEX idx_investments_workspace_status ON investments(workspace_id, status, archived_at);
CREATE INDEX idx_investments_workspace_account ON investments(workspace_id, account_id);
CREATE INDEX idx_investment_valuations_workspace_date ON investment_valuations(workspace_id, valuation_date);
CREATE UNIQUE INDEX idx_investment_purchases_initial ON investment_purchases(workspace_id, investment_id) WHERE is_initial = 1;
CREATE INDEX idx_investment_purchases_date ON investment_purchases(workspace_id, investment_id, purchase_date, id);
CREATE UNIQUE INDEX idx_investment_purchases_owner ON investment_purchases(workspace_id, investment_id, id);
CREATE INDEX idx_investment_withdrawals_date ON investment_withdrawals(workspace_id, investment_id, withdrawal_date, id);
CREATE INDEX idx_investment_withdrawals_purchase ON investment_withdrawal_allocations(workspace_id, investment_id, purchase_id);
CREATE UNIQUE INDEX idx_investments_reference_owner ON investments(workspace_id,id,account_id);
CREATE UNIQUE INDEX idx_valuations_reference_owner ON investment_valuations(workspace_id,investment_id,id);
CREATE INDEX idx_reference_coverage_purchase ON investment_reference_coverage(workspace_id,investment_id,purchase_id);
CREATE INDEX idx_reference_coverage_withdrawal ON investment_reference_coverage(workspace_id,investment_id,withdrawal_id);
CREATE UNIQUE INDEX idx_transactions_funding_owner ON transactions(workspace_id,id);
CREATE UNIQUE INDEX idx_adjustments_financial_owner ON account_balance_adjustments(workspace_id,account_id,id);
CREATE INDEX idx_purchase_funding_source ON investment_purchase_funding(workspace_id,transaction_id);
CREATE INDEX idx_investment_adjustments_date ON investment_financial_adjustments(workspace_id,account_id,economic_at);
CREATE INDEX idx_settlement_receipt_source ON investment_settlement_receipts(workspace_id,transaction_id);
CREATE INDEX idx_settlement_application_date ON investment_settlement_applications(workspace_id,account_id,economic_at);
CREATE UNIQUE INDEX idx_c2b_category_tenant ON categories(id,workspace_id);
CREATE UNIQUE INDEX idx_reference_adoption_owner ON investment_reference_revisions(workspace_id,investment_id,account_id,id);
CREATE INDEX idx_adoption_items_confirmation ON investment_adoption_items(workspace_id,account_id,confirmation_id);
CREATE INDEX idx_cancellation79_date ON investment_cancellations(workspace_id,economic_date,id);
CREATE INDEX idx_reversal80_date ON investment_purchase_reversals(workspace_id,economic_date,id);
CREATE INDEX idx_recordcancel81_date ON investment_record_cancellations(workspace_id,economic_date,id);
CREATE INDEX idx_coverage84_account_date ON investment_account_coverage_confirmations(workspace_id,account_id,effective_date,version);
CREATE INDEX idx_closure84_valuation ON investment_valuation_closures(workspace_id,investment_id,valuation_id,version);
CREATE INDEX idx_accounts_workspace          ON accounts(workspace_id);
COMMIT;
