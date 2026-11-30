ALTER TABLE campaigns
DROP COLUMN gm_is_ai_controlled;

ALTER TABLE characters
ALTER COLUMN owner_id SET NOT NULL;
