-- The branch a hard reset moved, so undoing it moves the same branch back.
ALTER TABLE safety_entries ADD COLUMN branch TEXT NOT NULL DEFAULT '';
