-- Remove deprecated referral/affiliate columns from users, vouchers, and voucher_usages.
ALTER TABLE IF EXISTS users DROP COLUMN IF EXISTS referral_code;
ALTER TABLE IF EXISTS users DROP COLUMN IF EXISTS referrer_id;
ALTER TABLE IF EXISTS vouchers DROP COLUMN IF EXISTS affiliate_id;
ALTER TABLE IF EXISTS voucher_usages DROP COLUMN IF EXISTS affiliate_id;
