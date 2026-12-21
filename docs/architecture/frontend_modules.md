# 前端模块与依赖

本文说明浏览器应用的目录归属、页面私有模块与共享组件划分、类型所有权、依赖检查和启动约束。控件外观与交互约定见[前端 UI 规范](frontend_ui_conventions.md)，检查命令和验证层次见[开发流程](../operations/development_workflow.md)。

## 章节导航

- [目录归属](#目录归属)：`frontend/src/` 下各一级目录职责。
- [页面私有实现与共享组件](#页面私有实现与共享组件)：跨页面复用组件与各业务页面私有边界。
- [类型所有权与依赖方向](#dependency_ownership)：API 类型归属、允许循环、静态依赖门禁与插件管理页规则。
- [插件页面与共享运行时](#插件页面与共享运行时)：插件菜单、宿主运行时与 Web SDK 构建约定。
- [启动与验证约束](#启动与验证约束)：Vite/TS 配置、启动时序、路由顺序与测试规范。

## 目录归属

以下路径相对 `frontend/src/`。领域内源码、测试和私有辅助实现共同维护，页面入口通过路由组合模块：

| 路径 | 职责 |
| --- | --- |
| `main.ts`、`App.vue` | 安装应用依赖、等待初次导航、组织全局布局和通知 |
| `router/` | 路由分组、守卫安装、导航进度、标题和首次设置跳转 |
| `api/`、`api/admin/` | HTTP 客户端、领域请求与响应类型；管理员专有接口位于 `admin` |
| `stores/` | 认证、应用设置、公告、订阅、支付等跨页面状态 |
| `pluginHost/` | 共享 Vue 运行时、插件资源加载、页面能力与 SDK 控件适配 |
| `views/` | 路由页面及按业务归组的页面私有模块（管理端 `providers/`、`groups/`、`settings/`、`plugins/`、`ops/`、`orders/`、`affiliates/`、`risk-control/`、`mcp/`、`proxies/`，用户端 `payment/`、`keys/`、`helaxis/`，首页 `home/`） |
| `components/common/` | 基础控件与显示组件；表格及其列类型、列顺序逻辑共置于 `table` |
| `components/layout/` | 应用外壳、导航和页面布局 |
| `components/plugin/` | manifest 字段表单、权限展示和配置数值校验，供插件管理与领域表单复用 |
| `components/<业务>/` | 跨页面复用的领域组件（`admin/`、`announcements/`、`auth/`、`charts/`、`creative/`、`Guide/`、`keys/`、`marketplace/`、`ops/`、`payment/`、`provider/`、`requests/`、`team/`、`usage/`、`user/`）；角色权限由路由和 API 决定 |
| `composables/` | 跨页面组合式状态和生命周期逻辑（含表格列持久化、断点共享、剪贴板、步进验证等）；引导步骤与控制器位于 `onboarding` |
| `utils/` | 共用转换、格式化、下载、离线国旗、存储和浏览器辅助；支付纯规则位于 `payment` |
| `i18n/` | 语言目录、错误文案、运营内容翻译和语言切换编排 |
| `types/` | 跨领域 UI 类型和环境声明 |
| `style.css`、`styles/`、`components/icons/` | 全局设计变量、附属样式和统一图标接口 |

## 页面私有实现与共享组件

| 领域 | 页面私有归属 | 共享组件或工具归属 |
| --- | --- | --- |
| 范围切换 | 各列表页按需接入 | `components/common/ScopeSelector.vue`（桌面显示图标+当前范围，窄屏带无障碍名称的图标按钮）；`components/team/ScopeDropdown.vue` 维护个人/团队密钥 URL 状态，MCP 管理页复用同控件切换手工令牌与已授权应用 |
| 导航与模型索引 | 侧栏仅负责渲染 | `components/layout/navigationItems.ts` 唯一定义角色入口、功能开关、自定义菜单和插件菜单，`components/layout/search/` 负责搜索排序；模型广场和全局搜索共用 `utils/marketplaceCatalog.ts` 的分组排序、品牌来源与按模型去重索引（见[全局搜索](frontend_ui_conventions.md#global_search)） |
| 系统设置 | `views/admin/SettingsView.vue` 为入口，`views/admin/settings/` 持领域面板、控制器、草稿、校验与保存编排 | 根页 setup 建领域控制器，bulk 分区共享 `form`；联网搜索持独立草稿按序保存；管理员 API Key 与支付提供商走即时接口；面板隐藏与卸载遵循[设置表单](frontend_ui_conventions.md#settings_form) |
| 提供商 | `views/admin/providers/` 持列表、选择、用量、缓存、创建、编辑和操作（创建与编辑各自独立授权或草稿生命周期） | `components/provider/` 放共享字段与编辑器；模型白名单选择器同时被风控页复用 |
| 支付 | `views/user/payment/` 放私有选择和结账逻辑 | `utils/payment/` 放纯支付规则，`components/payment/` 放用户结账组件，`components/admin/payment/` 放管理端配置、密钥字段和操作 |
| 代理、分组与模型属性 | `views/admin/proxies/`（过期推算与详情弹窗）、`views/admin/groups/`（分组草稿与弹窗） | `components/admin/proxy/`（代理选择器）、`components/admin/group/`（共享分组表单规则）、`components/admin/model-attributes/`（模型属性组件） |
| 运维、系统及其他页面 | `views/admin/{ops,orders,affiliates,risk-control,mcp}/`、`views/user/keys/`、`views/home/` | `components/ops/` 放被请求查询、管理端用量和运维看板复用的错误日志表格与详情弹窗；`components/admin/system/` 放系统版本操作，`components/announcements/` 放公告，`components/auth/` 放验证码 |

模型检测的指纹与 CCTest 面板共用个人 Key 元数据加载器和模型选择器，按当前登录账户读取全部 Key 分页并过滤团队凭据，模型目录按所选 Key 独立读取。指纹采集确认后临时读取凭据直连本站网关；CCTest 只提交 Key ID，由后端校验和取用。切换来源、Key 或账户清空模型并撤销费用确认，过期目录响应不覆盖新选择。父页面在未完成检测离开前确认，批准后释放本地工作；账户变化直接重新挂载。布局与交互边界见[模型检测](../domains/model_quality.md)。

<a id="dependency_ownership"></a>
## 类型所有权与依赖方向

类型归属与循环约定：

- API 记录按领域维护在 `api/*.types.ts` 或 `api/admin/*.types.ts`（含 `settings.types.ts`、`ops.types.ts`、`providers.types.ts`），对应客户端文件导出或透传；已定义在实现文件中的局部类型跟随实现，调用方直接导入实际所有者。
- 公共响应和分页类型位于 `api/common.types.ts`，纯 UI 记录位于 `types/ui.ts`。模型属性常量与类型共置，运行时消费者使用普通 import，仅类型消费者使用 `import type`。
- 允许的类型循环（须用 `import type`，保留 HTTP 字段与可空性）：`api/identity.types.ts` 与 `api/subscriptions.types.ts`（`User`、`UserSubscription`），以及 `api/admin/providers.types.ts` 与 `api/admin/proxies.types.ts`（代理记录、提供商平台与类型）。

静态依赖门禁（`frontend/scripts/check-imports.mjs`）：

- `api/` 不得依赖 `views/`、`components/`、`stores/`、`router/`、`composables/` 或 `pluginHost/`。
- `components/` 不得依赖 `views/` 或 `pluginHost/` 实现；共享 `composables/` 不得依赖组件实现。
- `pluginHost/` 可组合 API、store 和共享组件，不得导入 `views/`。
- 页面私有目录（`views/admin/{plugins,providers,groups,settings,risk-control,ops,orders,affiliates,mcp,proxies}/`、`views/user/{payment,keys}/`、`views/{home,helaxis}/`）仅允许目录内部文件、登记的页面所有者及准确路由入口导入；跨模块测试例外按准确文件与目标登记。

运行时动态依赖与工具边界：

- `i18n/index.ts` 启动时仅加载各语言的 `locales/*/core.ts` 核心词典；管理员会话进入路由前由路由守卫调用 `ensureAdminLocaleMessages()` 按需合并 `locales/*/admin/lazy.ts`，切语言时同步加载对应的延迟词典。发布语言后动态加载 `router/metadata`、`router/index`、`stores/app`、`stores/auth`、`stores/adminSettings`、`stores/plugins` 刷新元数据并派发事件；持久化账户语言时按需加载 `api/client` 串行写入偏好（按语言代次与用户身份）。此动态时序不属 API 向页面依赖例外。
- 共享工具中含响应式缓存与浏览器 I/O，提取纯规则前需先阅读调用方。

插件管理目录 `views/admin/plugins/` 规则：

- 路由入口：`PluginsView.vue`（`/admin/plugins`，`query.view` 区分已安装、可更新、发现）、`PluginDetailView.vue`（`/admin/plugins/:pluginId`，`query.tab` 区分概览、配置、额度、日志、版本）、`PluginSourcesView.vue`（`/admin/plugins/sources`）。
- 历史参数兼容：旧 `?tab=market` 和 `?tab=indexes` 由路由守卫重定向至发现视图和来源页。
- 来源与详情判定：仅当安装记录属于 `query.source` 指定来源时视为已安装；无 `source` 时按安装记录来源读取目录条目，上传和开发目录安装无目录条目。共享字段渲染与权限展示保留在 `components/plugin/`。
- 写操作与表单：管理器按写操作串行触发 step-up，成败后均回读安装与菜单状态，避免将网络错误误判为未写入。配置和额度为详情页独立标签，各自保存并在失败时保留草稿；安装审阅固定索引身份和版本，切换版本清除既有权限确认；更新失败保留目标与恢复诊断。

## 插件页面与共享运行时

- 经验页的排行榜由宿主组件 `ExperienceRankings.vue` 展示，五类榜单与机器人共用服务端采集结果。用量与模型支持今日、本周、本月；邀请、中奖和 XP 保持累计口径。切换选择取消旧请求，较早的响应不能覆盖当前类别，刷新同一选择时保留已显示结果并单独提示失败。个人名次使用已登录接口返回的 `mine`，与前十名列表分开展示。

- 菜单与路由：`stores/plugins.ts` 按账号、角色、语言缓存 UI 描述并每 5 分钟刷新（后台或离线时跳过轮询，恢复可见后按缓存有效期补刷）；侧栏在自定义菜单后追加对应 audience 的插件菜单（沿用 SVG 清洗），标题按插件 ID、audience 和完整静态路径匹配。路径为 `/ext/:pluginId`（普通）和 `/admin/ext/:pluginId`（管理），子路径无开头斜杠，根页面为空字符串。
- 充值与订阅：原生支付启用时，`helstare.partner` 的用户 `subscribe` 页面收进“充值/订阅”的订阅页签，侧栏与全局搜索共用这一个入口。页面按当前用户的插件发现结果挂载，与原生订阅套餐并列展示；插件缺失时保留原生套餐和空态。插件与原生套餐共用 `styles/subscription-pricing.css` 的名称、价格、购买按钮和权益排版，按内容区宽度切换列数。插件的用户订阅页由宿主渲染，套餐、余额、权益与订单仍通过挂载范围的 HostApi 读写插件；购买前显示套餐、有效期及钱包扣款额，取消时不提交购买请求。未确认的购买结果保留原 token 供用户继续核对；购买成功后的账户刷新失败单独提示。原插件地址仍可访问，原生支付关闭时保留插件独立入口，供用户使用余额购买套餐。
- 宿主加载：`pluginHost/` 首次加载前发布共享 Vue 和 SDK，按资源 URL 与完整性摘要复用加载。`views/plugin/PluginPageView.vue` 管当前选择、单次重试和错误边界，每挂载实例提供独立 HostApi 和确认弹窗，退出页面拒绝新调用并取消待确认决定。
- 资源清理：资源保留订阅独立于页面生命周期，登出、禁用和描述变化时仍清理旧资源，详见[插件前端宿主](plugin_system.md#frontend_host)。
- 幸运转盘：`helstare.lottery` 的普通用户首页在插件发现、授权和资源加载后由宿主渲染，通过该挂载实例的 HostApi 读取状态、历史和提交抽奖。插件负责收费、随机开奖和结算；扇区面积按服务端概率分配，转盘按回执停在对应扇区中心，小扇区通过编号对应完整奖项列表。网络结果未确认时以同一 UUID 重试，重新挂载时从当前用户的 pending 历史恢复原 UUID。历史的 `won`、`lost` 表示完成，`settled` 标记可能先于奖金入账，不能单独作为到账依据。`LIMIT_EXCEEDED` 提示核对插件钱包额度，并暂停提交直到用户刷新；其他 429 提示稍后确认原订单。历史读取失败时暂停新抽奖，收到回执后的余额刷新失败单独提示。管理页继续使用插件页面。
- Free 分组监测：`helstare.freewatch` 的用户 `monitor` 页面由宿主渲染，可见时每分钟通过挂载实例的 HostApi 刷新一次，隐藏时释放轮询定时器，返回时立即刷新，卸载时取消请求并移除可见性监听。恢复显示先按实际经过时间推进观测时钟，刷新失败时仍能识别过期结果。24 小时可用率使用插件的完整成功数和总次数；柱条仅表示响应中最近最多 48 次、且处于 24 小时窗口内的检测，等宽柱条代表次数。聊天结果超过三个采集间隔归入待更新，生图结果至少保留 24 小时有效期；过期结果保留检测时间并退出当前成功、失败计数。采集异常和页面刷新失败分别提示，保留已有结果。性能补充接口与插件概览并行读取，按精确模型、探针时间和请求耗时匹配；补充读取失败时单独提示。请求吞吐、观测传输速率和生成速度的口径见[插件运维](../operations/plugin_operations.md#installation)。
- SDK 打包与 Docker 上下文：宿主按源码路径引用本地 Web SDK 类型，Vite 仅将共享错误类和常量映射到运行时源码；生产插件外置 SDK 和 Vue。根目录及 deploy Docker 构建在前端安装依赖前复制 Web SDK 源码，后端编译前复制 Go SDK；独立 `backend/Dockerfile` 同样使用仓库根目录作为构建上下文。

<a id="page_loading"></a>

## 页面加载与后台工作

路由页面保留动态导入。全站链接使用事件委托：鼠标停留 120ms 或键盘聚焦后，在浏览器空闲时预取一个目标；进入页面不会自动下载相邻页面。预取按实际匹配的路由记录去重并串行执行，导航开始或指针离开会取消尚未派发的任务。省流、慢速连接、离线和隐藏标签页不做预取；已经开始的 JavaScript 导入无法取消，权限仍由实际导航的守卫判断。

全局搜索在首次打开时加载，快捷键监听留在轻量的共享状态模块。首次加载也会初始化模型目录并聚焦输入框，后续关闭保留查询和组件实例。顶栏公告按钮只读取未读数量，首次点击后加载列表、正文与 Markdown 解析器；关闭时保留列表实例完成退出动画与详情清理。队列公告弹窗等到队列存在内容后加载，关闭时保留组件完成退出动画与队列推进。`components/common/asyncComponent.ts` 为这些可选面板提供延迟加载提示和失败刷新入口；提示只在对应面板仍被请求时显示，避免关闭面板后遗留通知。

模型广场的分组比较和模型详情内容在打开弹窗时独立加载，详细定价、属性与分组历史保留在这些依赖边界内。模型详情只在显示期间读取所选分组和模型的观测，关闭即释放请求和轮询；分组汇总复用页面窗口。目录计数先显示静态文字，目录返回后再加载翻牌效果；折叠筛选项按需创建，筛选值由页面保留。模型搜索输入即时保留，连续输入停止 120 毫秒后统一执行分组筛选、模型索引和分页重置。模型观测在账户或报价范围变化时立即清理旧值并取消旧请求，替代读取等待同一轮筛选和分页更新完成，只请求最终可见报价。

设置页的领域控制器、草稿、加载和保存编排仍在根页面初始化。较大的标签面板在首次访问时创建，之后保留实例并通过原有显隐控制维护草稿；提供商操作弹窗同样在首次打开后保留，退出动画结束前不卸载。弹窗初始化必须支持首次挂载时已经打开，不能依赖一个不存在的隐藏挂载阶段。

装饰性 WebGL 和物理效果使用 `LazyVisual` 在预留区域接近视口后再下载和创建；首屏主视觉保持直接加载。调用方预留尺寸和静态替代内容，效果加载失败不阻塞正文。共享 `utils/visualActivity.ts` 同时判断视口交集和文档可见性，渲染器在离屏或后台时取消动画帧，恢复可见后沿用现有状态。系统减少动态效果偏好使用静态显示，物理文字停止运动后也会休眠。

控制台和认证布局统一使用带内置渐隐的等高线图片：先显示 SVG，解码后转换为 PNG 供浏览器复用；转换失败时保留 SVG。主题切换替换图片颜色；固定背景通过绘制包含和合成层与滚动内容隔离，不叠加整视口 CSS 遮罩，也不下载 Topography WebGL 模块。布局关闭被不透明底色遮住的环境渐变，模型广场直接使用主题底色，省去重复全屏合成。公开页面的独立视觉效果保留按需加载。固定顶栏、侧栏和表格吸附列使用主题实色表面，搜索触发器与控制台筛选、分段控件保留原有填色并跳过背景模糊采样，未滚动的主视觉顶栏保留透明效果；Firefox 另外关闭组件局部样式、响应式工具类和伪元素的背景模糊采样。

监控长列表和移动表格卡片使用浏览器支持的 `content-visibility` 跳过离屏布局与绘制，保留原有内容与原生查找。桌面用量表格超过 50 行时，以 70% 动态视口高度作为内部滚动上限，再由共享表格测量可见行并保留总行数和行序号；标准 50 行及更短的分页使用原生行，移动端保持文档滚动卡片。查询结果整批替换并以浅层响应式引用保存。模型卡片的只读价格与性能明细在展开时创建，收起后释放。静态计数图标关闭悬停动效时，等到调用方显式启用反馈才注册交互监听与观察器。

启动期 Pinia store（`stores/auth.ts`、`stores/announcements.ts`、`stores/adminSettings.ts`、`stores/app.ts`）直接引用各自领域接口并按需动态导入管理员接口模块，不静态引用 `@/api` 汇总入口，避免访客与普通用户首屏预加载管理端 API。订阅、登录态与插件菜单的自动轮询均在隐藏标签页或离线时跳过后台请求，恢复可见后按各自策略补刷；停止轮询、登出和 Pinia 作用域销毁都会释放监听和定时器。显式刷新仍保留原有强制读取语义，支付完成等调用不受后台轮询节流影响。

## 启动与验证约束

Vite 与 TypeScript 配置：

- 开发、构建和预览命令显式指定 `vite.config.ts`，忽略旧检出目录可能残留的 `vite.config.js`。Node 配置编译产物输出至 `node_modules/.cache/tsconfig-node`，避免在源码旁遮蔽配置。
- Vite 配置中的相对 TS 导入显式写 `.ts` 后缀以兼容原生配置加载；`tsconfig.node.json` 启用 `rewriteRelativeImportExtensions`，编译输出时改写为对应 JS 扩展名。

<a id="public_page_delivery"></a>
### 公开页面的初始内容

1. 标准嵌入式部署的首页、模型广场和接入指南在原始 HTML 中提供对应页面的用途、接入说明和公开导航，访问不依赖登录会话或 JavaScript 执行。首页的 `/` 与 `/home` 共用规范地址 `/`，`/pricing` 共用模型广场的规范地址 `/models`。
2. `/legal/:id` 按请求语言读取当前已发布正文，在应用挂载前提供经过 HTML 转义的 Markdown 文本；Vue 挂载后沿用协议页的正常格式化。不存在的文档返回 404，读取失败返回 503，错误响应不缓存。
3. 原始页面内容和页面元数据按请求生成，保持语言级启动配置缓存不变。公开页面提供独立标题、简介、canonical 和 JSON-LD；账户、后台、插件及未知路径使用 `noindex`。最终 ETag 包含当前正文和元数据。
4. SPA 导航、公开设置刷新和语言切换统一更新浏览器的标题、简介、规范地址、分享标签和结构化数据，切换页面时清理前一页的元数据。公开抓取文件的契约见 [HTTP 接口](../interfaces/http_api.md#public_discovery)。
5. `frontend/public/seo/` 中的公开文章随前端构建发布，独立提供标题、规范地址和可见正文。文章引用模型广场中的当前报价和可用模型；分组准入要求与实际权限规则一致。反向代理保留站长验证信息，页面元数据由应用或文章本身输出。

应用启动顺序：

1. 设置主题和 viewport。
2. 安装 Pinia 并读取注入配置。
3. 完成语言初始化及公开设置语言匹配。
4. 创建浏览器 history 前清理 CLI 导入会话 fragment；安装路由（导航进度在鉴权守卫前安装）和 i18n。
5. 等待初次路由就绪后挂载。

路由与测试约定：

- 路由记录按公开 -> 用户 -> 管理员 -> catch-all 顺序匹配。守卫测试调用实际安装的守卫验证身份、功能开关、首次设置和重定向，不复制判断逻辑。
- 源码测试检查布局或编译期配置时解析模板、脚本和样式结构；接口提交、生命周期和权限行为通过真实组件或实际控制器加接口替身验证。格式化引入的换行与引号变化不作为业务断言，有意义的模板文本空格需保留。
