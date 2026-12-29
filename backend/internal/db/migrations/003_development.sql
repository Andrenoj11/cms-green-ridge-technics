-- The development site (Vercel) and the production site each get their own copy.
-- dev is what the development site shows; published stays what production shows.
-- published_position is the order on production; position is the working order,
-- which the development site follows.
ALTER TABLE entries ADD COLUMN dev TEXT;
ALTER TABLE entries ADD COLUMN dev_slug TEXT;
ALTER TABLE entries ADD COLUMN dev_at TEXT;
ALTER TABLE entries ADD COLUMN published_position INTEGER;
-- Both sites start out identical. Drafts stay hidden on both.
UPDATE entries SET dev = published, dev_slug = published_slug, dev_at = published_at, published_position = position
WHERE published IS NOT NULL;
