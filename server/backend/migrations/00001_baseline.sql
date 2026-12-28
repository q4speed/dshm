-- +goose Up
-- Establish a version checkpoint without introducing business tables.
SELECT 1;

-- +goose Down
SELECT 1;
