# 分组 OpenAI Fast 使用策略

管理员在创建或编辑 OpenAI / Composite 分组时，可以在“OpenAI Fast 模式”中设置“Fast 使用策略”。策略只作用于使用该分组、实际转发至 OpenAI 账号的请求。

| 策略 | API 值 | 行为 |
| --- | --- | --- |
| 允许 Fast | `allow` | 保持原有行为：客户端档位、分组强制加速及全局 Fast/Flex 策略继续生效。 |
| 自动降级为普通档位 | `downgrade` | 将 `fast` / `priority` / `ultrafast` 改为 `service_tier=default`，继续转发。 |
| 拒绝 Fast 请求 | `deny` | 拒绝客户端明确指定的 `fast` / `priority` / `ultrafast` 请求，普通请求继续转发。 |

两个限制模式均忽略分组“强制 Fast / Ultra Fast”和全局或用户专属的“强制 priority”设置。省略档位或指定 `auto` 时，明确发送 `default`，避免上游自动选择加速；`flex` 和 `scale` 保留。全局其他过滤/拒绝规则仍生效，过滤后使用 `default`。客户端别名 `fast`、大小写及首尾空白按现有归一化规则处理。

限制模式下，界面禁用两个强制加速开关并保留原值，恢复“允许”后沿用。免费 Fast 只控制计费，不赋予绕过限制的权限。Composite 分组中的其他平台不受影响。

## 管理 API

新增管理员分组字段 `openai_fast_policy`，可选值为 `allow`、`downgrade`、`deny`：

- `POST /api/v1/admin/groups` 接受该字段；省略或空字符串默认 `allow`。
- `PUT /api/v1/admin/groups/:id` 接受该字段；省略保留现值，空字符串恢复 `allow`。
- 管理员分组列表/详情/创建/更新响应包含该字段；用户侧分组 DTO 不暴露它。
- 复制分组保留策略；非 OpenAI / Composite 分组规范化为 `allow`。
- 显式非法值返回 HTTP 400，错误代码为 `INVALID_OPENAI_FAST_POLICY`。

例如仅关闭分组 7 的加速请求：

```http
PUT /api/v1/admin/groups/7
Content-Type: application/json

{"openai_fast_policy":"deny"}
```

## 网关与生效时间

覆盖 Responses、compact、Chat Completions、Messages 兼容转换、自动透传和 WebSocket `response.create`（首帧及后续帧）。Messages 的 Fast beta 标记也按加速请求处理。

拒绝时，Responses / Chat 返回 HTTP 403 `permission_error`；Messages 使用对应的 403 `forbidden_error`；WebSocket 返回 `policy_violation` 错误事件，对应请求不转发。已提交 SSE 响应头时沿用现有失败事件格式。

保存后新请求生效。已建立的 WebSocket 会话保留原配置，客户端需重连。迁移 `253_group_openai_fast_policy.sql` 为已有分组默认设置 `allow`，增加枚举检查并扩展鉴权缓存失效触发器；鉴权快照升级至 v29。

## 本地验证

```powershell
cd backend
go test -tags=unit ./internal/service ./internal/handler/admin ./internal/handler/dto ./internal/server/middleware ./migrations -run 'GroupOpenAIFastPolicy|APIKeyAuthEnforcesGroupOpenAIFastPolicy|ApplyOpenAIFastPolicy|WSResponseCreate|GroupRequestOpenAIFastPolicy|GroupMapper|DuplicateGroup'
cd ../frontend
pnpm exec vitest run src/views/admin/__tests__/GroupsView.openaiForcedTier.spec.ts src/views/admin/__tests__/groupsOpenAIFast.spec.ts src/i18n/__tests__/localeKeyCompleteness.spec.ts
pnpm run typecheck
```

数据库投影和直接 SQL 修改触发失效的集成测试需要可用的 PostgreSQL / Docker 测试环境，见仓库现有 integration 测试配置。
