# 运维工单管理系统

基于 Go + Gin + GORM + MySQL 的运维工单全生命周期管理系统，支持工单 CRUD、审批流转、派单、超时检测和统计报表。

## 快速启动

```bash
# 1. 克隆项目
git clone <repo-url> && cd ops-ticket

# 2. 启动服务（含 MySQL）
docker-compose up -d

# 3. 浏览器访问
open http://localhost:8080
```

### 默认账号

| 角色 | 用户名 | 密码 |
|------|--------|------|
| 管理员 | admin | 123456 |
| 审批员 | approver | 123456 |
| 运维员 | operator | 123456 |

### 本地开发

```bash
# 启动 MySQL
docker-compose up -d mysql

# 运行服务
go run main.go

# 生成测试数据
go run scripts/seed.go
```

### 生成测试数据（可选）

```bash
go run scripts/seed.go
```

会创建 5 个用户（admin×1, approver×2, operator×2）、20 张覆盖所有状态的工单和对应操作日志。

## 技术栈

- **语言**: Go 1.22
- **Web框架**: Gin
- **ORM**: GORM
- **数据库**: MySQL 8.0
- **认证**: JWT（golang-jwt/jwt v5）
- **密码加密**: bcrypt

## 项目结构

```
ops-ticket/
├── main.go                 # 入口：初始化、定时任务、启动服务
├── config.yaml             # 配置文件
├── Dockerfile              # 多阶段构建
├── docker-compose.yml      # 容器编排
├── config/config.go        # 配置加载（支持环境变量覆盖）
├── database/db.go          # 数据库连接
├── model/                  # 数据模型
│   ├── user.go
│   ├── department.go
│   └── ticket.go
├── handler/                # HTTP 处理函数
│   ├── auth.go             # 登录
│   ├── user.go             # 用户信息
│   ├── ticket.go           # 工单 CRUD + 审批流转
│   └── report.go           # 统计报表
├── middleware/auth.go      # JWT 认证中间件
├── router/router.go        # 路由注册
├── static/                 # 前端页面
│   ├── login.html
│   ├── index.html
│   ├── tickets.html
│   └── ticket.html
└── scripts/seed.go         # 测试数据生成
```

## 接口文档

### 认证

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/login` | 账密登录，返回 JWT token |

请求：`{"username":"admin","password":"123456"}`

响应：`{"token":"eyJ...","expiresAt":"2026-06-07T..."}`

### 用户

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/me` | 获取当前用户信息（需 Bearer token） |

响应：`{"id":1,"username":"admin","real_name":"管理员","role":"admin","dept_name":"总部"}`

### 健康检查

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/ping` | 健康检查 |

响应：`{"message":"pong"}`

### 工单管理（均需 Bearer token）

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/tickets` | 创建工单 |
| GET | `/api/tickets` | 工单列表，支持 `?status=&type=&page=&size=` |
| GET | `/api/tickets/:id` | 工单详情（含操作日志） |
| PUT | `/api/tickets/:id` | 编辑工单（仅 draft/rejected 状态） |

**创建工单请求：**
```json
{
  "title": "服务器宕机故障",
  "description": "生产环境Web服务器无法访问",
  "type": "fault",
  "priority": "high",
  "dept_name": "技术部",
  "handler_id": 3,
  "deadline_at": "2026-06-10T12:00:00+08:00"
}
```

### 工单审批流转（均需 Bearer token）

| 方法 | 路径 | 角色 | 说明 |
|------|------|------|------|
| POST | `/api/tickets/:id/submit` | 任意 | 提交审批 draft/rejected → approving |
| POST | `/api/tickets/:id/approve` | approver | 审批通过 approving → approved |
| POST | `/api/tickets/:id/reject` | approver | 驳回（必填 comment）→ rejected |
| POST | `/api/tickets/:id/start` | operator | 开始处理 approved → in_progress |
| POST | `/api/tickets/:id/resolve` | operator | 完成回单（必填 comment）→ resolved |
| POST | `/api/tickets/:id/close` | 任意 | 关闭工单 resolved → closed |
| POST | `/api/tickets/:id/transfer` | 任意 | 转交工单给其他用户 |

**驳回请求：** `{"comment":"需求描述不够详细，请补充"}`

**转交请求：** `{"to_user_id":3,"reason":"转交给运维二组处理"}`

### 待办和超时

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/tickets/my-todo` | 我的待办（handler=我且未完结） |
| GET | `/api/tickets/timeout-warning` | 超时工单列表（is_timeout=true 且未完结） |

### 统计报表

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/reports/overview` | 概览统计（total/pending/resolved_today/timeout_count） |
| GET | `/api/reports/by-status` | 各状态工单数量分布 |
| GET | `/api/reports/daily?days=7` | 最近 N 天每天新建工单数 |

## 状态流转

```
draft ──submit──→ approving ──approve──→ approved ──start──→ in_progress
  │                    │                      │                   │
  └──reject──→ rejected ←──reject────────────┼───────────────────┤
       │                                      │                   │
       └──submit──→ approving                 │              resolve
                                              │                   │
                                        (任意状态)            resolved
                                              │                   │
                                              └───── close ───────┘
```

## 超时检测

服务内置定时任务，每 10 分钟扫描一次：

```sql
UPDATE tickets SET is_timeout = true
WHERE deadline_at < NOW() AND is_timeout = false
  AND status NOT IN ('resolved', 'closed')
```

控制台输出示例：`[cron] 更新超时工单 3 条`
