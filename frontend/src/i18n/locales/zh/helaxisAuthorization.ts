// helaxisAuthorization.ts provides Simplified Chinese labels for the signed-in HelAxis device-consent page.
// The messages explain group selection, account billing scope, expiry recovery, and the website path for deleting the generated key.
export default {
  title: '授权 HelAxis',
  subtitle: '先选择分组，再确认 HelAxis 的调用权限',
  invalidRequest: '授权请求不可用，请返回 HelAxis 重新开始。',
  expiredRequest: '授权请求已过期，请返回 HelAxis 重新开始。',
  completedRequest: '授权请求已经处理，请返回 HelAxis 继续连接。',
  loadFailed: '授权请求加载失败，请检查网络后重试。',
  noGroups: '当前账号没有此设备请求可用的分组，无法授权。',
  noChatGroups: '当前账号的分组没有可供 HelAxis 使用的聊天模型，无法授权。',
  requestedBy: '{client} 正在请求访问 TokenRouter 网关。',
  expiresAt: '请求有效期至 {date}',
  chooseGroup: '选择授权分组',
  groupRate: '分组费率倍率 {rate}x',
  billingNotice: '调用会按该分组的价格和账户限额计费。',
  routingOnlyNotice: '这是路由分组，结算使用其落地计费分组。实际费用以调用和账户策略为准。',
  availableModels: '可用模型 · {count}',
  modelsNotListed: '该分组的模型将由网关策略决定。',
  noChatModels: '该分组没有支持的聊天模型，仅图像、嵌入或空模型分组不能用于 HelAxis。',
  moreModels: '还有 {count} 个模型',
  scopeNotice:
    '授权会创建一枚有效期 30 天的分组 API Key。调用会按该分组现有的价格、倍率和限额计入你的账户。以后可在网站的 API Key 页面删除它，以断开 HelAxis。',
  approve: '确认分组并授权 HelAxis',
  approving: '正在授权…',
  approveFailed: '授权没有完成，请重试或返回 HelAxis 重新开始。',
  approved: '已授权 {group} 分组。',
  returnToHelAxis: '返回 {client} 完成连接。',
}
