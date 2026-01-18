CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS documents (
  tenant_id   TEXT        NOT NULL,
  id          UUID        NOT NULL DEFAULT gen_random_uuid(),

  title       TEXT        NOT NULL,
  content     TEXT        NOT NULL,
  metadata    JSONB       NOT NULL DEFAULT '{}'::jsonb,

  version     INTEGER     NOT NULL DEFAULT 1,

  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at  TIMESTAMPTZ NULL,

  CONSTRAINT documents_pk PRIMARY KEY (tenant_id, id),
  CONSTRAINT documents_tenant_nonempty CHECK (length(trim(tenant_id)) > 0),
  CONSTRAINT documents_title_nonempty CHECK (length(trim(title)) > 0)
);

CREATE INDEX IF NOT EXISTS idx_documents_tenant_updated_at
  ON documents (tenant_id, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_documents_tenant_not_deleted
  ON documents (tenant_id, id)
  WHERE deleted_at IS NULL;

CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_set_updated_at ON documents;

CREATE TRIGGER trg_set_updated_at
BEFORE UPDATE ON documents
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
