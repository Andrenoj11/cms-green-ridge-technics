-- The apply link and posting dates move from the "careers" singleton to each job,
-- so every position can have its own application form.
-- Existing jobs receive the values they were already using. Draft and published
-- data get the same values, so a published job stays "published" (not "changed").
-- The careers row is kept: an older image can still read it after a rollback.
UPDATE entries
SET draft = json_set(draft,
      '$.applyUrl',     (SELECT json_extract(COALESCE(c.published, c.draft), '$.applyUrl')     FROM entries c WHERE c.collection = 'careers' ORDER BY c.id LIMIT 1),
      '$.datePosted',   (SELECT json_extract(COALESCE(c.published, c.draft), '$.datePosted')   FROM entries c WHERE c.collection = 'careers' ORDER BY c.id LIMIT 1),
      '$.validThrough', (SELECT json_extract(COALESCE(c.published, c.draft), '$.validThrough') FROM entries c WHERE c.collection = 'careers' ORDER BY c.id LIMIT 1)),
    published = CASE WHEN published IS NULL THEN NULL ELSE json_set(published,
      '$.applyUrl',     (SELECT json_extract(COALESCE(c.published, c.draft), '$.applyUrl')     FROM entries c WHERE c.collection = 'careers' ORDER BY c.id LIMIT 1),
      '$.datePosted',   (SELECT json_extract(COALESCE(c.published, c.draft), '$.datePosted')   FROM entries c WHERE c.collection = 'careers' ORDER BY c.id LIMIT 1),
      '$.validThrough', (SELECT json_extract(COALESCE(c.published, c.draft), '$.validThrough') FROM entries c WHERE c.collection = 'careers' ORDER BY c.id LIMIT 1)) END
WHERE collection = 'jobs'
  AND EXISTS (SELECT 1 FROM entries c WHERE c.collection = 'careers');
