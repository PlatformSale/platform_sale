ALTER TABLE api_keys
    ADD COLUMN business_line_id uuid NULL,
    ADD CONSTRAINT api_keys_business_line_fkey
        FOREIGN KEY (business_line_id, company_id)
        REFERENCES business_lines (id, company_id)
        ON DELETE CASCADE;
