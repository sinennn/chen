-- Migration: users may only upload voice notes into their own folder
-- (`<auth.uid()>/...`). Previously any authenticated user could write to any
-- path in the bucket, including other users' folders.

DROP POLICY IF EXISTS "Authenticated uploads for voice notes" ON storage.objects;

CREATE POLICY "Authenticated uploads for voice notes"
ON storage.objects
FOR INSERT
TO authenticated
WITH CHECK (
    bucket_id = 'voice-notes'
    AND (storage.foldername(name))[1] = auth.uid()::text
);
