CREATE UNIQUE INDEX business_lines_company_active_name_key
    ON business_lines (company_id, lower(name))
    WHERE state = 'active';
