# 桌面设备授权（helAxis / Magpie / OpenCode）

桌面客户端使用 OAuth 2.0 Device Authorization Grant 风格的配对流程，在浏览器中审阅账号范围并批准，再由桌面端安全领取专属 API Key。helAxis 账号授权长期有效，分组和订阅权限在每次网关请求时重新核对。设备码只用于轮询，浏览器人工码用于登录后审阅和批准。Magpie 和 OpenCode 保持用户选择单个分组的流程与既有期限。通用路由为 `/api/v1/oauth/device/start`、`/api/v1/oauth/device/status` 与 `/api/v1/oauth/device/authorization`，旧版 `/api/v1/helaxis/device*` 路径兼容保留。

## 设备配对

| 阶段 | 行为 | 结果 |
| --- | --- | --- |
| 发起 | 桌面端调用 `/api/v1/oauth/device/start`，携带 `client_name`（helAxis、Magpie 或 OpenCode） | 返回短期设备码、人工码、站点授权地址、有效期和轮询间隔 |
| 登录审阅 | 用户在站点打开授权页（helAxis 为 `/helaxis/authorize`，Magpie 与 OpenCode 为 `/authorize`），登录后提交人工码 | 服务端展示请求客户端、授权范围，以及账号当前个人分组和兼容聊天模型 |
| 批准 | 用户同意 helAxis 账号范围，或为 Magpie/OpenCode 选择一个可用个人分组 | Redis 原子记录首个批准决定，重复批准返回已完成状态 |
| 轮询交付 | 桌面端通过设备码轮询 `/api/v1/oauth/device/status` | 服务端一次性交付设备专属 Key、当前可用分组与模型前缀，以及协议地址。helAxis Key 不设置到期时间 |

授权适配器按现有 API Key 生命周期创建凭据。helAxis 为每台设备创建独立的账号范围复合 Key，`group_id` 与 `expires_at` 为空。每个网关认证都会从数据库重新读取凭据、用户、个人分组绑定限制和当前指定订阅范围，再构造本次请求的 `g<ID>` 模型前缀映射。因此分组权限被移除或凭据被撤销后，后续请求不能复用旧权限。浏览器审批响应不包含 API Key，只有设备轮询可收到凭据。设备端把 Key 保存在桌面安全存储，并使用 `/api/v1/helaxis/account/groups` 获取更新后的模型目录。网站的 HelAxis 账号页面可分别撤销设备，并展示账号余额和有效订阅。

Redis 保存短期配对状态、设备 capability 所有者和已消费标记。人工码与设备 capability 分开存储。设备码过期后应重新发起配对。轮询消费与 Key 创建按顺序执行，Redis 消费标记先于凭据创建写入，因此创建失败时设备需重新配对。

网站通过现有用户会话、用户模式门禁和面板限流执行分组审阅。批准写入接入操作审计。设备发起与轮询使用失败关闭的 Redis 限流器，Redis 不可用时拒绝请求。

## 协议端点

服务端从 `frontend_url` 和 `api_base_url` 生成授权及客户端协议地址。额外反代部署须将 `/api/v1/oauth/device/start`、`/api/v1/oauth/device/status`、`/api/v1/oauth/device/authorization` 及旧版 `/api/v1/helaxis/device*` 路径转发到应用后端，并保留 `/authorize` 与 `/helaxis/authorize` 的 SPA 路由。

## 验证

HTTP 场景测试覆盖登录审阅、账号范围批准、实时分组与模型目录、永久设备 Key、额度读取、管理列表不暴露凭据、权限变化和撤销，以及 Magpie 的 365 天单组兼容流程。部署后应检查站点授权页和账号管理页，再用设备完成真实模型调用并核对 Key 的当前权限与结算身份。
