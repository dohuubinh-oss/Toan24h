export function isVipEnabled(): boolean {
  return process.env.NEXT_PUBLIC_ENABLE_VIP === 'true'
}
