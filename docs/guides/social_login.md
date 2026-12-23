# Telegram、Discord、Gitee、GitLab、Microsoft、Feishu 和 Alipay 登录配置

TokenRouter 的「系统设置 → 身份认证」提供 Telegram、Discord、Gitee、GitLab、Microsoft、Feishu、Alipay 独立配置卡片。用户可在登录页使用这些入口，也可在个人资料页绑定或解绑账号。

## 需要准备的内容

1. Telegram：BotFather 中一个机器人的 **Login Widget Client ID 和 Client Secret**。这里使用 Telegram 登录专用凭据，不能用 Bot API Token 代替 Client Secret。
2. Discord：Developer Portal 中一个应用的 **OAuth2 Client ID 和 Client Secret**。不需要 Bot Token 或服务器管理员权限。
3. Gitee：账号「设置 → 第三方应用」中一个应用的 **Client ID 和 Client Secret**。
4. GitLab：账号或群组设置中一个应用的 **Application ID 和 Secret**。
5. Microsoft：Entra ID 应用注册的 **Application (client) ID 和 client secret**。
6. Feishu：开放平台应用的 **App ID 和 App Secret**。
7. Alipay：开放平台应用的 **应用 ID（app_id）和应用 RSA 私钥**。私钥填入卡片的 Client Secret 字段，支持 PEM 或无头 base64。
8. 当前站点的公网 HTTPS 地址。后台卡片显示完整回调地址，可直接复制；密钥只填写到后台，不放入前端构建变量或聊天记录。

回调地址留空时，后端采用发起授权请求的公网 API 来源。一般同域部署的地址为：

```text
https://你的现有站点域名/api/v1/auth/oauth/telegram/callback
https://你的现有站点域名/api/v1/auth/oauth/discord/callback
https://你的现有站点域名/api/v1/auth/oauth/gitee/callback
https://你的现有站点域名/api/v1/auth/oauth/gitlab/callback
https://你的现有站点域名/api/v1/auth/oauth/microsoft/callback
https://你的现有站点域名/api/v1/auth/oauth/feishu/callback
https://你的现有站点域名/api/v1/auth/oauth/alipay/callback
```

平台登记的是这些后端地址。`/auth/telegram/callback`、`/auth/discord/callback`、`/auth/gitee/callback`、`/auth/gitlab/callback`、`/auth/microsoft/callback`、`/auth/feishu/callback` 和 `/auth/alipay/callback` 是浏览器完成页面，不填进平台的回调配置。

## Telegram

1. 打开 Telegram 的 [BotFather](https://t.me/BotFather)，进入机器人管理 mini app，选择机器人并打开 **Login Widget**。
2. 在 **Redirect URIs** 填写后台卡片显示的完整回调地址，在 **Trusted Origins** 填写网站来源（例如 `https://shop.example`）。域名、路径和尾部斜杠须与实际请求一致。填写后离开并重新打开 Login Widget，确认两项均已保存。
3. 取得登录用 Client ID 和 Client Secret，签名算法保留 **RS256**。
4. 在 TokenRouter 的 Telegram 卡片填写凭据，启用后保存。回调地址可留空沿用当前站点；使用独立 API 域名或特殊反向代理路径时，填写与平台登记完全一致的后端地址。
5. 在未登录窗口点击 Telegram 登录。首次使用会进入创建本地账号或验证已有账号的流程；已有绑定则进入登录，开启的本地 TOTP 仍须完成。

授权范围为 `openid profile`。TokenRouter 使用授权码、S256 PKCE 和 nonce，并校验 ID Token 的签名、签发者、受众、有效期和稳定 `sub`。不请求电话号码或发送消息权限。完整平台说明见 [Telegram Login](https://core.telegram.org/bots/telegram-login)。

## Discord

1. 打开 [Discord Developer Portal](https://discord.com/developers/applications)，创建或选择应用。
2. 在 **OAuth2** 页面取得 Client ID 和 Client Secret，将后台显示的 Discord 完整回调地址加入 **Redirects** 并保存。
3. 将凭据填写到 TokenRouter 的 Discord 卡片，启用后保存。
4. 从未登录窗口发起 Discord 登录，检查授权页面只请求账号资料和邮箱。个人资料页可单独验证绑定和解绑。

授权范围固定为 `identify email`，使用授权码和 S256 PKCE。账号归属以 Discord 用户 ID 为准，已验证邮箱只作为注册填写建议，不自动合并同邮箱账号。完整协议见 [Discord OAuth2](https://docs.discord.com/developers/topics/oauth2)。

## Gitee

1. 打开 Gitee「设置 → 第三方应用」（https://gitee.com/oauth/applications），创建应用。
2. 应用回调地址填写后台卡片显示的 Gitee 完整回调地址（例如 `https://api.example.com/api/v1/auth/oauth/gitee/callback`），权限只勾选 `user_info`。
3. 将 Client ID 和 Client Secret 填写到 TokenRouter 的 Gitee 卡片，启用后保存。回调地址可留空沿用当前站点；使用独立 API 域名或特殊反向代理路径时，填写与平台登记完全一致的后端地址。
4. 从未登录窗口发起 Gitee 登录。首次使用会进入创建本地账号或验证已有账号的流程；已有绑定则进入登录，开启的本地 TOTP 仍须完成。个人资料页可单独验证绑定和解绑。

授权范围固定为 `user_info`，使用授权码流程（Gitee 未公开 PKCE 支持，本实现不发送 PKCE 参数；token 交换以表单提交 Client ID 和 Client Secret）。账号归属以 Gitee 数字用户 ID 为准。Gitee 公开邮箱没有已验证标记，TokenRouter 不采用它自动填充或合并账号，首次注册按站点邮箱政策填写并验证本地邮箱。完整协议见 [Gitee OAuth2](https://gitee.com/api/v5/oauth_doc)。

## GitLab

1. 打开 GitLab「Preferences → Applications」（或群组/实例的应用设置），创建应用，回调地址填写后台卡片显示的 GitLab 完整回调地址，权限勾选 `openid`、`profile`、`email`。
2. 将 Application ID 和 Secret 填写到 TokenRouter 的 GitLab 卡片，启用后保存。回调地址可留空沿用当前站点；使用独立 API 域名时填写与平台登记完全一致的后端地址。
3. 从未登录窗口发起 GitLab 登录，检查首次使用进入创建本地账号或验证已有账号的流程。个人资料页可单独验证绑定和解绑。

授权范围固定为 `openid profile email`，使用授权码和 S256 PKCE，token 交换以 Basic 方式提交客户端凭据。账号归属以 userinfo 的数字 `sub` 为准；邮箱仅在 GitLab 标记 `email_verified` 时作为注册填写建议，不自动合并同邮箱账号。完整协议见 [GitLab OAuth2](https://docs.gitlab.com/api/oauth2/)。

## Microsoft

1. 打开 Microsoft Entra 管理中心「应用注册」，新建注册，受支持的帐户类型选择与使用人群一致的范围（本实现走 `common` 端点，个人 Microsoft 帐户与组织帐户均可），重定向 URI 选择 Web 并填写后台卡片显示的 Microsoft 完整回调地址。
2. 在「证书和密码」创建 client secret，将 Application (client) ID 和 secret 值填写到 TokenRouter 的 Microsoft 卡片，启用后保存。secret 过期前需在平台轮换并更新卡片。
3. 从未登录窗口发起 Microsoft 登录，检查首次使用进入创建本地账号或验证已有账号的流程。个人资料页可单独验证绑定和解绑。

授权范围固定为 `openid profile email`，使用授权码和 S256 PKCE，token 交换以请求体提交 Client ID 和 Client Secret。账号归属以 Graph userinfo 的 `sub` 为准。Microsoft 不返回邮箱验证标记，TokenRouter 不采用其邮箱或邮箱形态的 `preferred_username` 自动填充或合并账号，首次注册按站点邮箱政策填写并验证本地邮箱。

## Feishu

1. 打开飞书开放平台，创建企业自建应用，在「安全设置」中将后台卡片显示的 Feishu 完整回调地址加入重定向 URL。
2. 将 App ID 和 App Secret 填写到 TokenRouter 的 Feishu 卡片（App ID 填 Client ID），启用后保存。应用须已发布并对目标用户可用，否则授权页会拒绝未授权用户。
3. 从未登录窗口发起 Feishu 登录，检查首次使用进入创建本地账号或验证已有账号的流程。个人资料页可单独验证绑定和解绑。

授权使用授权码和 S256 PKCE，不请求 scope；token 交换以 JSON 请求体提交 client_id、client_secret、code、redirect_uri 和 code_verifier。账号归属以用户信息接口返回的 `open_id` 为准，邮箱不作为填写建议。

## Alipay

1. 打开支付宝开放平台，创建网页/移动应用，开通「获取会员信息」等登录所需能力，在应用的授权回调地址中填写后台卡片显示的 Alipay 完整回调地址。
2. 按平台要求生成 RSA2 密钥对，将应用公钥上传到开放平台；应用 ID 填入 TokenRouter 的 Alipay 卡片 Client ID，应用私钥（PEM 或无头 base64）填入 Client Secret，启用后保存。私钥只保存在服务端，不要放入前端或聊天记录。
3. 从未登录窗口发起 Alipay 登录，检查授权页请求 `auth_user` 范围，首次使用进入创建本地账号或验证已有账号的流程。个人资料页可单独验证绑定和解绑。

授权页使用 `app_id`、`scope=auth_user`、`redirect_uri` 和 `state` 参数，回调以 `auth_code` 返回授权码，不使用 PKCE。后端以 RSA2 签名调用 `openapi.alipay.com/gateway.do` 的 `alipay.system.oauth.token` 换取 access token，再调用 `alipay.user.info.share` 读取资料。账号归属以返回的数字 `user_id` 为准，昵称和头像仅作资料建议。

## 部署与验收

1. 前后端一同更新，启动时执行迁移 `322_social_login_providers.sql`、`328_gitee_login_provider.sql` 与 `330_social_login_providers_more.sql`。先备份数据库；产生新身份后，回退旧二进制不保证能识别这些身份。
2. HTTPS 反向代理须保留公网 Host，并按站点既有可信代理规则传递 HTTPS 信息。Cookie 的域和路径需覆盖开始授权、回调与 pending 请求；拆分域名时应通过同一浏览器 API 来源代理这些路径。
3. 后端须能访问 `oauth.telegram.org`、`discord.com`、`gitee.com`、`gitlab.com`、`login.microsoftonline.com`、`graph.microsoft.com`、`accounts.feishu.cn`、`open.feishu.cn`、`openauth.alipay.com`、`openapi.alipay.com` 的授权、token、JWKS、用户或网关接口。浏览器须能访问各平台的授权页。平台授权页面要求 HTTPS，本机开发例外不代表平台一定接受该回调。
4. 验证首次注册、已有绑定登录、登录后绑定、身份已属他人时拒绝绑定、TOTP、解绑最后一个登录方式时拒绝，以及退出后旧回调不能继续完成。
5. 验证后台保存后密钥输入框清空、显示“已配置”，再次留空保存仍可登录。关闭渠道后隐藏新登录入口，已有绑定记录继续显示。

启用前缺凭据会拒绝保存；授权失败不会发放本地登录令牌。Telegram、Gitee、Microsoft、Feishu 与 Alipay 均不提供可信邮箱（GitLab 仅在标记已验证时提供填写建议），若站点启用了注册邮箱验证，需要先配置可用 SMTP。各渠道均沿用站点的注册开关、邀请与邮箱政策；当前没有独立的社交登录首次绑定赠送配置。

## 常见故障

- `redirect_uri` 不匹配：对比平台登记地址和后台卡片显示值，检查 `https`、域名、端口、路径与尾部斜杠。
- 授权返回提示会话过期：使用同一浏览器窗口重新发起，检查 Cookie、反向代理 Host 和 HTTPS 识别；授权状态有效期为 10 分钟。
- Telegram 身份验证失败：检查 Client ID、Login Widget 专用 Secret、RS256 设置、服务器时钟和 JWKS 出站访问。
- Discord `invalid_issuer`：授权回调应含 `iss=https://discord.com`，代理不得移除 query 参数。
- Alipay 授权或换 token 失败：检查回调地址登记、应用公钥与卡片私钥是否配对、签名类型是否为 RSA2，以及服务器时钟是否准确（网关时间戳按东八区生成）。
- Feishu 授权被拒：检查应用是否已发布、目标用户是否在应用可用范围内、重定向 URL 是否与卡片回调完全一致。
- 新账号需要邮箱验证但收不到邮件：先验证站点 SMTP 实际投递，再重试注册。外部账号绑定已有用户时必须提供本地账号证明。
