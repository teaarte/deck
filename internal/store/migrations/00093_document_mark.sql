-- +goose Up
-- The mark of a revision a marked turn or an untrusted token wrote: where its untrusted text came from, in words and
-- as data. The current revisions of a module marked before keep its mark, so what they give stays marked.
ALTER TABLE document_revision ADD COLUMN untrusted TEXT NOT NULL DEFAULT '';
ALTER TABLE document_revision ADD COLUMN read_from TEXT NOT NULL DEFAULT '';

UPDATE document_revision SET
    untrusted = (SELECT p.untrusted FROM document d JOIN project p ON p.id = d.project_id WHERE d.id = document_revision.document_id),
    read_from = (SELECT p.read_from FROM document d JOIN project p ON p.id = d.project_id WHERE d.id = document_revision.document_id)
WHERE id IN (SELECT r.id FROM document_revision r JOIN document d ON d.id = r.document_id AND r.n = d.current
             JOIN project p ON p.id = d.project_id WHERE p.untrusted != '');

UPDATE document_revision SET
    untrusted = (SELECT p.untrusted FROM document d JOIN project p ON p.workspace_id = d.workspace_id AND p.builtin = 1
                 WHERE d.id = document_revision.document_id),
    read_from = (SELECT p.read_from FROM document d JOIN project p ON p.workspace_id = d.workspace_id AND p.builtin = 1
                 WHERE d.id = document_revision.document_id)
WHERE id IN (SELECT r.id FROM document_revision r JOIN document d ON d.id = r.document_id AND r.n = d.current
             JOIN project p ON p.workspace_id = d.workspace_id AND p.builtin = 1
             WHERE d.project_id IS NULL AND p.untrusted != '');

-- +goose Down
ALTER TABLE document_revision DROP COLUMN read_from;
ALTER TABLE document_revision DROP COLUMN untrusted;
