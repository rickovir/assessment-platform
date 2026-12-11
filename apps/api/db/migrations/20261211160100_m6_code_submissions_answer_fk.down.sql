-- M6: undo code_submissions_answer_fk
ALTER TABLE code_submissions DROP CONSTRAINT IF EXISTS code_submissions_answer_id_fkey;
