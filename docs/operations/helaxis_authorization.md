# helAxis 设备授权

helAxis 桌面端使用 OAuth 2.0 Device Authorization Grant 风格的配对流程，在浏览器中确认账号和个人分组，再由桌面端安全领取新建的 API Key。设备码只用于轮询，浏览器人工码用于登录后审阅和批准。

## 设备配对

| 阶段 | 行为 | 结果 |
| --- | --- | --- |
| 发起 | 桌面端调用 `/api/v1/helaxis/device`，携带固定客户端标识和 SHA-256 challenge | 返回短期设备码、人工码、站点授权地址、有效期和轮询间隔 |
| 登录确认 | 用户在站点打开 `/helaxis/authorize`，登录后提交人工码 | 服务端只展示该用户个人可用分组和支持的聊天模型 |
| 选择分组 | 用户确认一个包含兼容聊天模型的个人分组 | Redis 原子记录首个批准决定，重复批准返回已完成状态 |
| 轮询交付 | 桌面端通过设备码和 challenge verifier 轮询 `/api/v1/helaxis/device/status` | 服务端一次性交付该分组的 30 天 API Key、分组信息及协议地址 |

授权适配器按现有 API Key 生命周期创建凭据，设置所选分组、过期时间与初始余额。服务端不要求用户先到 Key 管理页面手动建 Key，也不在浏览器响应中返回 Key。设备端收到凭据后应保存在桌面端安全存储中。

Redis 保存短期配对状态、设备 capability 所有者和已消费标记。人工码与设备 capability 分开存储，challenge verifier 校验对应的 challenge。设备码过期后应重新发起配对。轮询消费与 Key 创建按顺序执行，Redis 消费标记先于凭据创建写入，因此创建失败时设备需重新配对。

网站通过现有用户会话、用户模式门禁和面板限流执行分组审阅。批准写入接入操作审计。设备发起与轮询使用失败关闭的 Redis 限流器，Redis 不可用时拒绝请求。

## 协议端点

服务端从 `frontend_url` 和 `api_base_url` 生成授权及客户端协议地址。额外反代部署须将 `/api/v1/helaxis/device`、`/api/v1/helaxis/device/status` 和 `/api/v1/helaxis/device/authorization` 转发到应用后端。

## 验证

HTTP 场景测试覆盖登录审阅、个人分组选择、选定模型可见性、API Key 分组与 30 天期限、一次性交付及重复轮询。部署后应检查站点授权页面和上述三个路由，再用设备流程完成真实协议调用与 Key 归属核对。
