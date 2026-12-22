-- The expiry date that the source gives for a job (docs/DATA-MODEL.md, 2.1;
-- 005 R-039). Every stored row keeps its values and has no expiry date.

ALTER TABLE job ADD COLUMN expires_at INTEGER;
