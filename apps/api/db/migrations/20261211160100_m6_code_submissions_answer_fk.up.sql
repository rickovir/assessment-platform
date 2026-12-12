-- M6: code_submissions.answer_id now references M5's answers, which exist
-- from 20261211160002_m5_answers.
ALTER TABLE code_submissions
  ADD CONSTRAINT code_submissions_answer_id_fkey FOREIGN KEY (answer_id) REFERENCES answers (id) ON DELETE CASCADE;
