# zcldev 本地定制功能清单

本清单用于将上游 [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api) 的新版本 tag 合并到 `zcldev` 时，检查本地定制功能是否保留。以后升级提示词只需引用本文并指定目标版本，无须重新列出全部提交 SHA。

- 首次整理日期：2026-11-17。
- 初始核对基准：`zcldev` 的 `194516c655ff0a673ec1996f673078715cc1bed3`，已合并上游 `v0.2.21`；后续升级结果见下方升级验证记录。
- 本文覆盖下表八个提交，归为六项功能；其他本地差异仍需对照升级前分支检查。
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
| C06：OpenAI 额度预测与采购预警 | `025d73698de5b8f6dce580e73ccd18dd9dc06d72` | 本地额度采样、7 天供需模拟、补号数量与采购期限、运维卡片及独立告警 |

`9c6e71f3d` 虽然标题为“升级sub2api 0.2.17”，实际主要新增 C04；完整上游版本合并在它之前的 merge 提交 `17591e49e` 中。上述八个提交不是连续的纯定制区间，单独摘取它们不会自动带入中间的上游升级和合并适配。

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

## C06：OpenAI 额度预测与采购预警

来源为 2026-12-25 的 `025d73698de5b8f6dce580e73ccd18dd9dc06d72`。本项在 v0.2.32 合并后新增，后续升级需纳入 C01–C06 的回归范围。

### 当前改造 · 2026-12-30

针对工作日 9–18 点高峰、夜间和周末仍有低流量调用的实际模式，预测任务增加了限频的独立额度补采，并调整了滚动重置窗口的差分处理。低流量时段不再依赖账号是否恰好被用户请求命中；补采成功后仍使用上游 `FetchedAt` 作为观测时间。预测结果仍要求足够的有效小时和真实额度增量，低质量数据不会被强行转成采购数量。

### 必须保留

- 入口为运维监控中的“OpenAI 额度预测”卡片，平台筛选为全部或 OpenAI 时展示。保留预测设置、48 小时／7 天曲线、缺口区间、重置与到期标记、账号明细、范围差异提示和中英文文案。展开才读取明细，自动刷新最多每分钟一次，取消的请求不能覆盖新状态。
- 独立设置键为 `ops_openai_quota_forecast_v1`。默认关闭，观察模式只采样与试算，正式运行模式才参与已启用的预测告警。采样和通知同时服从 Ops 总开关。默认套餐 Pro 200、采购到接入提前量 6 小时、需求余量 20%、新账号周上限 100%，实际供给还受生效停调阈值约束。
- 单次分析一个同套餐账号池，支持 `pro`、`prolite`、`promax`、`plus`，保留 `chatgptpro` 归一为 `pro`。选择主分组时读取该组账号，全部分组表示汇总匹配账号。仅纳入 OpenAI OAuth 主账号的 global 额度，按账号 ID 去重，使用账号在各组的整体额度变化，排除 Spark 影子及其他套餐，未知套餐数量单列。全部分组模式只用当前可用及到期前能恢复的账号判断共同服务分组，停用、已到期或到期前无法恢复的账号保留明细，不阻断正常账号的分组交集。真正无法共同服务的可用或可恢复账号仍提示复核。
- 每 15 分钟按 UTC 时间槽读取本地账号快照，复用有界游标分页和精简投影。为适配工作日高峰及夜间、周末的低流量，预测任务在构建快照前对符合范围的活跃 OpenAI OAuth 主账号使用现有 `/wham/usage` 只读额度接口补采，单账号成功采样间隔为 45 分钟，并发上限为 6；失败不覆盖旧快照，后续轮次继续重试。该补采不发送合成模型请求、不消费重置卡、不写账号调度状态，不保存或输出原始凭证、邮箱、代理配置或完整 `extra`。
- 区分任务读取时间与上游观测时间。缺失值保持未知，真实 0% 才表示零用量。重复读到旧快照、仅公共时间推进、时间倒退、窗口冲突及过期数据不能增加有效观测覆盖率。自然重置、官方提前重置或用卡后用量回落时断开跨周期差分，按有效新余额继续计算，保留之前的有效历史，不把下降计为负消耗。若绝对重置点随观测时间平滑前移且倒计时保持稳定，则按同一滚动窗口继续累计；大幅或不一致的跳变仍断开。发现外部重置仍依赖本地快照刷新。
- 对 5h 用量、窗口分钟数、倒计时三个字段均明确为数值 0，且源时间有效、重置时间缺失或等于源时间的结构化零窗口，输出 `not_provided`，页面显示“未提供有效窗口信息”。它不提供短窗余额或重置点，仍计入短期风险未知，不影响独立有效的 7d 趋势。不得直接放宽 300 分钟门槛、把零窗当作满额或推断官方取消限额；有效 300 分钟窗口的真实 0% 用量继续正常处理。历史 `invalid` 观测保留原样，不补造有效小时。
- `/wham/usage` 回读转换为本地快照时保留有效的 `FetchedAt` 与对应窗口的绝对 `ResetAt`，不把旧观测重新标记成持久化时刻，也不以晚些时候的本地时间推后已知重置点。主副窗口配对共用既有归一化规则，保留原始倒计时供一致性校验；缺失、非法绝对时间沿用原有回退。预测补采复用该只读转换，不改用卡触发条件；页面单纯刷新仍只读已有预测结果，不触发补采。
- 根据近 6／24／72／168 小时的有效额度消耗构造需求，模拟未来 168 小时的基准与含安全余量情景，按准确重置、到期和恢复时间处理供给。5h 短窗与临时阻塞风险单列，周额度采购以解除短时阻塞的对照模拟计算，避免将短窗风险直接换算为补号数量。
- 输出首个缺口、接入前无法覆盖的缺口、同套餐新增数量及最晚采购时间。采购接入前的缺口与接入后的采购量分别展示，数量为 0 时仍可能需要应急处理。样本不足、过期、成员剧烈变化、未知余额或分配策略影响结论时，保留复核原因，确定数量返回 `null`。尚未使用的重置卡和未来可能获得的官方临时重置不预支为供给。
- 同分组、同套餐补号后保持当前运行模式，下一轮自动纳入。更换主分组或套餐生成新的 `scope_id` 并重新采样，修改策略生成新的 `policy_id`，旧建议不能作为当前结论。相同配置重复保存不改变版本，历史观测按范围保留。报告有效期为 45 分钟，过期或刚跨采购期限时暂停采用旧采购数。

### 存储、任务与接口

- 保留 [`254_openai_quota_forecast.sql`](../backend/migrations/254_openai_quota_forecast.sql) 的独立表 `ops_openai_quota_forecast_runs`，每轮将全池观测及结果作为一个完整批次保存。`observations`、`summary`、`detail` 分开读取，常规页面刷新和告警不重复扫描历史或用量日志。数据诊断仅在打开或手动刷新时读取当前范围最近 26 小时的观测。
- 保留 `id` 主键、`(scope_id, policy_id, bucket_at)` 唯一约束和 `(scope_id, bucket_at DESC)` 历史索引。同槽幂等，回看最近 170 小时，同槽跨策略取最新观测。Ops 清理固定按 30 天保留期分批删除，关闭采样后仍可清理，关闭清理任务则物理保留期延长。既有迁移保持原名及校验和。
- 保留独立跨实例锁、2 分钟单轮超时、完整批次提交前的配置复查和任务心跳。额度补采使用有界并发，分页失败、取消或超时不发布半份结果，重启不伪造缺失观测。Wire provider、生成代码及 `AppLifecycle.StopBackground` 中的任务取消与等待必须一起保留。
- 管理接口为 `GET /api/v1/admin/ops/openai-quota-forecast` 及同一路径下 `GET/PUT /settings`、`GET /diagnostics`。沿用管理员鉴权及 Ops 开关，新路由不自动扩权给受限密钥的旧 `ops.read` 权限。配置中的范围和策略版本由服务端生成。
- “数据诊断”独立弹窗只读当前本地额度白名单、分窗验证结果、26 小时历史统计及每账号最多 8 条最近样本，支持复制脱敏结果。取消请求不能覆盖新状态，内部读取失败或范围、策略变更时不返回半份诊断。异常对象、数组等字段只返回类型，不透传内容。统计仅提供排查线索，不能代替引擎覆盖率，也不能直接断言官方或快照来源故障。入口与判读见 [`openai-quota-forecast-diagnostics.md`](openai-quota-forecast-diagnostics.md)。

### 告警与操作边界

- 保留 `openai_quota_buy_count`、`openai_quota_urgent`、`openai_quota_data_issue` 三种指标，复用 Ops 事件、邮件、静默、冷却与收件人配置，不自动创建或启用规则。规则绑定 `platform=openai`、当前 `scope_id` 及对应分组，更换范围后显式重新绑定。预测摘要不附加到原有账号健康邮件。
- 普通补号及恢复需相邻有效批次确认，多个预测规则在同轮评估共用最近结果。低质量、过期或未确认返回无有效指标，不写 0 误解除活动告警。可信的当前无供给或交付前风险可立即触发紧急告警，短窗及阻塞风险按同类原因连续确认。
- 预测指标已在批次层防抖，不再叠加通用持续次数门槛，防止较短 Ops 评估周期误解除告警。旧的非预测指标保留原持续时间语义。事件与邮件只含账号池级结果，不暴露单账号身份。
- 在账号管理中手动用卡后，沿用既有额度回读与状态恢复流程，新的有效快照进入下一轮预测。外部免费重置、回读失败或恢复失败时，不保证立即感知可用性。单纯刷新预测页面只读取已有结果，不查询上游或立即重算。
- 自动用卡查询返回后、幂等执行回调及实际兑换 POST 前，按当前时间和最新账号配置重新判断触发窗口，凭据准备及任务恢复重试也执行检查。沿用同一份已锚定的额度证据，已到期窗口不触发消费，另一未到期窗口仍按原阈值判断。跳过消费恢复正常可用／无卡状态，不记录为兑换成功；幂等记录保持可重试，保留已有同卡重试指纹，已完成兑换仍按原幂等结果重放。手动用卡沿用原逻辑。

### 关键位置与验证

- 观测与算法位于 [`openai_quota_forecast_observation.go`](../backend/internal/service/openai_quota_forecast_observation.go)、[`openai_quota_forecast_engine.go`](../backend/internal/service/openai_quota_forecast_engine.go) 和 [`openai_quota_forecast_types.go`](../backend/internal/service/openai_quota_forecast_types.go)。设置、任务、仓库分别位于 [`openai_quota_forecast_service.go`](../backend/internal/service/openai_quota_forecast_service.go)、[`openai_quota_forecast_job.go`](../backend/internal/service/openai_quota_forecast_job.go) 和 [`openai_quota_forecast_repo.go`](../backend/internal/repository/openai_quota_forecast_repo.go)。
- 接口与告警位于 [`ops_quota_forecast_handler.go`](../backend/internal/handler/admin/ops_quota_forecast_handler.go)、[`ops_quota_forecast.go`](../backend/internal/service/ops_quota_forecast.go)、[`ops_quota_forecast_alerts.go`](../backend/internal/service/ops_quota_forecast_alerts.go)、[`ops_alert_evaluator_service.go`](../backend/internal/service/ops_alert_evaluator_service.go) 和 [`ops_alerts_handler.go`](../backend/internal/handler/admin/ops_alerts_handler.go)。升级同时核对 [`admin.go`](../backend/internal/server/routes/admin.go) 路由、Ops 清理和 Wire 接线。
- 前端位于 [`OpsQuotaForecastCard.vue`](../frontend/src/views/admin/ops/components/OpsQuotaForecastCard.vue)、[`OpsQuotaForecastSettings.vue`](../frontend/src/views/admin/ops/components/OpsQuotaForecastSettings.vue)、[`OpsQuotaForecastDetails.vue`](../frontend/src/views/admin/ops/components/OpsQuotaForecastDetails.vue)、[`OpsQuotaForecastDiagnostics.vue`](../frontend/src/views/admin/ops/components/OpsQuotaForecastDiagnostics.vue)，并联动 [`OpsDashboard.vue`](../frontend/src/views/admin/ops/OpsDashboard.vue)、[`OpsAlertRulesCard.vue`](../frontend/src/views/admin/ops/components/OpsAlertRulesCard.vue)、[`ops.ts`](../frontend/src/api/admin/ops.ts) 和双语文案。
- 核心测试为 [`openai_quota_forecast_observation_test.go`](../backend/internal/service/openai_quota_forecast_observation_test.go)、[`openai_quota_forecast_engine_test.go`](../backend/internal/service/openai_quota_forecast_engine_test.go)、[`openai_quota_forecast_production_test.go`](../backend/internal/service/openai_quota_forecast_production_test.go)、[`openai_quota_forecast_service_test.go`](../backend/internal/service/openai_quota_forecast_service_test.go)、[`openai_quota_forecast_job_test.go`](../backend/internal/service/openai_quota_forecast_job_test.go) 和 [`ops_quota_forecast_alerts_test.go`](../backend/internal/service/ops_quota_forecast_alerts_test.go)。覆盖样本质量、共享账号、自然及提前重置、滚动重置、重置与到期同刻、延迟采购、短窗隔离、策略版本、完整批次、低流量额度补采、关闭取消和告警确认。
- 自动用卡到期保护回归位于 [`openai_quota_auto_reset_expiry_test.go`](../backend/internal/service/openai_quota_auto_reset_expiry_test.go)，覆盖到期同秒、查询及幂等等待期间跨点、凭据准备及任务重试前跨点、双窗独立判断、已完成幂等重放、取消后的同卡重试以及跳过时保护其他 worker 的状态。兑换请求已经发出后恰逢自然重置的网络在途边界，仍由上游处理。
- 仓库与路由测试为 [`openai_quota_forecast_repo_test.go`](../backend/internal/repository/openai_quota_forecast_repo_test.go) 和 [`ops_quota_forecast_routes_test.go`](../backend/internal/server/routes/ops_quota_forecast_routes_test.go)。PostgreSQL 专项使用 `OPENAI_QUOTA_FORECAST_TEST_DSN`，验证迁移、JSONB 读写、幂等、跨策略去重及 30 天清理边界，未配置时跳过。仅指向隔离测试环境。
- 前端测试为 [`OpsQuotaForecastCard.spec.ts`](../frontend/src/views/admin/ops/components/__tests__/OpsQuotaForecastCard.spec.ts) 和 [`OpsAlertRulesCard.duration.spec.ts`](../frontend/src/views/admin/ops/components/__tests__/OpsAlertRulesCard.duration.spec.ts)，覆盖按需读取、过期隐藏、取消与节流、配置保存、曲线明细及规则重新绑定。
- 生产观测排查可使用只读脚本 [`diagnose_openai_quota_forecast.sql`](../tools/diagnose_openai_quota_forecast.sql)，核对任务心跳、当前范围批次、原始额度白名单字段，以及近 26 小时的缺批、重复观测、超过 2 小时的观测间隔、重置点漂移和用量回落。脚本不返回凭证或请求内容。任务执行成功只说明批次已保存，不能证明趋势样本有效。近 6 小时至少需 4 个、近 24 小时至少需 18 个有效小时，5h 读数异常与 7d 趋势不足分别展示。
- 无数据库访问权限时使用页面“数据诊断”。实现与回归位于 [`openai_quota_forecast_diagnostics.go`](../backend/internal/service/openai_quota_forecast_diagnostics.go)、[`openai_quota_forecast_diagnostics_test.go`](../backend/internal/service/openai_quota_forecast_diagnostics_test.go) 和 [`ops_quota_forecast_diagnostics_test.go`](../backend/internal/service/ops_quota_forecast_diagnostics_test.go)，覆盖白名单输出、窗口拒绝原因、历史边界、分页、取消及配置变更。诊断本身不会追加采样，也不补造缺失的历史源字段。
- [`openai_quota_forecast_production_test.go`](../backend/internal/service/openai_quota_forecast_production_test.go) 覆盖稳定重置、任务时刻短暂偏移和倒计时稳定的滚动重置窗口；平滑滚动重置继续累计趋势，大幅或不一致跳变仍断开。该复现不能替代生产原始记录核对，禁止为消除提示直接放宽有效性门槛或把未知额度当作满额。
- 本次实现已通过额度预测、主动补采、重置边界相关后端 unit 回归、`cmd/server` 测试和 `go test ./... -run '^$'` 全量编译检查。完整 `internal/service` 测试包包含长时间并行流式测试，未在 60 秒内完成；未进行生产数据回测及真实浏览器验收，算法合成基准不代表数据库任务耗时。后续升级需重新运行对应回归，不能沿用此结论。
- 人工验收时用真实账号先运行观察模式，核对至少约 24 小时有效数据，再验证正式运行、补号后自动纳入、手动用卡后的额度更新、旧数据失效、告警触发与恢复及实际 SMTP 投递。

## 升级验证记录

### 最近一次升级 · v0.2.33（2026-12-30）

在 `zcldev` 的升级前 HEAD `8825a4f15` 上合并上游 `v0.2.33`（`efc24fdc0bc22376cb0c5652960c4637269155b9`），备份为 `backup/zcldev-before-v0.2.33-20261230`，合并提交为 `081db749c`。Git 报告 1 个文本冲突（`frontend/src/views/admin/__tests__/UsageView.spec.ts`）；本地 Request ID/账号报错图表测试与上游错误请求竞态、过时响应、卸载保护及导出测试均已合并。上游删除列表中的 C05/C06 文件属于升级前本地定制，按三方合并保留，并核对共享核心接口兼容。

| 定制 | 本次适配与验证 |
|---|---|
| C01 Request ID | `UsageView.spec.ts` 保留去空格、快速分页下界、错误 tab、详情和 C04 图表联动；`OpsErrorLogTable` 独立列测试及后端 request_id 转发回归通过。 |
| C02 关闭等待 | `SHUTDOWN_TIMEOUT` duration、非法值回退、硬停超时和在途请求测试通过；上游停服/蓝绿重载改动与本地解析逻辑共存。 |
| C03 批量映射 | handler/service/repository 的三种 `model_mapping_mode`、调度缓存/定价边界测试通过；BulkEdit 与 AccountsView 相关前端 98 项通过。 |
| C04 报错统计 | 账号统计路由、Request ID/分类筛选和 cyber 口径后端回归通过；图表、筛选联动和排序前端测试通过。 |
| C05 Mihomo | 原节点/业务入口、配置回填、任务邮件、缓存和生命周期停止实现及 proxy monitoring 前端回归通过；上游共享 proxy/Ent 代码自动适配后保留本地字段。 |
| C06 OpenAI 额度预测 | quota forecast 服务、仓库、路由和自动用卡边界回归通过；运维卡片前端 9 项通过，Wire、迁移和诊断文件均保留。 |

- 前端定制回归共 182 项通过，其中 `UsageView` 25 项、C03/C04/C05/C06 其他定制用例 157 项；`pnpm run typecheck` 和 `pnpm run lint:check` 通过。
- 后端 C01–C06 定向回归及编译通过。`go test ./internal/...` 的 3 个 `backup_pg_dumper` 用例在 Windows 因找不到 `sh` 失败，属于本机外部工具缺失；其余已输出通过的包无代码失败。未配置 PostgreSQL/Redis 专项 DSN 的集成测试未执行。
- 上游 v0.2.33 的账单、风险控制、SSE failover、前端设置等改动随 merge 保留；共享 config、account repo、ops、proxy、Wire 和生成代码完成编译验证。
- 未修改业务数据库。工作树已清理。

### 待实机确认

- **管理端**　用真实数据核对列设置刷新、错误明细与图表、连续筛选和多账号同步。混合平台或跨页选择时可能保留 `allowed_models`，空映射可能重新使用旧名单。
- **部署**　核对容器或 systemd 终止宽限期、长请求与 WebSocket 排空、多副本并发槽清理。若曾部署已撤销的组级 Fast 策略，检查遗留列和触发器。
- **Mihomo 与邮件**　按[部署验收步骤](mihomo-proxy-monitoring.md)实测监听器、控制器、原节点位置、备用接管、真实 SMTP 投递和多 Pod 重启。
- **OpenAI 额度预测**　核对实际业务数据、账号范围、有效观测覆盖率、补号及用卡后的重算、过期处理、告警恢复与邮件投递。

### 历次升级摘要（2026 年 11–12 月）

下表汇总精简前的 11 次合并。分支从 v0.2.30 直接合并 v0.2.32，再升级到 v0.2.33，期间没有单独合并 v0.2.31。

| 日期 | 上游版本 | 本地合并提交 | 主要变化 |
|---|---|---|---|
| 11-17 | v0.2.22 | `3bba29d4d` | 合并 Wire 清理逻辑，保留与上游同编号的 `251_proxy_test_tasks.sql`。 |
| 11-19 | v0.2.23 | `e07d5d7fe` | 验证 Ultra Fast 定价迁移与本地映射、代理任务共存。 |
| 11-24 | v0.2.24 | `d1db238c4` | 单改透传启停时保留各账号的模型过滤开关。 |
| 11-26 | v0.2.25 | `c38ff10b7` | 分组名称和备注同步与“同步上游模型”独立。 |
| 12-02 | v0.2.26 | `fe4857600` | 分离代理质量和健康时间。账号 `upstream_errors` 与 C04 客户端可见报错分开统计。 |
| 12-03 | v0.2.27 | `cf02d1802` | 采用上游已吸收的 Codex 上下文修复，补充仅修改映射时的调度缓存回归。 |
| 12-08 | v0.2.28 | `79099e2c0` | Ollama 按最终生效映射校验定价，同时同步三协议地址。 |
| 12-14 | v0.2.29 | `a4a376cf7` | 验证映射与 OpenAI 计费档位联动。之后 `ebffd5397` 撤销了本地组级 Fast 策略。 |
| 12-18 | v0.2.30 | `489fa7d45` | 验证映射与视频读取桥接开关的 16 种组合。 |
| 12-24 | v0.2.32 | `b25fb64c4` | 适配蓝绿重载、代理任务停止、用量分页和平台专属批量配置。 |
| 12-30 | v0.2.33 | `081db749c` | 保留 C01–C06 定制，整合上游账单、风险控制、SSE failover 和前端设置改动。 |

### 跨版本核对要点

- v0.2.22–v0.2.26 的上游 `VERSION` 曾滞后一版。合并后核对 `backend/cmd/server/VERSION`、源码版本解析和实际二进制 `-version`。
- 迁移按完整文件名和校验和识别。已部署的 `251_proxy_test_tasks.sql` 与两个 `251_group_*` 可以并存，保留原名和内容。
- `latency_checked_at` 取 `NodeCheckedAt`，普通代理旧缓存可回退到 `UpdatedAt`。独立的 `quality_checked` 不能让过期健康结果重新生效。
- 调度热快照刷新后，Composite 模型归属仍可能受短期缓存影响。
- Linux 续租测试 `TestInflightReservation_RenewalKeepsStreamingReservationAlive` 在 v0.2.29 升级前后均有偶发失败，v0.2.30 和 v0.2.32 已通过。若复现，保留失败证据并对照升级前代码。

### 查阅原始记录

在仓库根目录运行以下命令。第一条列出各次合并、升级前提交和上游提交，第二条读取本次精简前的完整记录。查看单次升级时，把第二条中的提交号换成对应的本地合并提交。

```sh
git log --first-parent --merges --format="%h %p %s" zcldev -- docs/zcldev-customizations.md
git show b25fb64c4:docs/zcldev-customizations.md
```

## 以后升级如何记录

**每次只替换“最近一次升级”，同步更新“待实机确认”。** 历次摘要保留为固定索引，后续合并通过 Git 历史追溯。每轮记录沿用上面的格式。

1. 写明日期、目标 tag 与提交、升级前 HEAD、备份引用和冲突数量。
2. 每项定制写一行，记录该次适配、验证结论和未覆盖行为。长期行为变化同步写回对应功能条目。
3. 汇总测试范围、失败与修复、跳过原因及证据位置。详细命令和日志留在合并提交说明或本地验证目录。已解决的待确认项从当前列表移除。

先运行各项定制回归，再按改动范围运行 CI 检查。后端见 [backend/Makefile](../backend/Makefile) 的 `test-unit` 和 `test-integration`。前端用 `pnpm --dir frontend exec vitest run <测试文件路径>` 运行指定测试，并执行 `lint:check` 和 `typecheck`。根目录的 `make test-frontend-critical` 只覆盖部分定制用例。

## 以后升级可复用的提示词

> 将上游仓库 https://github.com/Wei-Shaw/sub2api 的 `<目标 tag，例如 v0.2.22>` 通过 merge 合并到本地 `zcldev` 分支。
>
> 升级前记录 HEAD 并建立备份引用。读取 `docs/zcldev-customizations.md`，以升级前 `zcldev` 的最终代码为基准，保留全部有效的本地定制功能及相关配置，逐项处理冲突并验证。
>
> 上游已有等效实现的功能可以整合使用，需保持本清单约定的行为。检查清单之外的本地差异，并同步更新发生变化的实现位置、测试入口及兼容性说明。
>
> 按本文格式替换最近一次升级摘要，更新待实机确认项。完成后说明目标版本、冲突处理、各项定制功能验证结果及跳过原因。

## 定制功能维护

- 新增独立功能时增加功能编号、行为要求、关键位置、验证方式及来源提交；同一功能的后续修复合并到原条目。
- 功能调整时同步修订行为要求，避免旧提交描述与当前实现冲突；路径或测试重命名时更新链接。
- 上游吸收、替代或业务确认移除某项定制后，在对应条目记录版本、原因及验证结果，保留追溯信息。
- 本清单随仓库提交维护。以后升级请求引用清单和目标版本即可，提交 SHA 只需在新增或修订条目时登记。
