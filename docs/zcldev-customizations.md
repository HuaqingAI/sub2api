# zcldev 本地定制功能清单

本清单用于将上游 [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api) 的新版本 tag 合并到 `zcldev` 时，检查本地定制功能是否保留。以后升级提示词只需引用本文并指定目标版本，无须重新列出全部提交 SHA。

- 首次整理日期：2026-11-17。
- 初始核对基准：`zcldev` 的 `194516c655ff0a673ec1996f673078715cc1bed3`，已合并上游 `v0.2.21`；后续升级结果见下方升级验证记录。
- 本文覆盖下表七个提交，归为五项功能；其他本地差异仍需对照升级前分支检查。
- SHA 用于追溯来源。升级验收以升级前的有效行为、本文约定及后续修订为准；保留提交历史本身不能证明功能正常。

## 提交与功能对应

| 功能 | 来源提交 | 说明 |
|---|---|---|
| C01：Request ID 查询 | `75f793819a58eff510d3d1e2419dc0fe031516c3` | 使用记录查询、参数转发及错误表列显示 |
| C02：可配置关闭等待时间 | `0afb8e3b1a73b8888ab165ddd4199f0953a5e0f7` | `SHUTDOWN_TIMEOUT` |
| C03：账号批量更新与模型映射 | `0a6b226d2deb2ef74573ab77155b16bbffa8ce9e` | 追加、替换别名、保留白名单及逐账号结果 |
| C04：账号报错数量统计 | `9c6e71f3d6cc22cabcaa3931e5985d408c25bd7b` | 统计接口、堆叠图及筛选联动 |
| C05：Mihomo 检测与邮件 | `737447039a7a56edfd0ff6a1e730825d31541ff7` | 原节点与业务入口独立检测、出口展示、任务及邮件 |
| C05：配置与展示完善 | `6899dd1a873500dfdcbe926b6afd6ce2b0e01da1` | 支持任意节点配置、配置回填和相关校验 |
| C05：有效期与地理位置完善 | `194516c655ff0a673ec1996f673078715cc1bed3` | 有效期调整为 1 小时，地理位置取自原节点 |

`9c6e71f3d` 虽然标题为“升级sub2api 0.2.17”，实际主要新增 C04；完整上游版本合并在它之前的 merge 提交 `17591e49e` 中。上述七个提交不是连续的纯定制区间，单独摘取它们不会自动带入中间的上游升级和合并适配。

## 升级原则

1. 记录升级前 `zcldev` 的 HEAD，并建立备份引用；核对上游仓库和目标 tag 后，将该 tag merge 到现有 `zcldev`。
2. 对照升级前最终代码保留本地定制。发生冲突或上游接口重构时，在新结构中适配功能，同时保留上游有效修复。
3. 同一功能的后续修订优先于早期实现。尤其 C05 必须保留三次提交叠加后的行为，避免恢复硬编码节点或旧的 15 分钟有效期。
4. 上游已提供等效实现时，可以整合使用；需记录对应关系，并验证本地约定的行为。本文路径允许随重构更新。
5. 除文本冲突外，还需检查 API、统计口径、数据库迁移、依赖注入、生成代码、缓存与前端交互的兼容性。
6. 升级后逐项记录验证结果、跳过原因和待确认问题；新增或修改定制时，同步更新本文。

## C01：使用记录 Request ID 查询

### 必须保留

- 管理端使用记录的用量、错误请求两个 tab 支持 Request ID 筛选，输入去除首尾空格；排行榜不显示该筛选。
- 用量及错误查询全链路传递 `request_id`。错误查询的 `/admin/ops/errors` 和 `/admin/ops/request-errors` 均读取并转发此字段，保持按请求 ID 精确匹配的语义。
- 错误表提供独立 Request ID 列，由列设置控制。共享 Ops 错误表未指定可见列时，保持原默认布局；用量表的 Request ID 默认隐藏，可手动开启。
- 保持列设置及已有持久化行为。`request_id` 与上游另有的 `upstream_request_id` 应分别处理。
- C04 的账号报错图表使用同一个 Request ID 筛选，页面与统计接口保持联动。
- 快速分页返回 `total_is_lower_bound` 时显示总数下界，翻页保留 Request ID 筛选。精确总数返回后取消下界提示。

### 关键位置与验证

- 前端：[`UsageFilters.vue`](../frontend/src/components/admin/usage/UsageFilters.vue)、[`UsageView.vue`](../frontend/src/views/admin/UsageView.vue)、[`OpsErrorLogTable.vue`](../frontend/src/views/admin/ops/components/OpsErrorLogTable.vue)、[`usage.ts`](../frontend/src/api/admin/usage.ts)、[`ops.ts`](../frontend/src/api/admin/ops.ts)。
- 后端：[`ops_handler.go`](../backend/internal/handler/admin/ops_handler.go)、[`ops_repo.go`](../backend/internal/repository/ops_repo.go)。原提交主要补入口及转发，查询基础在其父版本已存在。
- 自动测试：[`ops_error_handler_test.go`](../backend/internal/handler/admin/ops_error_handler_test.go) 的 `TestOpsErrorHandler_ForwardsRequestIDFilter`；[`UsageView.spec.ts`](../frontend/src/views/admin/__tests__/UsageView.spec.ts) 的筛选转发及列设置测试；[`OpsErrorLogTable.spec.ts`](../frontend/src/views/admin/ops/components/__tests__/OpsErrorLogTable.spec.ts) 的独立列测试。
- 人工验收：使用已知 Request ID 在用量、错误两个 tab 查询，检查请求参数和结果；开启、关闭对应列，刷新页面确认设置行为。

## C02：可配置关闭等待时间

### 必须保留

- 环境变量 `SHUTDOWN_TIMEOUT` 接受 Go duration 格式，例如 `300s`、`1m30s`，允许首尾空白。
- 未设置或仅空白时默认 **5 秒**；格式错误、零值和负值回退为 **5 秒**，非空非法值记录日志。
- 从 v0.2.32 起，非空 `SHUTDOWN_TIMEOUT` 优先于上游秒数配置，支持不足一秒的时长。未设置或仅空白时沿用 `server.shutdown_timeout_seconds`（可由 `SERVER_SHUTDOWN_TIMEOUT_SECONDS` 设置，默认 5 秒）。非空但非法时即使配置了其他秒数也回退 5 秒。
- 该时长用于完整停服时 HTTP server `Shutdown` 的 context deadline，日志输出实际采用的等待上限。蓝绿重载使用独立的 `server.graceful_reload_timeout_seconds`，重载期间收到整机停服信号后改用停服等待时长。
- Unix 监督进程的强制退出计时需覆盖停服前的排空时间、请求等待（预算至少按 5 秒计算）和 15 秒清理余量，合计至少 30 秒。
- 部署时，容器或进程管理器的终止宽限期需与关闭等待时间配合；此变量本身只控制应用侧等待时间。

### 关键位置与验证

- [`config.go`](../backend/internal/config/config.go) 中的 `ServerConfig.ShutdownTimeout` 和 `GetServerShutdownHardTimeout` 共用解析逻辑。[`main.go`](../backend/cmd/server/main.go) 中的 `shutdownServer` 处理完整停服和蓝绿切换。
- [`main_test.go`](../backend/cmd/server/main_test.go) 的 `TestParseShutdownTimeout` 覆盖空白、组合时长、毫秒、优先级和非法值日志。[`shutdown_test.go`](../backend/cmd/server/shutdown_test.go) 的 `TestShutdownServer_DurationOverrideLimitsInflightHTTP` 使用 `unit` 标签验证在途请求。[监督进程计时测试](../backend/internal/config/config_test.go) 覆盖排空、清理余量和极大值防溢出。
- 人工验收：在隔离环境分别设置有效值、非法值并触发正常关闭，检查日志及实际等待行为。

## C03：账号批量更新与模型映射

### 必须保留

- handler、service、repository 及前端 API 全链路传递 `model_mapping_mode`，保持下表三种模式的区别。

| API 模式 | 行为 |
|---|---|
| `append` | 按账号补入原映射中不存在的源模型；已有同源映射优先，冲突不覆盖。前端模型映射编辑默认使用此模式。 |
| `replace_mappings` | 替换别名映射，逐账号保留 `source == target` 的模型白名单；空对象可以只清空别名。前端“替换”操作使用此模式并要求确认。 |
| `replace` | 兼容整个 `model_mapping` 替换行为，保持与“仅替换别名”的区别。 |

- 校验模式、映射对象及源/目标模型格式，保留通配符规则：别名的源模型允许末尾单个 `*`（含全匹配 `*`），目标模型及 identity 白名单使用精确模型名。`append` 拒绝空映射；前端不完整映射不能误触发清空操作。
- `replace_mappings` 拒绝传入白名单 identity 行。新别名与账号原白名单同名，或原白名单格式不规范时，在写入前拒绝并报告相关账号和模型。
- 对依赖默认映射且未显式设置映射的 Antigravity、Grok、Gemini Google One OAuth 账号，`append` 拒绝隐式替换其默认模型范围。
- 追加或仅替换别名时，仓库逐账号锁定、校验并更新 JSONB，保留 credentials 的其他键。纯追加且无新增时不修改记录、不产生 scheduler outbox；同批有其他字段更新时，仍须完成那些更新。
- 追加模式返回逐账号新增、相同、冲突及未变化统计；显式映射操作展示逐账号成功/失败结果，结果页保留到用户关闭。后续绑定组等步骤失败时，仍保留已完成的追加统计。
- 普通白名单编辑保留完整映射提交方式；白名单留空可通过空对象表达支持所有模型。
- “同步上游模型”使用基准账号获取模型：选中账号模式取首个选择账号，筛选模式取预览基准账号。同步写入批量草稿，再以追加方式保存；失败不改草稿，丢弃未保存同步内容前需确认。
- Ollama Cloud 保存期定价校验按所选模式的最终映射执行：追加时检查保留的旧映射且忽略未生效的冲突目标，仅替换别名时检查保留的白名单，清空别名和完整替换仍保持各自语义；同时修改 `base_url` 时保留上游多协议 `api_base_urls` 同步。
- 批量编辑时，追加、同步追加和仅替换别名都保留 `extra.allowed_models`。完整替换白名单时，仅当确认全部目标属于 Ollama Cloud 或 TypeSafe 才清除该旧字段。仅确认全为 Ollama Cloud 时显式提交三个协议的地址。筛选模式以明确的平台条件为准，不能从预览第一页或页面勾选项推断整批平台。

### 关键位置与验证

- 前端：[`BulkEditAccountModal.vue`](../frontend/src/components/account/BulkEditAccountModal.vue)、[`ModelWhitelistSelector.vue`](../frontend/src/components/account/ModelWhitelistSelector.vue)、[`AccountsView.vue`](../frontend/src/views/admin/AccountsView.vue)、[`accounts.ts`](../frontend/src/api/admin/accounts.ts)。
- 后端：[`account_handler.go`](../backend/internal/handler/admin/account_handler.go)、[`admin_account.go`](../backend/internal/service/admin_account.go)、[`admin_service.go`](../backend/internal/service/admin_service.go)、[`account_service.go`](../backend/internal/service/account_service.go)、[`account_repo.go`](../backend/internal/repository/account_repo.go)。升级需同时检查输入结构、JSONB 更新和 scheduler outbox。
- 自动测试：[`account_handler_mixed_channel_test.go`](../backend/internal/handler/admin/account_handler_mixed_channel_test.go) 的 `TestBulkUpdatePassesModelMappingMode`；[`account_repo_model_mapping_test.go`](../backend/internal/repository/account_repo_model_mapping_test.go) 的追加、无变化、其他字段更新、默认映射保护及保白名单替换测试。
- service 测试需 `unit` tag：[`admin_service_bulk_update_test.go`](../backend/internal/service/admin_service_bulk_update_test.go) 的 `TestAdminServiceBulkUpdateAccountsModelMappingMode`、`TestAdminServiceBulkUpdateKeepsMappingStatsWhenGroupBindingFails`。
- Ollama 交界回归：[`admin_account_mapping_pricing_test.go`](../backend/internal/service/admin_account_mapping_pricing_test.go) 的 `TestAdminBulkUpdateOllamaPricingUsesEffectiveModelMapping`；真实 PostgreSQL 的 `TestBulkUpdate_OllamaBaseURLWithModelMappingModes` 验证追加/替换别名与多协议地址同步共存。
- OpenAI 交界回归：真实 PostgreSQL 的 `TestBulkUpdate_OpenAITierWithModelMappingModes` 验证追加、替换别名、清空别名与 `base_url`/计费档位设置共存；地址变更时清理未显式重传的设置，地址不变或显式传值时保留，并检查其他凭据、白名单、追加统计及无变化时的 outbox 行为。
- 视频读取桥接交界回归：真实 PostgreSQL 的 `TestBulkUpdate_VideoBridgeWithModelMappingModes` 验证追加、替换别名、清空别名、完整替换与视频开关的启用、禁用、清除及旧键清除共存；检查 canonical/legacy/nested 配置、其他凭据、白名单、统计、无变化及 outbox 行为。
- 调度缓存兼容回归需 `unit` tag：[`scheduler_cache_write_unit_test.go`](../backend/internal/repository/scheduler_cache_write_unit_test.go) 的 `TestSchedulerCacheWriteAccountIDsMappingOnlyUpdateRefreshesRouting`，验证仅模型映射改变时，追加、替换别名和清空别名均刷新热快照与完整账号；相同映射重复写入不推进 revision。
- 数据库集成测试需 `integration` tag：[`account_repo_integration_test.go`](../backend/internal/repository/account_repo_integration_test.go) 中 `TestAccountRepoSuite` 的 `TestBulkUpdate_AppendModelMappingPerAccount`、`TestBulkUpdate_ReplaceMappingsKeepsEachWhitelist`。
- 前端测试：[`BulkEditAccountModal.spec.ts`](../frontend/src/components/account/__tests__/BulkEditAccountModal.spec.ts)、[`AccountsView.bulkEdit.spec.ts`](../frontend/src/views/admin/__tests__/AccountsView.bulkEdit.spec.ts)。
- 人工验收：选择白名单及别名各不相同的多个账号，分别验证追加、冲突、替换确认、清空别名、其他字段同时更新、同步草稿及逐账号结果。

## C04：账号报错数量统计

### 必须保留

- 管理端 `GET /api/v1/admin/ops/account-error-distribution` 按账号和用户侧错误类别返回数量，包含 `accounts[].account_id/account_name/total/categories`。
- 与错误列表共用筛选解析、SQL 条件和 `MapUserErrorCategory` 分类。统计满足条件的 `ops_error_logs` 记录数，即 `COUNT(*)`，排除没有账号 ID 的记录。
- 保持客户端可见错误口径，适配上游对该共享口径的后续修订；避免将已恢复成功的上游尝试计入用户报错。当前共享口径包含 `cyber_policy` 的流式 200 错误特例。
- v0.2.32 把请求阶段的 `claude_safeguard` 和 `cyber_policy` 同归 `cyber`。两者仍受列表的共享状态码条件约束，HTTP 200 特例只适用于 `cyber_policy`。仓库测试 `TestGetAccountErrorBreakdownFiltersRequestIDAndMergesCyberTypes` 覆盖精确 Request ID、分类筛选与合并。
- 后端按总量降序、同量按账号 ID 升序返回。前端按类别数量合计排序，同量按显示名排序；空账号名回退为 `#账号ID`，未知类别归入 `other`。
- 使用记录页保留按账号、按错误类别堆叠的“账号报错数量”柱状图，支持加载态、空态、横向滚动、总数提示和中英文文案。
- 初次加载、应用或重置筛选、刷新时更新图表。请求使用 `view: 'all'`，联动日期、用户、API Key、账号、分组、Request ID、模型、错误阶段、错误类别和状态码。
- 日期转换保持与页面查询一致；用请求序号避免旧响应覆盖新筛选结果。加载失败时清空统计并结束当前加载态。
- 接口继续受管理员权限及 Ops 监控启用检查约束。

### 关键位置与验证

- 后端：[`ops_handler.go`](../backend/internal/handler/admin/ops_handler.go)、[`ops_repo.go`](../backend/internal/repository/ops_repo.go)、[`ops_models.go`](../backend/internal/service/ops_models.go)、[`ops_port.go`](../backend/internal/service/ops_port.go)、[`ops_service.go`](../backend/internal/service/ops_service.go)、[`admin.go`](../backend/internal/server/routes/admin.go)。升级时保持接口、实现及 mock 一致。
- 前端：[`ops.ts`](../frontend/src/api/admin/ops.ts)、[`AccountErrorDistributionChart.vue`](../frontend/src/components/charts/AccountErrorDistributionChart.vue)、[`UsageView.vue`](../frontend/src/views/admin/UsageView.vue)。
- 自动测试：[`ops_error_handler_test.go`](../backend/internal/handler/admin/ops_error_handler_test.go) 的 `TestOpsErrorHandler_ForwardsAccountErrorBreakdownFilters`；[`ops_repo_account_error_breakdown_test.go`](../backend/internal/repository/ops_repo_account_error_breakdown_test.go) 的 `TestGetAccountErrorBreakdownGroupsCategoriesByAccount`；[`AccountErrorDistributionChart.spec.ts`](../frontend/src/components/charts/__tests__/AccountErrorDistributionChart.spec.ts)；[`UsageView.spec.ts`](../frontend/src/views/admin/__tests__/UsageView.spec.ts) 的账号报错分布测试。
- 人工验收：在固定时间范围及筛选条件下核对图表与错误明细，覆盖无数据、已删除账号名称回退、快速连续筛选和接口失败场景。

## C05：Mihomo 原节点、业务入口检测与邮件通知

本项以三次来源提交叠加后的实现为准。部署配置、扩容示例及完整验收步骤见 [`mihomo-proxy-monitoring.md`](mihomo-proxy-monitoring.md)。

### 检测与展示

- 独立展示原节点状态、当前新连接出口、业务入口状态。原节点检测固定走原节点 SOCKS 端口；业务检测走账号实际使用的代理端口，允许 Mihomo fallback。
- 原节点故障但备用可用时，原节点仍显示故障，业务入口可用，`success` 仍为 false；告警以原节点状态为依据。
- 同轮读取本 Pod 的 Mihomo 控制器 `127.0.0.1:9090`。出口表示检测时的新连接首选节点；控制器不可达、组不匹配或切换中时保持相应未知/切换状态，不影响已独立完成的连通性判定。
- Mihomo 连通性探测使用独立连接执行 `HEAD https://cp.cloudflare.com/generate_204`，要求 204、不跟随重定向并正常校验 TLS。质量检测也走原节点，结果与三列状态独立。
- 健康结果有效期为 **1 小时**，前后端及中英文文案一致；三列按各自时间判断过期，并提供检测时间和执行实例。缓存拒绝旧配置或旧检测轮次覆盖新结果。
- 原节点连通性成功后，通过同一原节点端口获取 IP 和地理位置，与业务检测并行，超时不超过单次探测超时。查询失败、超时或部分字段缺失不改变健康和告警；新检测不沿用旧位置，也不用备用位置代替原节点。

### 配置与持久化

- 支持任意原节点名、检测端口和 fallback 组，无须为增加节点修改源码。保留中文及内部空格支持；名称与 Mihomo 配置精确对应。
- 启用时三个字段一起填写，去除首尾空白后名称和组名各不超过 100 个 UTF-8 字节；端口为 1～65535，且与业务端口不同，业务地址限 loopback。
- 检测地址固定为 `socks5h://127.0.0.1:<检测端口>`。编辑回填已有配置，部分更新保留未提交字段，切回普通代理并保存时清空三项配置。
- 账户继续绑定业务代理记录。Mihomo 负责 fallback，sub2api 负责检测、展示和通知；保持账户绑定和代理管理状态。
- 保留 [`251_proxy_test_tasks.sql`](../backend/migrations/251_proxy_test_tasks.sql) 的代理字段、任务及目标表，以及 Ent schema、生成代码、DTO、导入导出和 Wire 接线。与上游新迁移合并时，检查迁移编号及已有数据库的升级路径。
- sub2api 与 Mihomo 需共享 loopback 网络命名空间，当前部署为同一 Pod；实际监听器、fallback 组及 SMTP 配置按部署文档维护。保存通过后仍需验证实际组配置和监听器绑定。

### 定时任务、邮件与并发

- 保留任务增删改、五段 Cron、时区、启停、立即执行和发送测试邮件。每任务支持 1～20 个代理、1～10 个收件人，失败阈值 1～20，探测超时 3～30 秒；启用需配置 SMTP，并验证组合运行预算。
- 同一代理只能属于一个启用任务。原节点连续故障达到阈值后按收件人汇总发送；持续故障不重复通知已成功接收的人，失败收件人在后续节点仍故障的周期重试。
- 定时检测确认恢复后清除故障周期，下次故障重新告警。配置错误、内部取消等未知状态不作为节点故障发信。
- 只有定时执行更新正式告警周期。立即执行和行内手动检测只刷新结果，不累计或清除正式周期；测试邮件也不改变正式周期。
- 任务和通知进度持久化到 PostgreSQL。执行、任务编辑和代理配置修改共用会话级 advisory lock；多 Pod 时由拿锁实例检测其本地 sidecar，避免重复执行。
- 真实探测配置变更会重置故障周期；仅名称等展示信息修改不重置。缓存通过配置版本及采样 ID 保护整轮结果，质量检测写入保持已有三列采样。
- 每轮整体最多运行 5 分钟，网络、SMTP 及取消清理有时间上限，重启只补一轮到期任务。保留通知进度与配置版本保护；SMTP 接受后、进度持久化前退出仍可能导致下轮重复邮件。
- 从 v0.2.32 起，[`wire.go`](../backend/cmd/server/wire.go) 在 `AppLifecycle.StopBackground` 阶段停止 `ProxyTestTaskRunnerService`。重载时旧进程停止扫描并取消在途检测，最终清理等后台任务退出后再关闭 Redis 和数据库。新增工作进程仍使用原有会话锁和到期时间复核。

### 关键位置与验证

- 后端实现：[`proxy_health.go`](../backend/internal/service/proxy_health.go)、[`admin_proxy.go`](../backend/internal/service/admin_proxy.go)、[`admin_proxy_monitoring.go`](../backend/internal/service/admin_proxy_monitoring.go)、[`proxy_test_task_service.go`](../backend/internal/service/proxy_test_task_service.go)、[`proxy_test_task_runner_service.go`](../backend/internal/service/proxy_test_task_runner_service.go)、[`proxy_test_task_email.go`](../backend/internal/service/proxy_test_task_email.go)、[`proxy_test_task_repo.go`](../backend/internal/repository/proxy_test_task_repo.go)。
- 前端实现：[`ProxiesView.vue`](../frontend/src/views/admin/ProxiesView.vue)、[`ProxyHealthCell.vue`](../frontend/src/components/admin/proxy/ProxyHealthCell.vue)、[`ProxyNodeTestConfig.vue`](../frontend/src/components/admin/proxy/ProxyNodeTestConfig.vue)、[`ProxyTestTasksPanel.vue`](../frontend/src/components/admin/proxy/ProxyTestTasksPanel.vue)。
- 常规 Go 测试：[`proxy_health_test.go`](../backend/internal/service/proxy_health_test.go)、[`proxy_test_task_service_test.go`](../backend/internal/service/proxy_test_task_service_test.go)、[`proxy_test_task_email_test.go`](../backend/internal/service/proxy_test_task_email_test.go)、[`proxy_test_task_repo_test.go`](../backend/internal/repository/proxy_test_task_repo_test.go)、[`proxy_health_cache_test.go`](../backend/internal/repository/proxy_health_cache_test.go)。重点覆盖原节点失败但备用可用、位置查询失败及并行、1 小时过期、配置版本与缓存原子写入、故障周期、收件人重试、手动操作隔离、并发和取消。
- `unit` tag 测试：[`admin_proxy_monitoring_test.go`](../backend/internal/service/admin_proxy_monitoring_test.go)、[`proxy_monitoring_postgres_test.go`](../backend/internal/repository/proxy_monitoring_postgres_test.go)。
- PostgreSQL 测试：[`proxy_test_task_postgres_test.go`](../backend/internal/repository/proxy_test_task_postgres_test.go) 使用 `PROXY_TASK_TEST_DSN`；代理元数据往返测试使用 `SCOPED_ADMIN_TEST_DSN`。两者均需独立测试库，未配置时会跳过。
- 前端测试：[`ProxyHealthCell.spec.ts`](../frontend/src/components/admin/proxy/__tests__/ProxyHealthCell.spec.ts)、[`ProxyNodeTestConfig.spec.ts`](../frontend/src/components/admin/proxy/__tests__/ProxyNodeTestConfig.spec.ts)、[`ProxyTestTasksPanel.spec.ts`](../frontend/src/components/admin/proxy/__tests__/ProxyTestTasksPanel.spec.ts)、[`ProxiesView.monitoring.spec.ts`](../frontend/src/views/admin/__tests__/ProxiesView.monitoring.spec.ts)。
- 人工验收：按部署文档在隔离环境验证原节点实际链路故障、备用接管、控制器异常、定时告警与恢复、失败收件人重试、自定义节点增改、重启和配置变更、原节点地理位置来源及 1 小时有效期。

## 升级验证记录

优先运行以上各项的相关测试，再按变更范围完成仓库 CI 检查。Go 的 `unit`、`integration` tag 分别对应 `backend/Makefile` 的 `test-unit`、`test-integration`；前端可使用 `pnpm --dir frontend exec vitest run <测试文件路径>` 指定上述测试，并执行 `lint:check` 和 `typecheck`。根目录 `make test-frontend-critical` 仅运行其列出的子集，不能代替全部本地定制回归。

下表每次升级填写一次，可保存在当次升级提交说明或升级记录中。数据库、Mihomo 或 SMTP 测试若缺少环境，应明确记录跳过，避免将静态检查或无冲突合并视为完整验收。

| 检查项 | 结果 / 证据 / 待确认问题 |
|---|---|
| 目标上游 tag、升级前 HEAD、备份引用 | 2026-11-17：上游 `v0.2.22` = `b0fa9f3e6eeab1968a53e1289b69daa4bb40ca2b`；升级前 HEAD = `194516c655ff0a673ec1996f673078715cc1bed3`；备份分支 `backup/zcldev-before-v0.2.22-20261117`；通过双亲 merge 合并。 |
| C01：查询参数、精确匹配及列设置 | 实现与升级前一致；核对输入 trim、两个错误入口及用量转发、SQL 精确匹配、独立 Request ID 列、默认隐藏及持久化。相关 handler/repository 回归通过；与 C04 共 24 项前端测试通过。 |
| C02：配置解析、默认值及关闭流程接入 | 实现与升级前一致；`TestParseShutdownTimeout` 及 server 测试通过；静态确认解析结果接入 `context.WithTimeout` 和 `Server.Shutdown`，非法非空值记录日志。真实在途请求下 SIGTERM 验收仍待隔离运行环境确认。 |
| C03：三种映射模式、白名单、结果页及同步草稿 | handler/service/repository/API 链路、逐账号锁及 JSONB/outbox、三种模式、默认映射保护和前端交互全部保留；前端 115 项通过，repository unit 及真实 PostgreSQL 两个指定集成子用例通过，0 skip。保留上游新增的直通账号模型过滤开关与 identity 白名单通配符校验；别名源模型的有效通配符规则不变。 |
| C04：统计口径、筛选联动及图表 | 实现与升级前一致；核对共用 SQL/筛选/分类、`COUNT(*)`、客户端可见错误口径、`cyber_policy` 特例、排序与显示回退、筛选联动、防旧响应及失败清空。相关 handler/repository 回归通过；前端结果见 C01。 |
| C05：配置、三列状态、位置、任务、邮件及持久化 | Mihomo 探测、配置、缓存、导入导出与任务核心实现保留；三列状态、原节点位置、1 小时有效期、手动操作隔离及收件人重试已核对并回归。前端 36 项通过；真实 PostgreSQL 4 项通过，0 skip，覆盖元数据往返、任务 CRUD/手动周期隔离、并发唯一性、编辑与执行串行及取消释放锁。真实 Mihomo/SMTP 验收见待确认项。 |
| 上游等效实现整合、其他本地差异及兼容性变化 | 五项定制无需由上游实现替代；同时保留上游有效改动。对比升级前相对 `v0.2.21` 的全部 107 个差异文件，除 Wire 清理参数、版本号及本文记录的检查修正外，定制补丁保留。Ent 285 个文件与相同参数隔离生成结果一致；Wire diff 为空；原有未提交清单及其 `.gitignore` 白名单一并纳入版本管理。 |
| 自动测试、人工验收、跳过项目及原因 | 前端定制回归 175 项、CI 关键回归 599 项通过，lint/typecheck/build 通过；后端 Linux/Windows 嵌入前端构建及版本显示通过。后端 unit 最终复验 61 个测试包通过、0 失败，lint 为 `0 issues`；详细覆盖及跳过原因见下方。数据库 integration 仅运行与本地映射相关的两个子用例，并未运行完整 integration 套件。 |

### v0.2.22 冲突及兼容性处理

- 唯一文本冲突为 `backend/cmd/server/wire_gen.go` 的 `provideCleanup` 实参：同时保留上游 `usageBillingLaneCombiner` 和本地 `proxyTestTaskRunnerService`；两者的创建、Provider 和停止逻辑均保留，Wire 生成结果一致。
- 上游新增两个 `251_group_*` 迁移，与本地 `251_proxy_test_tasks.sql` 前缀相同。迁移器按完整文件名和 checksum 管理，三者修改不同表；保留已部署的本地文件名及内容，不重编号。原版 PostgreSQL/Redis 集成 harness 已成功执行包含三者的全部迁移；已有库将按完整文件名补跑缺失项。
- 上游 tag 内 `VERSION` 仍为 `0.2.21`，本次将其修正为 `0.2.22`；源码版本解析脚本及嵌入前端构建后的 `server -version` 均返回 `0.2.22`。Go 版本要求随上游升级至 `1.27.4`。
- 全量检查发现原有本地代码的 lint 问题：显式忽略 `strings.Builder.WriteString` 永远为 nil 的错误、错误文本以小写开头、移除未使用的旧质量判断辅助函数；不改变探测和通知逻辑。代理列表搜索测试的预期同步为既有的 `unknown/unknown/not_applicable` 状态。
- 基准与上游共有的 Ollama stale callback 用例在 Windows 粗时钟下连续两次 `time.Now()+5s` 可能相同，使 fixture 没有产生它要验证的新代际；原用例重复 10 次均失败。将测试中的新 reset 设为已保存 reset 加 1 秒后，相关 15 个测试重复 10 次全部通过，生产限流逻辑保持不变。
- 另一个基准与上游共有的目录协议测试使用 `time.Now().UnixNano()` 生成场景地址，粗时钟下会复用缓存键；原用例重复 20 次有 15 次失败。改用递增场景编号并在测试结束清理缓存键后，相关 CommandCode/catalog 测试重复 20 次全部通过，生产目录缓存和协议路由逻辑保持不变。

### v0.2.22 验证范围与待确认项

- 前端定制回归包括 UsageView、OpsErrorLogTable、账号错误图表、BulkEditAccountModal、ModelWhitelistSelector、AccountsView.bulkEdit、ProxyHealthCell、ProxyNodeTestConfig、ProxyTestTasksPanel、ProxiesView.monitoring，共 10 个文件、175 项；另运行根 Makefile 指定的 31 个 CI 关键文件、599 项。
- 后端使用 Go 1.27.4。Windows 全量 unit 首轮的符号链接权限及缺少 `sh` 问题，已使用同版本 Go 交叉编译的 Linux 测试二进制在 WSL 补验：sysutil 全部通过；repository unit 包含子项共 1249 PASS、0 FAIL、0 SKIP，两个专用 DSN 均指向临时 PostgreSQL。测试容器及其数据卷已清理。
- 最终 Windows 全量 unit 复验的 61 个测试包通过，包含子项共 28317 PASS、0 FAIL、46 SKIP；另有 50 个包没有测试文件。明确排除上面已在 Linux 补验的四个环境限制测试，命令为 `go test -json -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`。46 个既有条件跳过主要涉及外部凭据、独立数据库/Redis DSN 和平台权限；其中 C05 的 4 个数据库测试已单独真实执行并通过，其余被跳过的外部环境用例不在本次通过声明范围内。
- 最终 `golangci-lint v2.14.0 run --timeout=30m ./...` 为 `0 issues`；Wire diff、Ent 隔离重新生成比较和 `git diff --check` 均通过。最终生产代码已在 Linux/amd64（`CGO_ENABLED=0`）构建并执行 `-version`，显示 `0.2.22`；此前 Windows 嵌入前端构建及版本校验也通过。
- 实际控制器组名、原节点监听器与账户业务端口绑定、原节点断链后备用接管、真实 SMTP 告警/恢复/收件人重试、重启与多 Pod 行为，仍需按部署文档在隔离部署中验收。本次没有运行生产探测或投递真实通知。
- 管理页面的真实数据比对、浏览器刷新后的列配置、连续筛选与故障注入，以及在途请求下关闭等待时间和容器终止宽限期，仍需实机验收；本次证据为代码核对、组件回归和独立数据库测试。
- 未自动修改历史账号配置。若部署中存在 identity 白名单使用 `*` 的无效记录，应改用精确模型名或合法的别名源通配符。
- 本次本机验证日志与升级前未提交文件快照保存在 `.git/zcldev-upgrade-v0.2.22/`，不进入仓库历史；本文保存可随提交查阅的验收结论。

### v0.2.23 合并与定制核对（2026-11-19）

- 目标仓库：`https://github.com/Wei-Shaw/sub2api.git`。`v0.2.23` 为 annotated tag，tag 对象为 `ce19a640eab5c4b5ef1827c7c1fcfce49569411a`，解引用提交为 `5af9afb588c4b014b3df9db7d4073af1f8ae01b6`。
- 升级前 `zcldev` HEAD：`3bba29d4d161bee6ed1a97893f8ebe882e135f9d`，工作区干净；备份分支：`backup/zcldev-before-v0.2.23-20261119`。使用 `git merge --no-ff --no-commit v0.2.23` 合并，通过验证后创建双亲 merge 提交。
- 本次没有文本冲突，也未发现需调整定制实现的语义冲突。对照升级前相对 `v0.2.22` 的全部 **111 个差异文件**，自动合并没有改动其中任何文件；随后仅主动更新内嵌版本号及本文升级记录。代码、测试、部署相关配置及 `.gitignore` 白名单均保留。
- 上游 tag 的 `backend/cmd/server/VERSION` 仍为 `0.2.22`；本地合并后不处于该 tag 的精确 checkout，版本解析会回退到此文件，因此将其修正为 `0.2.23`。
- 五项定制均继续使用原有效实现，无需由上游等效实现替代；上游 GPT-6.2 Sol/Astra、Ultra Fast 定价、缓存 TTL 用量/计费修复及流式空闲切换等改动全部保留。共享 `useModelWhitelist` 只增加新模型预设，不改变本地批量映射规则。

| 定制项 | 核对与验证结果 |
|---|---|
| C01：Request ID | 输入 trim、用量及两个错误入口转发、精确匹配、独立列、默认可见性、列设置持久化及与 C04 联动均保留。相关 handler/repository 测试通过；与 C04 共 3 个前端文件、24 项通过。 |
| C02：关闭等待时间 | 代码与升级前一致；`TestParseShutdownTimeout` 通过，覆盖默认值、空白、合法时长、非法值、零与负数。核对有效结果接入 `context.WithTimeout` 和 `Server.Shutdown`，非法非空值记录日志。 |
| C03：批量映射 | 三种模式、源通配符与 identity 校验、默认映射保护、逐账号 JSONB 锁和 outbox、保留各自白名单、无变化及其他字段更新、逐账号统计和失败结果、同步草稿与替换确认均保留。handler/service 测试通过；前端定制 3 文件、115 项通过，共享 composable 另 26 项通过；真实 PostgreSQL 两个指定集成子用例通过，0 skip。 |
| C04：账号报错统计 | API/权限、共享筛选与 SQL、`COUNT(*)`、排除空账号、客户端可见错误及 `cyber_policy` 特例、分类排序和名称回退均保留。页面日期/筛选联动、请求序号保护、失败清空、加载及空态已核对；handler/repository 与前端测试通过。 |
| C05：Mihomo 与邮件 | 任意节点配置、三列状态、原节点 IP/位置、1 小时有效期、缓存版本、独立探测、任务预算、手动周期隔离、告警及收件人重试、会话锁、导入导出和绑定关系均保留。前端 4 文件、36 项通过；真实 PostgreSQL 4 项通过，0 skip，覆盖元数据往返、迁移幂等、任务 CRUD、并发唯一性、编辑/执行串行、取消释放锁及手动周期隔离。 |

### v0.2.23 迁移、生成代码与验证范围

- 本地 `251_proxy_test_tasks.sql` 的文件名及内容保持不变；上游新增 `252_channel_pricing_ultrafast_multiplier.sql` 只修改渠道价格表，与本地迁移无冲突。原版 repository integration harness 在临时 PostgreSQL 18.1 / Redis 8.4 中成功执行全部 **306 个 SQL 迁移**。额外通过上游两个 Ultra Fast 定价集成测试，验证迁移可重复执行、保留原配置及新倍率 CRUD/非法值回滚；连同 C03 共 4 个目标用例，0 fail、0 skip。
- Ent schema/生成代码、Wire 声明/生成代码及依赖文件相对升级前均无变化，无须重新生成；保留上一轮已验证一致的本地接线与停止逻辑。
- 前端定制回归共 **175 项通过**；根 Makefile 指定的 31 个 CI 关键文件 **599 项通过**，额外上游变更的 3 个文件 **50 项通过**。`lint:check`、`typecheck`、生产 `build` 均通过。C03 共享 composable 的 26 项已包含于 599 项，不重复计数。
- Linux 完整 repository unit：711 个顶层测试、含子项 **1249 PASS，0 FAIL，0 SKIP**，包括 C05 的 4 项真实 PostgreSQL 测试及 Windows 缺少 `sh` 的 PgDumper 用例。Linux sysutil 的 3 个顶层及 9 个子用例全部通过，补验 Windows 符号链接权限受限场景。
- Windows 全量 unit 的 **61 个测试包通过**，含子项 **29678 PASS，0 FAIL，46 SKIP**；另 50 个包无测试文件。使用 Go 1.27.4，命令为 `go test -json -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`，显式排除的四项已由上述 Linux 测试补验。46 项既有条件跳过涉及独立数据库/Redis、外部凭据、平台权限、仅生产历史数据或本地插件包；其中 repository 的 20 项已在 Linux 完整 unit 中真实执行并通过，其余条件跳过不在通过声明范围内，详细原因见本次 `backend-unit-summary.json`。
- Windows/amd64 与 Linux/amd64（`CGO_ENABLED=0`）均通过 `go build -tags embed -trimpath`，包含本次前端生产构建；两平台实际执行 `server -version` 均显示 **0.2.23**，源码版本解析脚本也返回 `0.2.23`。
- 与 CI 同版本的 `golangci-lint v2.14.0`（Go 1.27.4）检查为 **0 issues**。部署安全、Gateway 环境变量、运行资源、Caddy 缓存及 simple mode 五个 shell 检查通过；检查使用隔离副本将文本转换为 LF，避免 Windows `.gitattributes` 导出的 CRLF 影响逐行匹配，未修改实际部署文件。
- 数据库测试容器及其匿名卷均已清理，原有容器保留。未运行完整 `-tags=integration ./...`；本次真实数据库验证范围仅为上述指定用例及完整 repository unit。

### v0.2.23 待实机确认项

- 真实 Mihomo 监听器、控制器组名及账户业务端口绑定、原节点断链后 fallback 接管、真实 SMTP 告警/恢复/失败收件人重试、重启和多 Pod 行为仍需隔离部署验收；本次没有运行生产探测或投递真实通知。
- 管理页面真实数据与错误明细比对、浏览器刷新后的列设置、快速连续筛选与接口故障，以及真实多账号模型映射操作仍需实机验收。
- 在途请求下的 SIGTERM 关闭行为、`SHUTDOWN_TIMEOUT` 与容器终止宽限期仍需运行环境确认；未自动修改历史账号或部署配置。
- 本次验证日志、差异文件 blob 核对、隔离数据库说明及执行脚本保存在 `.git/zcldev-upgrade-v0.2.23/`；本文记录可随提交查阅的结果。

### v0.2.24 合并与定制核对（2026-11-24）

- 目标仓库：`https://github.com/Wei-Shaw/sub2api.git`。已从 `upstream` 获取并核对 annotated tag `v0.2.24`，tag 对象为 `7515db6dc56c2a6120dfb7abed70ef089ebc1457`，解引用提交为 `5c2982a81b46e2142d0143d2f83c1ce9c4da1d24`。
- 升级前 `zcldev` HEAD：`e07d5d7fe11e6ecd5b9892feaba281ab3f005546`，工作区干净；备份分支：`backup/zcldev-before-v0.2.24-20261124`。使用 `git merge --no-ff --no-commit v0.2.24` 合并，验证完成后创建双亲 merge 提交。
- 没有文本冲突；逐项核对后也没有需要额外修复的语义冲突。升级前相对 `v0.2.23` 的 **111 个本地差异文件**全部纳入核对。添加本次记录前，除主动更新的内嵌版本号外，另外 **110 个文件的定制增删行**相对新上游完整保留；其中 38 个前端文件也单独核对一致。部署配置、Mihomo 文档、`.gitignore` 白名单及清单以外的本地修订均保留。
- 五项定制继续使用升级前的有效实现，无须由上游等效实现替代。合并同时保留上游重复请求字段校验、OAuth 凭据轮换保护、模型映射与路由修复、调度缓存优化、统计口径和前端交互改进。

| 定制项 | 核对与验证结果 |
|---|---|
| C01：Request ID | 保留输入 trim、两个 tab 与用量/错误 API 全链路转发、SQL 精确匹配、独立列、默认可见性、列设置及与 C04 联动。handler/repository 回归通过；与 C04 共 3 个前端文件、24 项通过。 |
| C02：关闭等待时间 | `main.go` 与基准一致；`TestParseShutdownTimeout` 通过，覆盖空白、合法组合时长、非法值及非正值。有效结果仍用于 `context.WithTimeout` 和 `Server.Shutdown`，非法非空值记录日志，默认 5 秒。 |
| C03：批量映射 | 三种模式、白名单保留、源通配符及 identity 校验、默认映射保护、逐账号 JSONB 锁/outbox、冲突和无变化统计、其他字段更新、失败结果、替换确认及基准账号同步草稿完整保留。handler/service/repository 回归通过；3 个前端文件、126 项通过，共享 composable 的 26 项另包含于 CI 关键回归；真实 PostgreSQL 两个指定集成子用例通过，0 skip。 |
| C04：账号报错统计 | 保留权限与 Ops 开关、共享筛选和 SQL、`COUNT(*)`、非空账号限制、客户端可见错误及 `cyber_policy` 特例、分类排序和名称回退。页面日期/筛选联动、旧响应保护、失败清空、加载与空态保留；handler/repository 和前端回归通过。上游平均 Tokens/秒加权计算使用独立统计路径。 |
| C05：Mihomo 与邮件 | 任意节点配置、三列独立状态、原节点 IP/位置、1 小时有效期、缓存配置/采样版本、独立连接探测、任务预算、手动/定时周期隔离、收件人重试、会话锁、导入导出及账户绑定完整保留。4 个前端文件、36 项通过；4 项真实 PostgreSQL 测试通过，0 skip，覆盖元数据往返、迁移幂等、CRUD、并发唯一性、配置编辑/执行串行和取消释放锁。 |

### v0.2.24 自动合并与兼容性处理

- `BulkEditAccountModal.vue` 及其测试自动合并了上游透传模型过滤修复：只有勾选独立修改开关时才提交过滤配置，单独修改透传启停时保留各账号原过滤设置。本地追加/替换别名、白名单保护及同步草稿逻辑保留；新增的 11 项上游测试与本地测试共同通过。
- `AccountsView.vue` 的上游用量缓存刷新与手动 Token 刷新提示独立合入，没有改变本地选中/筛选范围和基准账号逻辑；中英文定制文案与新增上游文案同时保留。
- `account_repo.go` 的上游变化位于独立 OAuth 凭据条件更新路径，保留 OpenAI 轮换保护及 Grok 兼容；本地批量映射补丁与升级前一致。上游调度缓存只移除展开后的分组对象，仍保留模型映射和代理元数据。
- `admin_service.go`、`wire_gen.go` 正确接入上游新增的用户平台配额仓库依赖；本地代理任务服务、runner、Provider 和停止逻辑保留。`go run github.com/google/wire/cmd/wire diff ./cmd/server` 退出码 0、diff 为空。
- Ent schema/生成代码、Wire 声明、依赖文件及全部迁移相对基准未变化；保留此前已验证的 Ent 生成结果。`251_proxy_test_tasks.sql` 文件名、内容及已部署 checksum 均不变，仍按完整文件名管理迁移。
- 上游 tag 内 `backend/cmd/server/VERSION` 为 `0.2.23`；合并后本地分支不处于 tag 的精确 checkout，因此将内嵌版本号修正为 `0.2.24`。源码版本解析和 Windows/Linux 实际二进制 `-version` 均返回 `0.2.24`。

### v0.2.24 验证范围

- 前端定制回归 **10 文件、186 项通过**，根 Makefile 指定 CI 关键回归 **31 文件、599 项通过**，额外上游变更回归 **4 文件、152 项通过**；合计 45 个不同文件、**937 项通过，0 fail、0 skip**。`lint:check`、`typecheck`、生产 `build` 均通过；构建结果已用于后端嵌入资源构建。
- Windows 全量 unit：**61 个测试包通过**，含子项 **30730 PASS、0 FAIL、46 SKIP**，另 50 个包没有测试文件。使用 Go 1.27.4，命令为 `go test -json -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`。四个显式排除项已在 Linux 补验。46 个既有条件跳过涉及独立 PostgreSQL/Redis DSN、外部网络或凭据、平台权限、历史数据和本地插件包等，其中 repository 的 20 项已在下述 Linux 完整 unit 中真实执行并通过，其余不在通过声明范围内；逐项原因见 `backend-unit-summary.json`。
- Linux 完整 repository unit：716 个顶层测试，含子项 **1266 PASS、0 FAIL、0 SKIP**，包括 C05 的 4 项真实 PostgreSQL 测试及 Windows 缺少 `sh` 的 PgDumper 测试。Linux sysutil 的 3 个顶层测试和 9 个子用例全部通过，补验 Windows 符号链接权限受限的 `TestCgroupMemoryLimit`。
- 原版 repository integration harness 在隔离 PostgreSQL 18.1 / Redis 8.4 中成功执行全部 **306 个 SQL 迁移**。C03 两个映射子用例、上游加权 Tokens/秒统计及三个调度缓存用例通过，共 **6 个目标用例，0 fail、0 skip**（含 suite 汇总共 7 PASS）。本次新建容器及匿名卷已清理，原有容器保留。
- Go 1.27.4 下 Windows/amd64、Linux/amd64（`CGO_ENABLED=0`）均通过 `go build -tags embed -trimpath`，两平台实际执行 `-version` 显示 **0.2.24**。与 CI 同版本的 `golangci-lint v2.14.0` 检查为 **0 issues**；Wire diff 和 `git diff --check` 通过。
- 部署安全、Gateway 环境变量、运行资源、Caddy 缓存、simple mode 五个 shell 检查通过，另通过 Apple 部署脚本语法检查。检查在本次隔离副本中统一 LF 换行；未修改部署文件。未运行依赖 macOS 的 Apple container 行为测试。
- 未运行完整 `-tags=integration ./...`；真实数据库通过声明仅覆盖上述原版 harness 的六个指定用例及完整 repository unit。

### v0.2.24 待实机确认项

- 真实 Mihomo 监听器、控制器组名与业务端口绑定、原节点断链后的 fallback 接管、真实 SMTP 告警/恢复/失败收件人重试、重启与多 Pod 行为，仍需按部署文档在隔离环境验收。
- 真实管理页面数据与报错明细核对、浏览器刷新后的列设置、连续筛选与接口故障，以及真实多账号追加/替换模型映射操作，仍需实机验收。
- 在途请求下的 SIGTERM 关闭行为及 `SHUTDOWN_TIMEOUT` 与容器终止宽限期配合，仍需运行环境确认。本次未修改历史账号或部署配置，也未运行生产探测或投递真实通知。
- 上游新增的兼容性约束应纳入客户端验收：重复 JSON 字段（含同值、大小写差异及嵌套字段）被拒绝，重复 multipart 模型等字段同样拒绝；OpenAI OAuth 透传账号不再路由非 OpenAI 模型。这些上游安全/路由修复完整保留，本地有效模型映射约定不变。
- 本次代码核对、逐文件 blob/补丁保留记录、数据库说明、执行脚本及验证日志保存在 `.git/zcldev-upgrade-v0.2.24/`；本文保留可随 merge 提交查阅的结论。

### v0.2.25 合并与定制核对（2026-11-26）

- 目标仓库：`https://github.com/Wei-Shaw/sub2api.git`。已从 `upstream` 获取并核对 annotated tag `v0.2.25`：tag 对象为 `8fab111f92447a3edbcdf67a517e45b6a3cc4d31`，解引用提交为 `348997267d756eab5729bb6b78a275a15d18796a`。
- 升级前 `zcldev` HEAD：`d1db238c4afd6322dc61632d6b281c0903baca5f`，工作区干净；备份分支：`backup/zcldev-before-v0.2.25-20261126`。使用 `git merge --no-ff --no-commit v0.2.25` 合并，在完成验证后创建双亲 merge 提交。
- 没有文本冲突，逐项核对也未发现需要额外修改定制实现的语义冲突。升级前相对 `v0.2.24` 的 **111 个本地差异文件**全部纳入核对；更新本文前，除版本号外，**110 个文件的定制增删行**相对新上游完整保留，其中前端 38 个文件也单独逐项核对一致。部署配置、Mihomo 文档、`.gitignore` 白名单和清单以外的本地修订均保留。
- 五项定制继续使用升级前的有效实现，无需由上游等效实现替代。同时保留上游账号分组名称/备注同步、请求头身份变量、OpenAI 透传错误转发与脱敏修复、Key 计费分组信息及 WebSocket 依赖更新。

| 定制项 | 核对结果 |
|---|---|
| C01：Request ID | 保留输入 trim、用量及两个错误入口全链路转发、SQL 精确匹配、独立列、默认可见性、列设置持久化及 C04 联动。上游新增的请求头 `request_id` 模板变量和错误明细中的上报头不改变查询字段语义。与 C04 共 3 个前端文件、24 项回归通过。 |
| C02：关闭等待时间 | `main.go` 与基准一致，`TestParseShutdownTimeout` 回归通过；保留 Go duration 解析、首尾空白、默认 5 秒、非正/非法值回退与日志，以及 `context.WithTimeout` 到 HTTP `Server.Shutdown` 的接入。 |
| C03：批量映射 | 保留三种模式、别名/identity/通配符校验、默认映射保护、逐账号 JSONB 锁和 outbox、追加冲突/无变化统计、各自白名单、后续失败时的统计、确认和结果页、选中/筛选基准账号及同步草稿。3 个前端文件、126 项回归通过。 |
| C04：账号报错统计 | 保留权限与 Ops 开关、共享筛选和 SQL、`COUNT(*)`、非空账号、客户端可见错误与 `cyber_policy` 特例、分类排序和名称回退、日期/筛选联动、旧响应保护、失败清空及加载/空态。上游仅扩展错误尝试明细，不改变统计口径。 |
| C05：Mihomo 与邮件 | 保留任意节点配置、三列独立状态、原节点 IP/位置、1 小时有效期、配置/采样缓存保护、独立 HEAD/204/TLS 探测、任务预算、手动/定时周期隔离、收件人重试、会话锁、导入导出及账号业务代理绑定。4 个前端文件、36 项回归及 4 项真实 PostgreSQL 测试通过。 |

### v0.2.25 自动合并与兼容性处理

- `account_repo.go` 的上游改动将单账号编辑参数整合为 `AccountBillingSettingsUpdate`，按显式提交标志更新名称和备注，并保留锁定行中的同步状态；本地批量映射实现块保持不变。上游分组名称/备注同步由独立开关控制，开启后允许名称随上游更新，报错图表继续使用当前账号显示名。
- `BulkEditAccountModal.vue` 接入上游请求头身份变量开关；`AccountsView.vue` 接入上游分组同步入口。两者均保留本地模型映射模式、同步模型草稿、筛选范围及基准账号逻辑。上游的“同步分组信息”和本地的“同步上游模型”保持各自行为。
- 请求头模板变量只允许 API Key 账号使用；缺少身份时整条模板头不发送，错误明细脱敏处理实际值。批量模型映射增量不包含请求头模板，不受新增校验影响。Mihomo 独立探测不调用账号请求头覆写，不会携带这些身份变量。
- Ent schema/生成代码、Wire 声明/生成代码及全部 SQL 迁移相对升级前均未变。保留 `251_proxy_test_tasks.sql` 的完整文件名和内容，blob 为 `9987901834e1c5e84871db0392e47cb6c75d9325`；继续按完整文件名和 checksum 管理迁移。Wire diff 退出码 0，diff 为空，无需重新生成 Ent。
- 上游将 `gorilla/websocket` 更新至 `v1.5.4-0.20240701034025-d67f41855da4`；保留本地 `go.sum` 条目并纳入新增 checksum。上游 tag 内 `backend/cmd/server/VERSION` 仍为 `0.2.24`，本地 merge 后将其修正为 `0.2.25`，源码版本解析返回 `0.2.25`。

### v0.2.25 验证范围

- 前端定制回归 **10 文件、186 项**，根 Makefile 的 CI 关键回归 **31 文件、608 项**，额外上游变更回归 **5 文件、32 项**，另补验本地修改过 mock 的用量集成文件 **1 文件、3 项**；合计 **47 个不同文件、829 项通过，0 fail、0 skip**。`lint:check`、`typecheck` 及生产 `build` 均通过，构建包含 i18n 检查。Vitest 首次默认 worker 运行未完成用例即主动中止，随后限制为 4 worker 完整通过；未更改测试或源码来规避结果。
- Go 1.27.4 的 Windows/amd64、Linux/amd64（`CGO_ENABLED=0`）嵌入前端构建均通过，包含本次前端生产产物；两平台实际执行 `-version` 均返回 **0.2.25**。与 CI 同版本的 `golangci-lint v2.14.0` 为 **0 issues**，Wire diff 为空，`git diff --check` 通过。
- Windows 全量 unit **61 个测试包通过**，含子项 **30825 PASS、0 FAIL、46 SKIP**，另有 50 个包没有测试文件；覆盖本地 handler/service/repository 回归及新增上游测试。命令为 `go test -json -p 4 -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`，四个显式排除项已由本次 Linux 补验通过。46 个既有条件跳过涉及独立数据库/Redis、网络或凭据、平台权限、历史数据和本地插件包等；其中 repository 的 20 项已在下述 Linux 完整 unit 中实际通过，其余不计入通过声明。逐项原因见 `backend-unit-summary.json`。
- 新编译的 Linux 完整 repository unit 在独立 PostgreSQL 18.1 中执行：**716 个顶层测试，含子项 1266 PASS、0 FAIL、0 SKIP**。C05 的元数据往返、迁移幂等/CRUD/手动周期隔离、启用任务并发唯一性、配置编辑与执行串行及取消释放锁四项全部真实通过；同时覆盖 Windows 缺少 `sh` 的 PgDumper 测试。
- 新编译的原版 repository integration harness 在隔离 PostgreSQL 18.1 / Redis 8.4 中成功执行全部 **306 个 SQL 迁移**。C03 两个映射子用例、上游 billing persistence 12 项、due 4 项及 Ollama 12 项共 **30 个目标用例通过**，含 suite 汇总共 **31 PASS、0 FAIL、0 SKIP**。覆盖逐账号 JSONB/凭据/白名单/outbox、上游分组同步开关及名称/备注持久化和并发状态保护。本次未运行完整 `-tags=integration ./...`。
- 新编译的 Linux sysutil 测试 **3 个顶层、9 个子项全部通过**，补验 Windows 符号链接权限受限的 `TestCgroupMemoryLimit`。上述测试容器及匿名卷已清理，执行前后原有 5 个容器和 5 个卷的集合一致。
- 部署安全、Gateway 环境变量、运行资源、Caddy 缓存和 simple mode 五个 shell 检查通过，另通过 Apple 部署脚本语法检查。检查在本次隔离副本中统一 LF 换行，未修改实际部署文件；未运行依赖 macOS 的 Apple container 行为测试。

### v0.2.25 待实机确认项

- 真实 Mihomo 监听器、控制器组名与业务端口绑定、原节点断链后的 fallback 接管、真实 SMTP 告警/恢复/失败收件人重试、重启与多 Pod 行为，仍需按部署文档在隔离环境验收。
- 真实管理页面数据与报错明细核对、刷新后的列设置、快速连续筛选/接口故障，以及真实多账号追加/替换模型映射操作，仍需浏览器实机验收。
- 在途请求下的 SIGTERM 关闭等待，以及 `SHUTDOWN_TIMEOUT` 与容器终止宽限期配合，仍需运行环境确认。未修改历史账号或部署配置，未执行生产探测或投递真实通知。
- 上游新增分组名称/备注同步需主动开启；请求头身份变量仅支持 API Key 账号，后台请求缺少身份时不发送对应模板头。使用这些新功能时，应把实际上游分组信息、模板值及错误明细脱敏行为纳入客户端验收。
- 本次逐文件 blob/补丁保留记录、执行脚本、数据库说明与验证日志保存在 `.git/zcldev-upgrade-v0.2.25/`；本文保存可随 merge 提交查阅的验收结论。

### v0.2.26 合并与定制核对（2026-12-02）

- 目标仓库：`https://github.com/Wei-Shaw/sub2api.git`。从 `upstream` 获取 annotated tag `v0.2.26`，tag 对象为 `bb3690b32171c0f6003b55e00ddb66a8026bbcdb`，解引用提交为 `9494105c7e350937a61bd78b3f913a5a10867f58`。
- 升级前 `zcldev` HEAD：`c38ff10b78ac7c758a697dc9f7a0dec04e3686e5`，工作区干净；备份分支：`backup/zcldev-before-v0.2.26-20261202`。使用 `git merge --no-ff --no-commit v0.2.26`，验证完成后创建双亲 merge 提交。
- 升级前相对 `v0.2.25` 的 **111 个本地差异文件**全部纳入逐文件 blob、定制补丁和行为核对，覆盖清单之外的历史修正、`.gitignore` 白名单、部署相关配置和 Mihomo 文档。更新本文前，91 个文件与基准完全相同，103 个文件的定制增删行相对新上游保持一致；其余为版本号、下述五个冲突文件及两个既有测试文件的新增回归，另新增 DTO 回归测试文件。
- 五项定制均继续使用本地有效实现，同时整合本次上游独立改进。上游新增账号 `upstream_errors` 指标包含用于 provider 健康统计的上游错误，可能含已恢复成功的请求；它与 C04 的客户端可见报错统计不等效，两者分别保留。上游用户名列、代理账号数与弹窗刷新、实际响应模型显示等改动均保留。

| 定制项 | 核对与验证结果 |
|---|---|
| C01：Request ID | 保留输入 trim、用量与两个错误入口转发、SQL 精确匹配、独立列、默认可见性、列设置持久化及 C04 联动。上游新增用户名列及导出不改变 Request ID 行为；与 C04 共 3 个前端文件、25 项通过，后端相关回归通过。 |
| C02：关闭等待时间 | `main.go` 和原测试与基准一致，`TestParseShutdownTimeout` 通过；保留 Go duration、空白处理、默认 5 秒、非法及非正值回退和日志，以及解析结果到 `context.WithTimeout` / `Server.Shutdown` 的接入。 |
| C03：批量映射 | 保留三种模式、通配符及 identity 校验、默认映射保护、逐账号 JSONB 锁和 outbox、无变化及其他字段更新、各自白名单、完成统计与后续失败结果、替换确认、结果页和选中/筛选基准账号同步草稿。前端 3 文件、126 项及后端回归通过；两个指定映射子用例在真实 PostgreSQL 通过，0 skip。 |
| C04：账号报错统计 | 保留权限和 Ops 开关、共享筛选/SQL/分类、`COUNT(*)`、非空账号、客户端可见错误及 `cyber_policy` 特例、排序和名称回退。日期及筛选联动、请求序号保护、失败清空、加载/空态通过回归；未以新的 provider 指标替代此接口及图表。 |
| C05：Mihomo 与邮件 | 保留任意节点配置、三列独立状态和时间、原节点 IP/位置、1 小时有效期、配置/采样缓存保护、独立 HEAD/204/TLS 探测、预算、手动与定时周期隔离、收件人重试、会话锁、导入导出及业务代理绑定。前端 4 文件、39 项和后端回归通过；四项真实 PostgreSQL 测试全部通过。 |

### v0.2.26 冲突与兼容性处理

- 文本冲突共 **5 个文件**：`backend/internal/handler/dto/mappers.go`、`backend/internal/handler/dto/types.go`、`backend/internal/service/admin_proxy.go`、`backend/internal/service/proxy.go`、`frontend/src/views/admin/ProxiesView.vue`。保留本地原节点/业务/出口状态、采样身份、配置版本、位置和各列过期逻辑，同时接入上游 `LatencyChecked` / `latency_checked_at`、出口 IP 展示及质量结果 `region/city`。
- 新的 `latency_checked_at` 使用 `NodeCheckedAt`；普通旧缓存仍从 `UpdatedAt` 回填节点时间。质量检测有独立的 `quality_checked`，不能更新健康检测时间或覆盖三列采样。这是对上游通用时间戳逻辑的必要适配，防止一次质量检测使超过 1 小时的健康结果重新显示为有效。
- 代理页面保留单次/批量操作中的配置签名和旧响应保护，整合质量检测成功时的位置更新和失败时清空旧位置。新增三项前端冲突回归，并增强手动检测时间断言；后端增加旧缓存、质量更新不能延长健康有效期、两种 DTO 时间戳及密码可见性的回归。
- Wire 自动合并保留本地任务服务、handler 和 cleanup，同时接入上游 `NewUsageHandler` 的 `channelService` 与 `ProvideAccountUsageService` 的 `opsService`。`go run github.com/google/wire/cmd/wire diff ./cmd/server` 退出 0，diff 为空。
- Ent schema/生成代码、依赖文件和全部 SQL 迁移相对基准未变。`251_proxy_test_tasks.sql` 的文件名及内容保持不变，blob 为 `9987901834e1c5e84871db0392e47cb6c75d9325`，继续按完整文件名及 checksum 管理。部署示例保留上游冷却时间说明修正和新增 Antigravity 思考摘要配置。
- 上游 tag 内 `backend/cmd/server/VERSION` 仍为 `0.2.25`，本地 merge 后修正为 `0.2.26`；源码版本解析及 Windows/Linux 实际二进制 `-version` 均返回 **0.2.26**。

### v0.2.26 验证范围

- 前端定制回归 **10 文件、190 项**，根 Makefile 的 CI 关键回归 **31 文件、609 项**，额外上游变更 **20 文件、283 项**，本地用量集成 fixture **1 文件、3 项**；合计 **62 个不同文件、1085 项通过，0 fail、0 skip**。`lint:check`、`typecheck`、生产 `build`（含 i18n 检查）通过，产物用于下述后端嵌入构建。
- Go 1.27.4 Windows 全量 unit：**61 个测试包通过，含子项 31270 PASS、0 FAIL、46 SKIP**，另 50 个包没有测试文件。命令为 `go test -json -p 4 -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`。四个显式平台排除项已在 Linux 补验；46 个既有条件跳过涉及独立数据库/Redis、外部网络或凭据、平台权限、历史数据和本地插件等，其中 repository 的 20 项已在下述 Linux unit 真实通过，其余不计入通过声明。逐项原因保存在 `backend-unit-summary.json`。
- 新编译的 Linux 完整 repository unit 在独立 PostgreSQL 18.1 执行：**718 个顶层测试，含子项 1273 PASS、0 FAIL、0 SKIP**。包括 C05 的元数据往返、迁移幂等/任务 CRUD/手动周期隔离、启用任务并发唯一性、配置编辑与执行串行及取消释放锁四项真实数据库测试，以及 Windows 缺少 `sh` 的 PgDumper 用例。
- 新编译的原版 repository integration harness 在隔离 PostgreSQL 18.1 / Redis 8.4 成功执行全部 **306 个 SQL 迁移**。C03 两个映射子用例、上游账号错误次数一项、sticky CAS 五项，共 **8 个目标用例通过**；含三个 suite 汇总为 **11 PASS、0 FAIL、0 SKIP**。未运行完整 `-tags=integration ./...`。
- Linux sysutil **3 个顶层、9 个子项全部通过**，补验 Windows 符号链接权限受限场景。数据库测试容器和匿名卷已清理，执行前后原有 5 个容器和 5 个卷集合一致。
- Windows/amd64 和 Linux/amd64 的 `CGO_ENABLED=0 go build -tags embed -trimpath` 通过，两平台实际版本显示正确。最终 `golangci-lint v2.14.0` 为 **0 issues**，Wire diff、`git diff --check` 通过。
- 部署安全、Gateway 环境变量、运行资源、Caddy 缓存、simple mode 五个 shell 检查及 Apple 部署脚本语法检查通过；使用隔离副本统一 LF，实际部署文件未作换行修改。依赖 macOS 的 Apple container 行为测试未运行。

### v0.2.26 待实机确认项

- 真实 Mihomo 监听器、控制器组名与业务端口绑定、原节点断链后的 fallback 接管、SMTP 告警/恢复/失败收件人重试、重启与多 Pod 行为，仍需按部署文档在隔离环境验收。
- 真实管理页面数据与报错明细核对、刷新后的列设置、快速连续筛选/接口故障，以及真实多账号追加/替换模型映射操作，仍需浏览器实机验收。
- 在途请求下的 SIGTERM 等待及 `SHUTDOWN_TIMEOUT` 与容器终止宽限期配合，仍需运行环境确认；本次未修改历史账号或实际部署配置，也未进行生产探测或投递真实邮件。
- 本次上游兼容性变化需纳入客户端/计费验收：Chat→Responses 因 length 截断改以 `response.incomplete` 收尾；Antigravity 全池配额耗尽返回 503/502；原生 Anthropic 流中断时已上报的 output_tokens 纳入用量及计费；Kimi `k3.1-pro` 使用参考价格。相关上游实现与回归完整保留。
- 逐文件保留证据、冲突说明、执行脚本、测试摘要与日志位于 `.git/zcldev-upgrade-v0.2.26/`；本文保存随 merge 提交维护的结论。

### v0.2.27 合并与定制核对（2026-12-03）

- 目标仓库：`https://github.com/Wei-Shaw/sub2api.git`。从 `upstream` 获取并核对 annotated tag `v0.2.27`，tag 对象为 `bf6ede462a9d8c4a499a45df7340625b80571756`，解引用提交为 `4f41f253f4422753ce7ba16f7ad7ab5d0bdf05e5`。
- 升级前 `zcldev` HEAD：`c83fb4f85003999da3c6ce19e099f37865f66bf6`，工作区干净；备份分支：`backup/zcldev-before-v0.2.27-20261203`。使用 `git merge --no-ff --no-commit v0.2.27`，验证完成后创建双亲 merge 提交。
- 升级前相对 `v0.2.26` 的 **116 个本地差异文件**全部纳入逐文件 blob 和定制增删行核对。更新本文及增加缓存回归前，106 个文件与基准完全相同，111 个文件的定制增删行相对新上游保持一致；其余为版本号和已被上游原样吸收的 4 个 Codex 上下文修复文件。部署相关配置、Mihomo 文档、`.gitignore` 白名单和清单之外的历史测试修正均保留。
- 五项定制继续使用升级前的有效实现，无需替换为其他实现。此前 cherry-pick 的 #9152 / #9194 已进入本次上游 tag；其 4 个文件同时与升级前代码和目标 tag 完全一致，直接整合上游实现，没有重复修改或扩大无 `call_id` 条目的放行范围。

| 定制项 | 核对与验证结果 |
|---|---|
| C01：Request ID | 保留输入 trim、用量与两个错误入口全链路转发、SQL 精确匹配、独立列及默认布局、列设置持久化、与 C04 联动。上游仅改进 Excel 图片成本列与数值导出，不改变筛选或请求 ID。handler/repository 回归通过；与 C04 共 3 个前端文件、26 项通过。 |
| C02：关闭等待时间 | `main.go` 与原测试同基准一致；保留 Go duration、首尾空白、默认 5 秒、非法及非正值回退与日志，以及 `context.WithTimeout` / `Server.Shutdown` 接入。`TestParseShutdownTimeout` 通过，实际在途请求关闭见待确认项。 |
| C03：批量映射 | 保留三种模式、源通配符与 identity 校验、默认映射保护、逐账号 JSONB 锁/outbox、无变化及其他字段更新、各账号白名单、完成统计和后续失败结果、替换确认、结果页与基准账号同步草稿。前端 3 文件、126 项和后端回归通过；两个指定子用例在真实 PostgreSQL 通过。新增缓存交界回归验证映射变更不会被上游“跳过未变化写入”优化漏掉。 |
| C04：账号报错统计 | 保留权限与 Ops 开关、共享筛选/SQL/分类、`COUNT(*)`、非空账号、客户端可见错误及 `cyber_policy` 特例、排序和名称回退、日期/Request ID 等筛选联动、旧响应保护及失败清空。相关 handler/repository 与前端回归通过；仍与可包含已恢复尝试的 provider 上游错误指标分别保留。 |
| C05：Mihomo 与邮件 | 保留任意节点配置、三列独立状态/时间、原节点 IP/位置、1 小时有效期、配置/采样版本缓存保护、独立 HEAD/204/TLS 探测、运行预算、手动/定时周期隔离、收件人重试、会话锁、导入导出和业务代理绑定。前端 4 文件、39 项及后端回归通过；4 项真实 PostgreSQL 测试全部通过，无跳过。 |

### v0.2.27 冲突与兼容性处理

- 唯一文本冲突是 `backend/cmd/server/VERSION`：本地为 `0.2.26`，上游为 `0.2.27`，采用上游新版本号。没有需要重写本地生产逻辑的语义冲突；本轮额外受版本控制修改仅为本文和一项缓存回归测试。
- 后端路由自动合并新增上游风控账号搜索入口，同时保留 C04 账号报错分布和 C05 代理任务路由。前端 `UsageView.vue` 及其测试、types 和四个中英文 accounts/dashboard 文件自动吸收上游新增行为，38 个前端定制文件的原定制增删内容全部保留。
- 上游调度缓存新增按 payload 跳过未变化写入。`model_mapping` 仍参与完整账号 payload，发生变化会更新账号及 revision，使热快照重新读取；新增 `TestSchedulerCacheWriteAccountIDsMappingOnlyUpdateRefreshesRouting` 覆盖追加、替换别名、清空别名及重复提交，并验证实际路由映射结果。
- Wire 声明及生成结果相对基准不变，`go run github.com/google/wire/cmd/wire diff ./cmd/server` 退出 0、diff 为空。本地 Mihomo 任务服务、handler 和 cleanup 接线完整保留。
- Ent schema/生成代码及全部 SQL 迁移相对基准均未变。`251_proxy_test_tasks.sql` 的完整文件名和内容保持不变，blob 仍为 `9987901834e1c5e84871db0392e47cb6c75d9325`；原版 PostgreSQL/Redis 集成 harness 成功完成全量迁移初始化，C05 迁移幂等回归通过。
- `go.mod` 随上游将 `golang.org/x/image` 从 v0.41.0 升至 v0.45.0；`go.sum` 自动合并保留本地工具依赖 checksum。部署示例吸收上游 Antigravity 转发地址、429 冷却时间和 `gateway.retry_after_max_seconds` 配置，未改动实际部署或历史账号配置。

### v0.2.27 验证范围

- 前端定制回归 **10 文件、191 项**，根 Makefile 的 CI 关键回归 **31 文件、613 项**，额外上游变更 **8 文件、84 项**，本地用量集成 fixture **1 文件、3 项**；合计 **50 个不同文件、891 项通过，0 fail、0 skip**。`lint:check`、`typecheck`、生产 `build`（含 i18n 检查）通过，产物用于后端嵌入构建。
- 后端定制针对性回归含子项 **138 PASS、0 FAIL、0 SKIP**；新增缓存回归及代理字段 presence 补验含子项 **14 PASS、0 FAIL、0 SKIP**。以上与全量 unit 存在重叠，不另行累计为总测试数。
- Go 1.27.4 Windows 全量 unit：**61 个测试包通过，含子项 31508 PASS、0 FAIL、46 SKIP**，另 50 个包无测试文件；命令为 `go test -json -p 4 -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`。四项显式平台排除已由下列 Linux 测试补验。46 个既有条件跳过涉及独立 PostgreSQL/Redis、外部网络或凭据、平台权限、历史数据和本地插件，其中 repository 的 20 项已在 Linux 完整 unit 中真实执行通过，其余不计入通过声明；逐项原因见 `backend-unit-summary.json`。
- 新编译的 Linux 完整 repository unit 在独立 PostgreSQL 18.1 执行：**725 个顶层测试，含子项 1287 PASS、0 FAIL、0 SKIP**。包括 C05 元数据往返、迁移幂等/任务 CRUD/手动周期隔离、启用任务并发唯一性、配置编辑与执行串行及取消释放锁四项真实数据库测试，以及 Windows 缺少 `sh` 的 PgDumper 用例。
- 新编译的原版 repository integration harness 在隔离 PostgreSQL 18.1 / Redis 8.4.8 执行：C03 两个映射子用例、账号上游错误次数一项、sticky CAS 五项，共 **8 个目标子用例通过**；含三个 suite 汇总为 **11 PASS、0 FAIL、0 SKIP**。未运行完整 `-tags=integration ./...`。
- Linux sysutil **3 个顶层、9 个子项全部通过**，补验 Windows 符号链接权限受限场景。数据库测试容器和匿名卷已清理，执行前后原有 5 个容器和 5 个卷的集合与原容器状态一致。
- Windows/amd64 和 Linux/amd64 的 `CGO_ENABLED=0 go build -tags embed -trimpath` 通过，两平台实际执行 `-version` 均显示 **0.2.27**。源码版本解析通过；全量 `golangci-lint v2.14.0` 及新增测试后的 repository 包复验均为 **0 issues**；Wire diff 和 `git diff --check` 通过。
- 部署安全、Gateway 环境变量、运行资源、Caddy 缓存、simple mode 五个 shell 检查及 Apple 部署/发布镜像脚本语法检查通过；发布辅助工具 Python **12 项测试通过**。检查使用隔离 LF 副本，未修改实际部署文件换行；依赖 macOS 的 Apple container 行为测试未运行。发布工具最初在 Windows 遇到默认 GBK 编码和 WSL bash 路径限制，在其 Linux 环境中补验通过。

### v0.2.27 待实机确认项

- 真实 Mihomo 监听器、控制器组名与业务端口绑定、原节点断链后的 fallback 接管、SMTP 告警/恢复/失败收件人重试、重启与多 Pod 行为，仍需按部署文档在隔离环境验收；本次未运行生产探测或投递真实邮件。
- 真实管理页面数据与报错明细核对、刷新后的列设置、快速连续筛选/接口故障，以及真实多账号追加/替换模型映射操作，仍需浏览器验收。在途请求下的 SIGTERM 等待及容器终止宽限期配合也需运行环境确认。
- 保留本次上游兼容性变化，部署验收需关注：风控配置排除账号后，审计移到选号后且被拦截请求的 RPM/预占/并发不会回滚；出字前连接重置会同账号重试一次，可能造成上游重复计费；429/503 的 Retry-After 默认上限 300 秒；Gemini 4 Argon/Carbon 正式价翻倍；Responses 转 Anthropic 的 thinking token 预算自动抬高；Codex 配置模板使用 `[sandbox_workspace_write] network_access = true`，保留隐藏自动模式需主动开启。Antigravity system 消息保留原位可能改变 cache_read 占比。
- 本次逐文件保留证据、审查报告、数据库说明、执行脚本和验证日志保存在 `.git/zcldev-upgrade-v0.2.27/`；本文保存随 merge 提交维护的结论。

### v0.2.28 合并与定制核对（2026-12-08）

- 目标仓库为 `https://github.com/Wei-Shaw/sub2api.git`；已核对远端 annotated tag `v0.2.28`，tag object 为 `1ba895e11553de878f6a1f2af02f9293b5687a4b`，commit 为 `aa5d53fe81509314f371d53e3b3aa6495ac88b00`。
- 升级前 `zcldev` HEAD 为 `cf02d1802b9f65692cdd1903cf31870832974f5f`；备份分支为 `backup/zcldev-before-v0.2.28-20261208`。在原 `zcldev` 执行 `git merge --no-ff --no-commit v0.2.28` 后处理冲突，以双亲 merge 提交完成。
- 以升级前最终代码为准，检查相对 `v0.2.27` 的全部 **112 个本地差异文件**（后端 71、前端 38、其他 3）。五项定制没有被上游等效功能替代；除下述兼容适配、新增回归及本清单更新外，原有定制补丁完整保留。

| 定制项 | 核对与验证结果 |
|---|---|
| C01：Request ID | 保留输入 trim、用量及两个错误入口全链路转发、SQL 精确匹配、独立列和默认布局、列设置持久化、与 C04 联动。相关生产文件与基线相同；handler/repository 回归及 C01/C04 共 26 项前端回归通过。 |
| C02：关闭等待时间 | `main.go` 与解析测试和基线相同；Go duration、空白处理、默认 5 秒、非法/非正值回退与日志、Shutdown context 接入保留。解析回归通过；在途请求下真实 SIGTERM 仍待部署环境确认。 |
| C03：批量模型映射 | 保留三种模式、源通配符/identity 校验、默认映射保护、逐账号锁/JSONB/no-op/outbox、追加统计及后续绑定失败结果、替换确认、同步草稿和结果页。适配新版 Ollama 定价门禁与多协议地址同步，详见下方；126 项前端回归、后端定向测试和三个真实 PostgreSQL 映射子用例通过。 |
| C04：账号报错统计 | 保留权限及 Ops 开关、共用筛选/SQL/分类、COUNT(*)、非空账号、客户端可见口径和 cyber_policy 特例、排序及名称回退、图表交互和旧响应保护。仍与包含已恢复上游尝试的 provider 指标分别统计；相关后端及前端回归通过。 |
| C05：Mihomo 与邮件 | 保留任意节点配置、三列独立状态/时间、原节点 IP/位置、1 小时有效期、独立 HEAD/204/TLS 探测、配置/采样缓存保护、五分钟预算、手动/定时周期隔离、收件人重试、持久化与会话锁、导入导出和业务代理绑定。39 项前端回归及后端回归通过；四项真实 PostgreSQL 测试全部执行通过。 |

### v0.2.28 冲突与兼容性处理

- 唯一文本冲突为 `backend/internal/repository/account_repo.go` 的批量凭据更新：本地通过组合 JSONB 表达式实现追加/保白名单替换，上游新增 Ollama `base_url` 到 `api_base_urls` 的三协议地址同步。将上游同步逻辑并入本地统一表达式，再应用模型映射，保留其他凭据、账号锁、无变化不写入、统计及 scheduler outbox；同时保留上游身份变化的 SQL NULL 判断修复。
- 自动合并后的 Ollama 保存期定价预检原本只模拟整张映射替换，会漏查追加保留的旧目标或白名单，也会误查实际未生效的冲突目标。现在按 `append` / `replace_mappings` / `replace` 的真实结果校验，按原始 JSONB 键值保留已有映射，配合前端清除 `extra.allowed_models` 的行为；保留上游对存量维护性编辑的放行规则。新增七个服务层交界场景，以及真实 PostgreSQL 的地址同步与追加/替换别名组合回归。
- 前端自动合并吸收 Ollama 表单/额度/凭据、代理名称和 host 搜索及新平台类型；原有 38 个前端差异文件的定制增删内容全部完整保留。没有额外改写前端定制实现。
- Wire 声明/生成结果保留本地代理任务 repository、service、handler、runner 和 cleanup，同时适配上游 billing service 与 gateway handler 参数；Wire diff 为空。Ent 新增的 Ollama monitor provider 与本地 proxy 字段/生成访问器并存。
- `251_proxy_test_tasks.sql` 完整文件名及内容不变，blob 仍为 `9987901834e1c5e84871db0392e47cb6c75d9325`。新增上游 `243_ollama_cloud_channel_monitor_provider.sql` 无编号/名称冲突；runner 按完整文件名及 checksum 判断，不按已应用最大编号跳过。原版 integration harness 完成全量迁移初始化，迁移重入及并发锁回归通过；本次没有升级实际业务数据库。
- `go.mod`/`go.sum` 没有上游依赖差异，本地 checksum 保留；前端按 frozen lockfile 吸收上游 dompurify 3.5.1、vue-i18n/@intlify 11.4.25。部署示例新增默认关闭的 simple-mode group isolation 和上游 gzip host 白名单，现有本地配置保留。
- Composite ownership 短 TTL 缓存在升级前已存在，默认 15 秒、可配置 10～30 秒；其失效入口没有生产调用也属基线现状。本轮保留既有语义，scheduler mapping/revision 热快照回归不等同于 Composite 归属立即更新的端到端保证。

### v0.2.28 验证范围

- 前端 **55 个不同文件、1060 项通过，0 fail、0 skip**：本地定制 10 文件/191 项、根 Makefile critical 31/638、其余上游变更 13/228、清单外本地 usage fixture 1/3。`lint:check`、`typecheck`、生产 `build`（含 i18n 检查）通过，产物用于后端 embed 构建。
- C02/C03 后端定向回归 **65 PASS、0 FAIL、0 SKIP**；最终七个新增门禁场景及父测试 **8 PASS、0 FAIL、0 SKIP**。这些测试与完整 unit 有重叠，不累计为独立总数。
- Go 1.27.4 Windows 完整 unit 最终复验：**61 个测试包通过，含子项 32698 PASS、0 FAIL、46 SKIP**，另 50 个包无测试文件。命令为 `go test -json -p 4 -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`。四项显式平台排除由下述 Linux repository/sysutil 补验；46 项条件跳过原因保存在 `backend-unit-summary.json`，未实际补验的项目不计为通过。
- 新编译 Linux repository 完整 unit：**741 个顶层测试，含子项 1317 PASS、0 FAIL、0 SKIP**。四项 C05 PostgreSQL 测试全部通过，覆盖元数据往返、迁移/CRUD/手动周期隔离、启用任务并发唯一性、配置编辑与执行串行及取消释放锁。
- 新编译原版 repository integration harness 在隔离 PostgreSQL 18.1 / Redis 8.4.8 执行：**14 PASS、0 FAIL、0 SKIP**，覆盖 C03 三个目标映射子用例、五项 sticky CAS、账号上游错误计数、迁移重入及并发锁。未运行完整 `-tags=integration ./...`。Linux sysutil **12 PASS、0 FAIL、0 SKIP**。
- Windows/amd64 与 Linux/amd64 的 `CGO_ENABLED=0 go build -tags embed -trimpath` 通过，两平台实际执行 `-version` 均显示 **0.2.28**；源码版本解析、全量 `golangci-lint v2.14.0`（**0 issues**）、Wire diff、`git diff --check` 通过。
- 五个部署 shell 检查、Apple 部署/发布镜像脚本语法检查、发布工具 Python **12 项测试**通过。检查使用隔离 LF 副本，未改写实际部署配置换行；依赖 macOS 的 Apple container 行为测试未运行。
- 测试使用独立数据库，未使用业务数据库、实际代理或真实 SMTP。新增测试容器及卷已精确清理；执行前后原有 **9 个容器、9 个卷**集合、元数据和状态一致。

### v0.2.28 待实机确认项

- 真实 Mihomo 监听器/控制器组名/业务端口绑定、原节点断链后的 fallback 接管、真实 SMTP 告警与恢复/失败收件人重试、重启及多 Pod 行为，仍需按部署文档在隔离运行环境验收。
- 真实管理页面中的已知 Request ID、图表与错误明细、刷新后的列设置、快速连续筛选/接口故障，以及多账号追加/替换/同步草稿操作，仍需浏览器验收。在途请求下的 SIGTERM 等待及容器终止宽限期配合仍待确认。
- 保留上游明确的行为变化：自定义 Key 的非法/冲突错误统一为 `400 API_KEY_UNAVAILABLE`；WebSocket/HTTP bridge 缺失或过期的 `previous_response_id` 显式报错或以 1008 关闭；Chat Completions 转 Anthropic API Key 的 Claude 请求默认启用顶层自动缓存，可能改变缓存计费构成，可通过 `cache_control: false/null` 关闭。Ollama 新平台的保存期全局基础定价门禁与跨平台账号池也需结合部署配置验收。
- 本轮基线、逐文件保留审计、冲突审查、测试命令/日志/汇总及隔离资源清理证据保存在 `.git/zcldev-upgrade-v0.2.28/`；本清单随 merge 提交维护。

### v0.2.29 合并与定制核对（2026-12-14）

- 目标仓库为 `https://github.com/Wei-Shaw/sub2api.git`；已核对远端 annotated tag `v0.2.29`：tag object 为 `741b541585a3a2f894c62f60d442323a41835584`，commit 为 `b0d97176144fddc6e860a011bb43e10397650165`。
- 升级前 `zcldev` HEAD 为 `79099e2c0f6e2925649e38dfd1aa893d52416d1a`，工作区干净；备份分支为 `backup/zcldev-before-v0.2.29-20261214`。在原 `zcldev` 执行 `git merge --no-ff --no-commit v0.2.29` 后验证，以双亲 merge 提交完成。
- 本次没有文本冲突。自动合并后，对升级前相对 `v0.2.28` 的全部 **113 个本地差异文件**逐一核对：104 个 blob 不变；113 个文件相对新上游的定制增删内容均与基线一致。后端 72 个、前端 38 个及其余 3 个文件全部覆盖；最终仅额外增加下述数据库交界回归与本文记录，没有改写定制生产逻辑。五项定制均保留原实现，本次没有需要用上游等效功能替换的项目。

| 定制项 | 核对与验证结果 |
|---|---|
| C01：Request ID | 保留输入 trim、用量与两个错误入口全链路透传、SQL 精确匹配、独立列/默认布局/持久化及 C04 联动；区分 upstream_request_id。相关生产文件与基线相同；后端 unit 和 C01/C04 共 26 项前端回归通过。 |
| C02：关闭等待时间 | main.go 与解析测试不变；保留 Go duration/空白处理、默认 5 秒、非法或非正值回退及日志。静态确认 timeout 实际接入 Shutdown context；解析回归通过。真实在途请求及终止宽限期待部署验收。 |
| C03：批量模型映射 | 保留三种模式、源通配符/identity 校验、默认映射保护、逐账号锁/JSONB/no-op/outbox、逐账号结果与统计、后续绑定失败时保留统计、替换确认、同步草稿及结果页。Ollama 有效映射定价、多协议地址同步和 scheduler 热快照/revision 回归通过；128 项前端回归、原三项 PostgreSQL 映射用例和新增 9 个 OpenAI 交界场景通过。 |
| C04：账号报错统计 | 保留管理员权限/Ops 开关、与错误列表共用筛选/SQL/分类、COUNT(*)、非空账号、客户端可见口径/已恢复尝试排除/cyber_policy 特例、排序/名称回退、图表联动/防旧响应/失败清空。相关生产文件与基线相同；后端 unit 与前端回归通过。 |
| C05：Mihomo 与邮件 | 原节点/业务入口/出口三列、原节点 IP/位置、1 小时有效期、独立 HEAD/204/TLS 探测、任意节点配置/回填、缓存版本保护、导入导出、业务代理绑定、任务/收件人重试/手动周期隔离/五分钟预算/会话锁等实现均与基线相同。39 项前端回归、常规后端回归及四项真实 PostgreSQL 测试通过。 |

### v0.2.29 自动合并交界与兼容性处理

- `account_handler.go`/`admin_account.go`/`account_repo.go` 自动吸收上游 OpenAI 计费档位选项的校验及地址变更清理；本地 `model_mapping_mode`、模型映射 JSONB 表达式、统计及其他凭据仍完整保留。剥离 model_mapping 后保留 base_url 的 SQL 参数；只更新映射时不会触发新增的 Extra 清理。
- 新增 `TestBulkUpdate_OpenAITierWithModelMappingModes`：追加/替换别名/清空别名，与地址变更/地址不变/显式传计费设置交叉组成 9 个真实 PostgreSQL 场景。检查最终映射、白名单、冲突不覆盖、其他 credentials/Extra、计费设置清理或保留、outbox；每个追加场景再次执行纯映射 no-op，确认 updated_at 和 outbox 不变。全部通过，无需额外修改生产代码。
- 前端自动合并增加 OpenAI API Key 的计费档位开关，与批量映射及草稿逻辑共存；38 个本地前端差异文件的定制增删内容全部保留。共享 types 及 scheduler Extra 白名单只增加上游字段。
- Ent schema/生成代码、Wire provider/cleanup、本地 Mihomo 文档及配置、导入导出和全部迁移不变；Wire diff 为空。本地 `251_proxy_test_tasks.sql` 文件名及 blob `9987901834e1c5e84871db0392e47cb6c75d9325` 保持，真实 PostgreSQL harness 完成全量迁移初始化、重入及并发锁回归。未升级实际业务数据库。
- Go 要求随上游升至 **1.27.5**，相关 golang.org/x 依赖、Docker/CI 同步；本地 go.sum 校验项保留。前端 package.json/pnpm-lock.yaml 与基线相同。VERSION 为 **0.2.29**，无需额外修正。

### v0.2.29 验证范围

- 前端 **44 个不同文件、898 PASS、0 FAIL、0 SKIP**：本地定制 10 文件/193 项（C01/C04 26、C03 128、C05 39），根 Makefile critical 31/651，额外上游交点及本地 usage fixture 3/54。lint:check、typecheck、生产 build（含 i18n）通过，构建产物用于后端 embed。
- Go 1.27.5 Windows 完整 unit：**61 个测试包通过，含子项 32896 PASS、0 FAIL、46 SKIP**；另 50 个包无测试文件。命令为 `go test -json -p 4 -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`。四项平台排除由 Linux 补验；46 个条件跳过原因见 backend-unit-summary.json，外部凭据/服务用例未计入通过，C05 四项数据库测试另行实际执行。
- 独立 PostgreSQL 18.1 / Redis 8.4.8 的原版 repository integration harness：**25 PASS、0 FAIL、0 SKIP**，覆盖原 C03 三项映射测试、新 OpenAI 9 场景、sticky CAS、账号上游错误计数、迁移重入/并发锁及上游 probe key 持久化交点；未运行完整 `-tags=integration ./...`。
- Linux repository unit 明确排除下述一个既有不稳定用例后：**741 个顶层测试，含子项 1317 PASS、0 FAIL、0 SKIP**；四项 C05 PostgreSQL 测试全部实际执行通过，覆盖代理元数据往返、任务迁移/CRUD/手动周期隔离、启用任务并发唯一性、配置编辑与执行串行及取消释放锁。Linux sysutil **12 PASS、0 FAIL、0 SKIP**。
- Windows/amd64 与 Linux/amd64 的 `CGO_ENABLED=0 go build -tags embed -trimpath` 通过，两平台实际执行 `-version` 均显示 **0.2.29**；源码版本解析、golangci-lint v2.14.0（**0 issues**）、Wire diff 和 git diff --check 通过。
- 五个部署 shell 检查、Apple 部署/发布镜像脚本语法及发布工具 Python **12 项测试**通过。使用隔离 LF 副本，未改写实际部署配置换行；依赖 macOS 的 Apple container 行为测试未运行。
- 测试只使用隔离数据库。新增测试容器及卷均精确清理；执行前后原有 **9 个容器、9 个卷**集合、容器名称/镜像/最终状态一致。期间一个既有容器的启动/结束时间发生变化，清理证据如实记录；本轮未对该容器执行变更。

### v0.2.29 Linux 续租测试补验记录

- Linux 完整 repository unit 两轮均只有 `TestInflightReservation_RenewalKeepsStreamingReservationAlive` 失败，其余测试通过；该用例使用 1 秒 TTL、真实 ticker 和 2.5 秒 sleep。新版本定向 20 次为 **13 PASS、7 FAIL**；精确升级前源码 `79099e2c0` 配原 Go 1.27.4 的对照 10 次为 **5 PASS、5 FAIL**。测试及相应生产代码均未被本次升级修改，Windows 本轮该用例通过。
- 因升级前已能复现，保留原代码，将此项记为当前 WSL 环境中的既有时序不稳定问题。最终 Linux 补验使用 `-test.skip '^TestInflightReservation_RenewalKeepsStreamingReservationAlive$'`；这一个显式排除不计为通过。原失败日志、定向及基准对照均保留，未以重跑成功覆盖失败证据；仍需在独立 Linux/Redis 和稳定时钟环境复核，不能将本轮结果视为该续租行为的完整运行保证。

### v0.2.29 待实机确认项

- 真实 Mihomo 监听器/控制器组名/业务端口绑定、原节点断链后的 fallback、SMTP 告警/恢复/失败收件人重试、重启及多 Pod 行为，仍需按部署文档在隔离运行环境验收；本轮未连接实际代理或发送真实邮件。
- 真实管理页面中的已知 Request ID 查询与刷新后的列设置、图表和错误明细核对、快速筛选/接口故障、多账号追加/替换/同步草稿操作，以及在途请求下 SIGTERM 与容器终止宽限期，仍待浏览器及部署环境验收。
- 上游兼容性变化需按部署策略确认：忽略 `service_tier=default` 降档仅供自定义 HTTP(S) 地址的 OpenAI API Key 账号显式启用，影响 Fast/Ultrafast 计费；修改 base_url 且未显式重传时清理该设置。自动重置新增 5h/7d 独立禁用开关，旧账号默认仍保留两个窗口，启用自动重置时不能同时禁用。GPT-6.3/Astra 新增模型/音频能力/价卡，持久推理在实际模型映射后接受分组 ceiling 的 downgrade/deny 约束，非 none 推理请求清理不支持的采样参数；实际模型权限、中转能力和计费配置需结合部署验收。
- 本轮基线、逐文件补丁保留证据、审计报告、测试命令/日志/汇总及隔离资源清理证据保存在 `.git/zcldev-upgrade-v0.2.29/`；本文随 merge 提交维护。

### v0.2.30 合并与定制核对（2026-12-18）

- 目标仓库为 `https://github.com/Wei-Shaw/sub2api.git`；从 `upstream` 获取并核对远端 annotated tag `v0.2.30`：tag object 为 `6d6e2ec9b296e036c91f32bcac7a61157e543ec3`，commit 为 `bbdd6de93857a7c3c1a678488f9a963ba4406896`。
- 升级前 `zcldev` HEAD 为 `ebffd5397e755e4d157f3bfae1a173ac215ac246`，工作区干净；备份分支为 `backup/zcldev-before-v0.2.30-20261218`。在现有 `zcldev` 执行 `git merge --no-ff --no-commit v0.2.30`，验证后创建双亲 merge 提交。
- 本次没有文本冲突。自动合并后，逐一核对升级前相对 `v0.2.29` 的全部 **113 个本地差异文件**：104 个 blob 不变，113 个文件相对新上游的定制增删内容全部保留；其中后端 72 个、前端 38 个、其他 3 个。另行核对上游本轮全部 **163 个改动文件**，其增删内容也全部保留。
- 五项定制继续使用升级前的有效实现，无需由上游等效功能替代，也无需改写定制生产代码。升级前已撤销的组级 OpenAI Fast 策略保持撤销状态；验收基准为升级前最终代码。

| 定制项 | 核对与验证结果 |
|---|---|
| C01：Request ID | 保留输入 trim、用量及两个错误入口透传、SQL 精确匹配、独立列、默认布局、列设置持久化及 C04 联动，并区分 upstream_request_id。上游 cleanup 模式的筛选调整未改变这些行为；相关后端及前端回归通过，C01/C04 共 26 项前端测试通过。 |
| C02：关闭等待时间 | main.go 及解析测试与基线相同；保留 Go duration、空白处理、默认 5 秒、非法或非正值回退及日志，timeout 仍接入 Shutdown context。解析回归通过；真实在途请求和容器终止宽限期仍需部署验收。 |
| C03：批量模型映射 | 三种模式、通配符/identity 校验、默认映射保护、逐账号锁与 JSONB、其他凭据、no-op/outbox、逐账号统计与后续失败结果、替换确认、同步草稿和结果页均保留。前端 129 项通过；Ollama 定价/多协议地址、OpenAI 计费档位、scheduler 热快照/revision 及真实 PostgreSQL 映射回归通过；新增视频开关交界 16 场景通过。 |
| C04：账号报错统计 | 保留权限/Ops 开关、与错误列表共用筛选/SQL/分类、COUNT(*)、非空账号、客户端可见口径、排除已恢复尝试及 cyber_policy 特例、排序和名称回退。图表筛选/日期联动、旧响应保护、失败清空及加载/空态保持；后端及前端回归通过。 |
| C05：Mihomo 与邮件 | 64 个相关文件（含共享 types、Wire、Ent 和部署文档）与基线 blob 全部一致。保留原节点/业务入口/出口三列、原节点位置、1 小时有效期、独立 HEAD/204/TLS 探测、任意节点配置与回填、缓存版本、导入导出、业务绑定、任务预算、收件人重试、手动周期隔离和会话锁。前端 39 项及常规后端回归通过，四项真实 PostgreSQL 测试实际执行通过。 |

### v0.2.30 自动合并交界与兼容性处理

- 后端自动合并的 `account_repo.go`、`admin_account.go`、`admin_service.go` 吸收视频读取桥接开关的 Extra 清理和提交后缓存失效；本地模型映射 SQL、模式校验、统计和结果构造保留。Extra 清理只处理显式视频配置，不改 credentials/model_mapping；仅映射更新不会隐式清除视频配置。
- 新增 `TestBulkUpdate_VideoBridgeWithModelMappingModes`：追加/替换别名/清空别名/完整替换，分别组合启用/禁用/清除 canonical/清除 legacy 开关，共 **16 个真实 PostgreSQL 场景**；验证嵌套旧配置清理、有效 override、白名单、其他凭据和 Extra、冲突统计、追加 no-op 的 updated_at 与 outbox。全部通过，无需额外修复生产逻辑。
- 前端批量编辑的视频桥接三态写入 Extra，与 credentials.model_mapping/model_mapping_mode 同时提交，保留原确认、草稿和结果流程。`UsageFilters` 的 cleanup 模式及 `UsageView` 向清理弹窗传模型选项与 Request ID、图表联动共存；中英文文案同时保留。6 个自动合并前端文件全部定制增删内容保持。
- Ent schema/生成代码、Wire 声明/生成代码、全部迁移及依赖锁文件相对基线不变；Wire diff 为空。`251_proxy_test_tasks.sql` 文件名和 blob `9987901834e1c5e84871db0392e47cb6c75d9325` 保持，真实 PostgreSQL harness 完成全量迁移初始化、重入和并发锁测试；未升级实际业务数据库。
- 上游 VERSION 已正确更新为 **0.2.30**，无需本地修正；Go 仍要求 **1.27.5**。本地 `.gitignore` 白名单、Mihomo 部署文档及相关配置保留；上游配置示例仅增加视频桥接和非流式断连处理选项。

### v0.2.30 验证范围

- 前端去重后 **51 个文件、995 PASS、0 FAIL、0 SKIP**：本地定制 10 文件/194 项（C01/C04 26、C03 129、C05 39），根 Makefile critical 31/657，既有交界及本地 usage fixture 3/54，本轮额外改动 7/90；覆盖本轮上游全部改动的前端 spec。lint:check、typecheck、生产 build（含 i18n）通过，构建产物用于后端 embed。
- Go 1.27.5 Windows 完整 unit：**62 个测试包通过，含子项 33426 PASS、0 FAIL、46 SKIP**；另 50 个包无测试文件。命令为 `go test -json -p 4 -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`；四项显式平台排除均已由下述 Linux 验证补齐。46 个条件跳过涉及外部凭据、独立 DSN/Redis、平台或历史数据等，逐项原因见 backend-unit-summary.json；其中 C05 四项数据库用例已另行实际通过，其余未运行条件用例不计为通过。
- Linux 完整 repository unit：**743 个顶层测试，含子项 1319 PASS、0 FAIL、0 SKIP**，没有显式排除；四项 C05 PostgreSQL 测试全部实际执行，覆盖元数据往返、任务迁移/CRUD/手动周期隔离、并发启用唯一性、编辑/执行串行和取消释放锁。上一轮记录的续租时序用例本轮通过，仍保留其历史不稳定记录。
- 独立 PostgreSQL 18.1 / Redis 8.4.8 的原版 repository integration harness：**42 PASS、0 FAIL、0 SKIP**。包含原 C03 三项映射、OpenAI 计费档位 9 场景、新视频交界 16 场景，以及 sticky CAS、上游错误计数、probe key 持久化、迁移重入和并发锁。未运行完整 `-tags=integration ./...`。
- Linux sysutil：**12 PASS、0 FAIL、0 SKIP**，补验 Windows cgroup/符号链接限制；完整 Linux repository 同时补验 Windows 缺少 sh 的三个 PgDumper 用例。
- Windows/amd64 与 Linux/amd64 均通过 `CGO_ENABLED=0 go build -tags embed -trimpath`，两平台实际执行 `-version` 均显示 **0.2.30**；源码版本解析、Wire diff、git diff --check 通过。golangci-lint v2.14.0（Go 1.27.5）完整检查通过，**0 issues**。
- 五个部署 shell 检查、Apple 部署/发布镜像脚本语法及发布工具 Python **12 项测试**通过；使用隔离 LF 副本，未改写实际部署配置换行。依赖 macOS 的 Apple container 行为测试未运行。
- 临时测试容器和卷已按精确归属清理，原有 **9 个容器、9 个卷**的集合、容器名称/镜像/创建时间/最终运行状态一致。既有 `aperag-es` 的启动/结束时间发生变化，证据如实记录，未声称全部运行元数据一致；本轮脚本未对该容器执行变更。

### v0.2.30 待实机确认项

- 真实 Mihomo 监听器/控制器组名、账户业务端口绑定、原节点断链后的 fallback、SMTP 告警/恢复/失败收件人重试，以及重启和多 Pod 行为，仍需按部署文档在隔离运行环境验收；本轮未连接实际代理或投递真实邮件。
- 已知 Request ID 的真实查询、刷新后的列设置、图表与错误明细比对、快速筛选/API 故障，以及真实多账号映射/同步草稿操作仍需浏览器验收；在途请求下 SIGTERM、SHUTDOWN_TIMEOUT 与容器终止宽限期仍需部署验收。
- 上游视频读取桥接默认关闭；若显式启用，多副本部署需为内存暂存的 `/v1/files` 与 `/v1/responses` 保持会话亲和。Anthropic 非流式客户端断开后继续等待并计费的默认上限为 **1800 秒**，`gateway.non_stream_client_disconnect_timeout=0` 可关闭；此等待与本地 Shutdown timeout 分别控制不同流程，需结合部署策略确认。
- 本轮基线、逐文件补丁保留证据、审计、测试命令/日志/汇总及资源清理证据保存在 `.git/zcldev-upgrade-v0.2.30/`；本文及新增真实数据库回归随 merge 提交维护。

### v0.2.32 合并与定制核对（2026-12-24）

- 从 `https://github.com/Wei-Shaw/sub2api.git` 获取并核对了 annotated tag `v0.2.32`，对象为 `69ce9fee02985b1ca604213b8584bbbc689b5654`，提交为 `998890b2d8841464191cea06a297b27d39adb2f6`。
- 升级前工作区干净，`zcldev` 位于 `489fa7d457ba02654a93d1b3693d9226c674b86a`。已建立 `backup/zcldev-before-v0.2.32-20261224`，在原分支执行 `git merge --no-ff --no-commit v0.2.32`，验证后创建双亲合并提交。
- 以共同基线 `v0.2.30` 逐文件比对本地 113 个差异文件和上游 449 个改动文件。双方同时修改 25 个文件，其中 6 个文本冲突。最终本地 84 个文件内容不变，100 个文件的原始定制增删行及顺序不变，这两个数字有重叠。其余定制差异逐项审查，涵盖停服、Wire、前端批量编辑、测试和本文。保留 `.gitignore` 白名单、`go.sum`、Mihomo 部署文档，未恢复已撤销的组级 OpenAI Fast 策略。

| 项目 | 合并处理与行为验证 |
|---|---|
| C01 Request ID | `UsageView.vue` 冲突同时保留 `request_id` 和上游分页下界标志。真实输入组件覆盖 trim、翻页、切换用量与错误、排行榜隐藏及图表联动。检查两个错误入口、独立列、默认布局和列设置持久化。PostgreSQL 用含 `%` 和 `_` 的 ID 验证字面等值匹配、区分上游 ID、快速与精确分页。 |
| C02 关闭等待 | `main.go` 冲突按新停服流程处理。工作进程与 Unix 监督进程共用时长解析，保留排空、WebSocket 等待和蓝绿重载。覆盖毫秒、组合时长、默认值、非法值日志、重载被停服打断及长等待的强制退出预算。Linux 隔离启动安装向导，在 HTTP 请求等待正文时发送 SIGTERM，`250ms`、非法值和空白值对应的请求等待分别为 250 毫秒、5 秒和 5 秒。 |
| C03 批量映射 | 三种模式、通配符与白名单校验、默认范围保护、锁与 JSONB、逐账号统计、分组失败后保留结果、同步草稿和确认均保留。修正筛选时误用页面勾选平台的问题，追加和仅替换别名不再误清旧名单。Ollama 定价和多协议地址、OpenAI 计费档位和视频开关、无变化时不写 outbox、调度缓存与 revision 测试通过。前端定制回归 139 项通过。 |
| C04 账号报错统计 | 保留管理员和 Ops 开关、共享筛选与分类、按记录计数、排除空账号、排序及名称回退。PostgreSQL 对照错误明细和图表验证恢复成功的尝试不计入、`cyber_policy` 200 计入、`claude_safeguard` 403 同归 cyber 且其 200 不计入。前端验证日期联动、快速筛选、防旧响应覆盖及失败清空，C01/C04 共 30 项通过。 |
| C05 Mihomo 与邮件 | `wire.go` 和 `wire_gen.go` 冲突按新生命周期接入任务，重新生成 Wire。验证原节点、业务入口与当前出口独立，原节点位置、1 小时过期、HEAD/204/TLS、任意名称与端口、配置回填、缓存版本、导入导出、定时故障周期和锁。39 项前端及 4 项 PostgreSQL 回归通过。临时测试验证后台停止时取消扫描、重复清理安全。本机模拟 SMTP 返回一次 451，验证仅失败收件人重试、手动检测和测试邮件不改变故障周期、恢复后再故障可重新通知。 |

### v0.2.32 兼容性处理与验证范围

- 其余两处冲突均为测试。`model_protocol_catalog_test.go` 采用上游持锁清理缓存的隔离方式，`ratelimit_service_ollama_429_test.go` 采用上游从已保存的重置时刻增加 1 秒生成不同值的等效写法。三个相关用例各重复 20 次均通过。
- Windows 静态检查首次报告 7 个仅在 Unix 使用的声明。将私有协议常量、就绪时限和监听器构造函数移到对应的 Unix 文件，协议值不变。最终 golangci-lint v2.14.0 全量检查 0 问题。Wire diff 为空，Ent 隔离重生成的 331 个 Go 文件与工作区一致。
- 数据库初次同库运行发现指纹种子用例遗留两条批量 outbox 事件，导致代理身份探针用例计数偏高。分库复现定位后，将 `TestBulkUpdateGeneratesDistinctStableCodexFingerprintSeedsPerEligibleRow` 改为测试事务，保留原有断言。使用 PostgreSQL 18.1、Redis 8.4.8 重新运行同一组 40 个顶层用例及套件，含子项 **298 通过、0 失败、0 跳过**，结束时 outbox 与种子测试账号残留均为 0。未运行所有包的 integration 用例。
- 另有 3 项临时 PostgreSQL 测试通过，含 C01、C04 及带已有数据的升级。按升级前 307 个 SQL 建库并写入中文节点、代理绑定、模型映射、任务和通知进度，再运行新迁移两次，仅新增 `253_group_image_price_8k.sql`。`251_proxy_test_tasks.sql` 文件、应用时间及旧数据均保留。未修改业务数据库。本轮 15 个测试容器及其卷已清理，既有 9 个容器和 9 个卷的集合与最终状态一致。既有 `aperag-es` 启停时间戳变化，本轮未对其执行操作。
- 前端冻结锁文件安装、lint、类型检查和生产构建通过。全量 Vitest **410 文件、3,507 通过、0 失败、0 跳过**，包括上述 10 个文件的 208 项定制回归。构建仍有浏览器数据、Node 弃用和包大小提示。
- Windows Go 1.27.5 在 `backend` 运行 `go test -json -p 4 -tags=unit -skip '^(TestCgroupMemoryLimit|TestPgDumperHoldsMigrationLockThroughReaderClose|TestPgDumperReleasesMigrationLockWhenProcessFails|TestPgDumperReportsUnlockFailureAndDiscardsConnection)$' ./...`。63 个测试包通过，含子项 **34,289 通过、0 失败、48 条件跳过**，另 51 个包无测试。跳过涉及外部凭据、独立数据库、Redis、平台和历史数据，未计入通过数。
- Linux 补验覆盖上述 4 个显式排除项及 C05 实库测试。repository 1,329 项、sysutil 27 项、graceful 11 项、cmd/server 19 项、drain 2 项均通过。Windows 和 Linux 的 amd64 嵌入式构建与 `-version` 均通过，版本为 `0.2.32`。部署检查 6 项、发布工具 Python 测试 12 项、安装和发布脚本语法检查通过。未在 macOS 上运行 Apple container 行为测试。
- 本地证据保存在 `.git/zcldev-upgrade-v0.2.32/`，包括逐文件比对、首次失败与修复后日志、临时 Go 测试、数据库清理证据与验证汇总。

### v0.2.32 待实机确认

- 真实管理端仍需用实际账号复核列设置刷新、错误明细与图表、多账号编辑和上游同步。混合平台或跨页选择无法确认全部平台时保留旧 `allowed_models`，空映射可能重新使用该名单。需要清理旧名单时按平台单独执行完整白名单替换。
- 部署前核对容器或 systemd 终止宽限期、真实网关长请求和 WebSocket 排空、多副本启动并发槽清理策略。仅在曾运行已撤销的组级 Fast 中间版本时，另查旧列或触发器是否遗留。新 8K 定价迁移按完整文件名登记。
- 真实 Mihomo 监听器、控制器和 fallback 切换、原节点位置、真实 SMTP 投递及多 Pod 重启告警仍需按部署文档实测。本轮只使用本机模拟 SMTP，未向外部收件人发信。

## 以后升级可复用的提示词

> 将上游仓库 https://github.com/Wei-Shaw/sub2api 的 `<目标 tag，例如 v0.2.22>` 通过 merge 合并到本地 `zcldev` 分支。
>
> 升级前记录 HEAD 并建立备份引用。读取 `docs/zcldev-customizations.md`，以升级前 `zcldev` 的最终代码为基准，保留全部有效的本地定制功能及相关配置，逐项处理冲突并验证。
>
> 上游已有等效实现的功能可以整合使用，需保持本清单约定的行为。检查清单之外的本地差异，并同步更新发生变化的实现位置、测试入口及兼容性说明。
>
> 完成后说明目标版本、冲突处理、各项定制功能验证结果，以及跳过项目和待确认问题。

## 后续维护

- 新增独立功能时增加功能编号、行为要求、关键位置、验证方式及来源提交；同一功能的后续修复合并到原条目。
- 功能调整时同步修订行为要求，避免旧提交描述与当前实现冲突；路径或测试重命名时更新链接。
- 上游吸收、替代或业务确认移除某项定制后，在对应条目记录版本、原因及验证结果，保留追溯信息。
- 本清单随仓库提交维护。以后升级请求引用清单和目标版本即可，提交 SHA 只需在新增或修订条目时登记。
