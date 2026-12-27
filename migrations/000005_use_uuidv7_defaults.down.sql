ALTER TABLE companies
    ALTER COLUMN id SET DEFAULT gen_random_uuid();

ALTER TABLE users
    ALTER COLUMN id SET DEFAULT gen_random_uuid();
