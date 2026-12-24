# 桌面设备授权（helAxis / Magpie / OpenCode）

桌面客户端使用 OAuth 2.0 Device Authorization Grant 风格的配对流程，在浏览器中确认账号和个人分组，再由桌面端安全领取新建的 API Key。设备码只用于轮询，浏览器人工码用于登录后审阅和批准。支持的客户端为 helAxis、Magpie 与 OpenCode；通用路由为 `/api/v1/oauth/device/start`、`/api/v1/oauth/device/status` 与 `/api/v1/oauth/device/authorization`，旧版 `/api/v1/helaxis/device*` 路径兼容保留。

## 设备配对

| 阶段 | 行为 | 结果 |
| --- | --- | --- |
| 发起 | 桌面端调用 `/api/v1/oauth/device/start`，携带 `client_name`（helAxis、Magpie 或 OpenCode） | 返回短期设备码、人工码、站点授权地址、有效期和轮询间隔 |
| 登录确认 | 用户在站点打开授权页（helAxis 为 `/helaxis/authorize`，Magpie 与 OpenCode 为 `/authorize`），登录后提交人工码 | 服务端展示请求客户端、Key 有效期，以及该用户个人可用分组和支持的聊天模型 |
| 选择分组 | 用户确认一个包含兼容聊天模型的个人分组 | Redis 原子记录首个批准决定，重复批准返回已完成状态 |
| 轮询交付 | 桌面端通过设备码轮询 `/api/v1/oauth/device/status` | 服务端一次性交付该分组的 API Key（名称「<client> · <group>」；helAxis 30 天，Magpie 与 OpenCode 365 天）、分组信息及协议地址 |

授权适配器按现有 API Key 生命周期创建凭据，设置所选分组、过期时间与初始余额。服务端不要求用户先到 Key 管理页面手动建 Key，也不在浏览器响应中返回 Key。设备端收到凭据后应保存在桌面端安全存储中。

Redis 保存短期配对状态、设备 capability 所有者和已消费标记。人工码与设备 capability 分开存储。设备码过期后应重新发起配对。轮询消费与 Key 创建按顺序执行，Redis 消费标记先于凭据创建写入，因此创建失败时设备需重新配对。

网站通过现有用户会话、用户模式门禁和面板限流执行分组审阅。批准写入接入操作审计。设备发起与轮询使用失败关闭的 Redis 限流器，Redis 不可用时拒绝请求。

## 协议端点

服务端从 `frontend_url` 和 `api_base_url` 生成授权及客户端协议地址。额外反代部署须将 `/api/v1/oauth/device/start`、`/api/v1/oauth/device/status`、`/api/v1/oauth/device/authorization` 及旧版 `/api/v1/helaxis/device*` 路径转发到应用后端，并保留 `/authorize` 与 `/helaxis/authorize` 的 SPA 路由。

## 验证

HTTP 场景测试覆盖登录审阅、个人分组选择、选定模型可见性、API Key 分组与期限（helAxis 30 天、Magpie 365 天）、一次性交付及重复轮询。部署后应检查站点授权页面和上述路由，再用设备流程完成真实协议调用与 Key 归属核对。
