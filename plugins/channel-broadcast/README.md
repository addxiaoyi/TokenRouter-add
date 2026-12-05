# 公开渠道 PNG 状态播报

`helstare.channels` 是独立的 TokenRouter 插件。管理员可以预览、下载 PNG，并手动发送到 Telegram 群或频道，或 QQ 开放平台群机器人。定时播报默认关闭。

参考 [kiroo92/tr-plugin-community](https://github.com/kiroo92/tr-plugin-community) 的公开渠道播报形式，使用本仓库 SDK 独立实现。插件仅申请 `catalog.read`，通过宿主 KV 保存精简观测和发送记录，通过宿主 secret 字段管理机器人密钥。

## 数据口径

1. 数据来自 `Host.Catalog.Models` 返回的公开模型目录。独享分组再次过滤，按目录顺序展示全部公开分组。预览区可滚动查看长图，下载与发送使用完整 PNG。
2. 窗口成功率直接使用分组的 `availability.availability_rate`。缺失值显示“暂无数据”和灰色色块，`0` 则表示有观测但全部失败。插件不会从请求数量补算缺失比例。
3. 每行色块保留宿主顺序，最多展示最近 48 个时间桶。图中分别标明完整观测窗口、时间桶粒度和首尾标签，`days` 字段按时间桶处理。
4. 最近实测时间来自 `last_checked_at`；目录采集时间仅表示目录读取时间。公开目录未提供延迟、TTFT、缓存命中率时，图片只显示已提供的指标。
5. 刷新失败时，预览保留上次成功的数据、原始采集时间和历史数据标记。发送时必须重新成功读取目录，失败时保留频道原有消息。

启用分组可用性探测并积累观测后，公开目录中的 `availability` 才能为图片提供相应历史记录。若目录省略该字段，请先检查分组探测配置及宿主日志。

## 配置和发送

安装包根目录包含 `plugin.json`、`icon.svg`、`bin/plugin`、`frontend/` 和字体许可。将构建的安装包上传至 TokenRouter 插件管理页，在权限确认中授予 `catalog.read`。

在宿主的插件配置中填写：

- `title`：图片标题，默认 `Helstare`。
- `timezone`：图片时区，默认 `Asia/Shanghai`。
- `channel`：选择定时播报使用的 `telegram` 或 `qq`。管理页手动发送可独立选择平台。
- `bot_token`：Telegram Bot Token，使用宿主加密的 secret 字段。
- `chat_id`：目标群 ID 或 `@频道名`，机器人须具备该位置的发图权限。
- `qq_app_id`、`qq_app_secret`、`qq_group_openid`：使用 QQ 开放平台群机器人应用；AppSecret 由宿主加密保存，群目标填写机器人提供的 `group_openid`，普通 QQ 群号和 OneBot 配置不适用。
- `interval_minutes`：定时播报间隔，默认 60 分钟，范围 5 至 1440 分钟。
- `enabled`：定时播报开关，默认关闭。

管理页同时显示 Telegram 和 QQ 的配置状态。选择手动发送平台后，可点击“配置 Telegram”或“配置 QQ 机器人”直达宿主配置页，填写对应平台的凭据和目标。QQ 机器人须在 QQ 开放平台启用群聊能力并获准向目标群发送消息。保存后返回管理页刷新预览，再确认平台和目标后发送。若目标在确认后发生变更，刷新预览并重新确认。手动选择平台保留定时播报的原有配置；定时播报默认关闭。

Telegram 通过 Bot API 的 `sendPhoto` 发布图片。QQ 通过官方群机器人 API 获取访问令牌、上传 PNG，再发送富媒体消息；QQ 群目标必须使用 `group_openid`，不能填写普通群号，也不兼容 OneBot 协议。QQ 图片上传和群消息权限由 QQ 开放平台应用决定。

QQ 请求使用官方统一域名 `api.bot.qq.com`。主动群消息还受机器人权限、入群状态及平台配额限制，填写凭据后仍须在管理页确认目标和发送结果。协议说明见 [API 调用指南](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/api-call-guide.html)和[群聊富媒体上传](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_files.post.html)。

每次成功发送追加一张图片，保留之前的频道历史。发送前持久化尝试时间；定时任务以该时间计算下次尝试，因此网络结果未知、平台限流和进程重启均不会触发逐分钟重发。发送结果未知时，先检查目标群或频道，再决定是否手动重发。

平台确认发送后，页面显示实际平台、目标和消息编号。若发送记录保存失败，仍返回已确认的消息并单独提示保存问题；管理员可据此检查群消息。目录读取和发送共用 50 秒的取消期限，最终记录保存另留 5 秒。PNG 渲染同步执行，完成后才继续处理取消，宿主仍按 60 秒限制整个调用。

## 构建

后端使用 Go 1.27.3 或更新版本，前端使用 Node.js 和 pnpm。Go SDK 通过相对路径引用本仓库的 `plugin-sdk/go`，Web SDK 通过本地依赖引用 `plugin-sdk/web`。

在本目录执行以下命令，生成 Linux amd64 后端和宿主 IIFE 前端：

```sh
pnpm --dir web install --frozen-lockfile
pnpm --dir web run build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags='-s -w' -o dist/bin/plugin .
```

在 Linux 下将 manifest、图标和字体许可复制到 `dist/`，设置 `bin/plugin` 的可执行权限后打包：

```sh
cp plugin.json icon.svg dist/
mkdir -p dist/fonts
cp fonts/OFL.txt dist/fonts/
chmod 755 dist/bin/plugin
tar -czf helstare.channels-0.1.1-linux-amd64.tar.gz -C dist plugin.json icon.svg bin frontend fonts
```

离线渲染使用相同的 PNG 实现，输入必须是公开目录的完整成功 envelope：

```sh
go run . render public-catalog.json report.png 'Helstare'
```

字体文件 `fonts/CommunityChartSans-Regular.otf` 原样来自参考仓库的 v0.2.10 源码，嵌入插件后端，随附原始 SIL Open Font License 1.1。网站管理页继承宿主字体和主题变量。
