-- Training data consent user preference: whether the user's request data may
-- be used for model training. Defaults to true; users can turn it off.
ALTER TABLE users ADD COLUMN IF NOT EXISTS training_data_consent BOOLEAN NOT NULL DEFAULT true;
