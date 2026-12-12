-- Restore referral/affiliate columns if rolling back.
ALTER TABLE IF EXISTS users ADD COLUMN IF NOT EXISTS referral_code varchar(50);
ALTER TABLE IF EXISTS users ADD COLUMN IF EXISTS referrer_id uuid;
ALTER TABLE IF EXISTS vouchers ADD COLUMN IF NOT EXISTS affiliate_id uuid;
ALTER TABLE IF EXISTS voucher_usages ADD COLUMN IF NOT EXISTS affiliate_id uuid;
