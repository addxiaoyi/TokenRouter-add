// helaxisAccount.ts labels account-level desktop grants, quota, and revocation
// feedback in Simplified Chinese. Signed-in users inspect connected devices and
// remove each device credential independently through the shared account page.
export default {
  title: 'HelAxis 账号授权',
  description: '查看已连接的桌面设备、撤销单台设备并了解账号当前额度。',
  loadFailed: '账号授权加载失败，请检查网络后重试。',
  balance: '账号余额',
  activeSubscriptions: '有效订阅',
  subscriptionRemaining: '剩余额度 {amount} {unit} · 到期时间 {date}',
  devices: '已授权桌面设备',
  empty: '当前没有已授权的桌面设备。',
  statusCreated: '{status} · 连接于 {date}',
  permanent: '长期有效，可随时撤销，分组权限变化会立即生效。',
  expiresAt: '有效期至 {date}',
  lastUsed: '最近使用于 {date}',
  revoke: '撤销',
  confirmRevokeTitle: '撤销桌面授权',
  confirmRevoke: '确认移除 {device} 吗？该桌面将立即失去账号访问权限。',
  revoking: '正在撤销…',
  revoked: '已撤销设备 {device} 的授权。',
  revokeFailed: '设备授权撤销失败，请重试或刷新页面。',
}
