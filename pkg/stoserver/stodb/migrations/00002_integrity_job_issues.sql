-- +goose Up
-- Existing jobs still have a text report. Read it when structured data is absent.
ALTER TABLE integrity_verification_jobs ADD COLUMN issues_json TEXT;
