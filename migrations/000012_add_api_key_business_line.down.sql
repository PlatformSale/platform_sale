ALTER TABLE api_keys
    DROP CONSTRAINT api_keys_business_line_fkey,
    DROP COLUMN business_line_id;
