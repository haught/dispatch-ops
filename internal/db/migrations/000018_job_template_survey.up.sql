-- A job template's survey: typed questions a launcher answers, each setting
-- one extra var (see store.SurveyQuestion). Empty means no survey.
ALTER TABLE job_templates ADD COLUMN survey jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(survey) = 'array');
