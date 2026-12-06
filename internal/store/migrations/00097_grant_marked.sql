-- +goose Up
-- An answer of always to a network right says whether it also holds on a turn that read text from outside.
ALTER TABLE right_grant ADD COLUMN marked INTEGER NOT NULL DEFAULT 0;
-- The owner's master_web=always becomes that answer on the master's network.
UPDATE right_grant SET marked = 1 WHERE name = 'network' AND project_id IN (SELECT p.id FROM project p
    JOIN setting s ON s.workspace_id = p.workspace_id AND s.key = 'setting:master_web' AND s.value = 'always'
    WHERE p.builtin = 1 AND p.name = 'master');
DELETE FROM setting WHERE key = 'setting:master_web';

-- +goose Down
INSERT OR REPLACE INTO setting (workspace_id, key, value) SELECT DISTINCT p.workspace_id, 'setting:master_web', 'always'
    FROM right_grant g JOIN project p ON p.id = g.project_id WHERE p.builtin = 1 AND p.name = 'master' AND g.name = 'network' AND g.marked = 1;
ALTER TABLE right_grant DROP COLUMN marked;
