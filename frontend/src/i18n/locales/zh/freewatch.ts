// freewatch.ts supplies Chinese labels for timed Free-group observations and
// their collection status. Daily availability uses the plugin's complete counters,
// while recent probe labels explain the response's shorter history and distinguish
// expired observations from currently successful or failed requests.

export default {
  title: 'Free 分组监测',
  description: '逐模型查看探针结果、响应速度和最近 24 小时可用率。',
  loadFailed: '刷新失败，请重试。当前保留上次获取的结果。',
  up: '检测成功',
  down: '检测失败',
  waiting: '待更新',
  stale: '结果已过期',
  unknown: '暂无数据',
  models: '监测模型',
  chat: '聊天模型',
  image: '生图模型',
  enabled: '定时监测已开启，每 {minutes} 分钟一轮',
  disabled: '定时监测已关闭',
  running: '正在检测，结果将自动更新',
  lastRound: '上次成功发现模型：',
  collectionError: '采集异常：',
  freshnessHint: '过期结果归入待更新，不计入当前成功或失败数量。',
  empty: '暂无模型，等待首轮采集。',
  never: '尚未检测',
  noMeasurement: '暂无',
  noSamples: '暂无样本',
  latency: '响应延迟',
  availability: '24 小时可用率',
  samples: '{ok} / {total} 次检测成功',
  recent: '近期检测 · 最多 48 次，仅展示 24 小时内的记录',
  noRecent: '最近 24 小时没有检测记录',
  lastChecked: '最近检测',
}
