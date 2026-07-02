# 运维工单管理系统 - 设计文档

## 1、引言

### 1.1 编写目的

本文档描述运维工单管理系统的整体架构设计、模块划分、接口规范及数据库设计。目标读者为项目开发人员、运维部署人员及后续维护者。

系统面向 IT 运维团队，提供工单的创建、审批流转、派单、超时检测及统计报表的全生命周期管理能力。

### 1.2 概要设计

**技术选型：**

| 层次 | 技术 | 说明 |
|------|------|------|
| 语言 | Go 1.22 | 编译型，单二进制部署 |
| Web 框架 | Gin v1.9 | 轻量级 HTTP 框架 |
| ORM | GORM v1.25 | AutoMigrate + CRUD |
| 数据库 | MySQL 8.0 | 关系型存储 |
| 认证 | JWT (golang-jwt/jwt v5) | 无状态 Token 认证，24h 有效期 |
| 密码 | bcrypt | 不可逆哈希 |
| 前端 | 原生 HTML/CSS/JS | 零依赖，内嵌 static/ 目录 |
| 部署 | Docker + docker-compose | 一键启动 MySQL + App |

**设计原则：**
- 分层架构：config → database → model → handler → middleware → router
- 状态机驱动：工单流转由 `canTransit(from, to)` 函数集中校验
- 操作可追溯：每次状态变更同步写入 TicketLog
- 配置灵活：config.yaml 为基础，环境变量覆盖（适配 Docker）
- 前端零依赖：原生 fetch + DOM 操作，无框架

### 1.3 业务流程图

```
┌─────────────────────────────────────────────────────────────────────────┐
│                          工单生命周期状态机                                │
│                                                                          │
│   ┌──────┐  submit   ┌───────────┐  approve  ┌──────────┐  start        │
│   │draft │──────────→│ approving │──────────→│ approved │──────────┐    │
│   └──┬───┘           └─────┬─────┘           └────┬─────┘          │    │
│      │                    │                      │                │    │
│      │                    │ reject               │ reject         │    │
│      │                    ▼                      ▼                ▼    │
│      │              ┌──────────────────────────────────┐  ┌────────────┐│
│      └───reject────→│            rejected              │  │in_progress ││
│                     └──────────────────────────────────┘  └─────┬──────┘│
│                              │                                  │       │
│                              │ submit                           │resolve│
│                              ▼                                  ▼       │
│                        ┌───────────┐                      ┌──────────┐  │
│                        │ approving │                      │ resolved │  │
│                        └───────────┘                      └────┬─────┘  │
│                                                               │ close   │
│                                                               ▼         │
│                                                          ┌──────────┐   │
│                                                          │  closed  │   │
│                                                          └──────────┘   │
│                                                                          │
│   角色权限:                                                               │
│   ┌──────────┬────────────────────────────────────────────┐              │
│   │  admin   │ 全部操作                                    │              │
│   │approver  │ approve / reject                            │              │
│   │operator  │ start / resolve                             │              │
│   │  任意    │ create / submit / close / transfer / 查看    │              │
│   └──────────┴────────────────────────────────────────────┘              │
└─────────────────────────────────────────────────────────────────────────┘
```

```
┌──────────────────────────────────────────────────────────────────┐
│                       系统交互流程                                 │
│                                                                   │
│  用户 ──→ 登录 (JWT) ──→ 首页仪表盘                                │
│                           │                                       │
│              ┌────────────┼────────────┐                          │
│              ▼            ▼            ▼                          │
│          创建工单     工单列表     我的待办                         │
│              │            │            │                          │
│              ▼            ▼            ▼                          │
│          填写表单    筛选/分页    快捷入口                          │
│              │            │            │                          │
│              └────────────┼────────────┘                          │
│                           ▼                                       │
│                      工单详情页                                    │
│                    (信息 + 日志 + 操作按钮)                          │
│                           │                                       │
│              ┌────────────┼────────────┐                          │
│              ▼            ▼            ▼                          │
│           提交审批     审批通过      开始处理                        │
│              │            │            │                          │
│              ▼            ▼            ▼                          │
│          [状态流转 + 写操作日志 + 通知]                               │
│                           │                                       │
│                           ▼                                       │
│                   回单 → 关闭                                      │
│                                                                   │
│   辅助功能:                                                        │
│   - 转交: 更新 handler_id                                         │
│   - 驳回: 任意非终态 → rejected，可编辑后重新提交                    │
│   - 超时检测: 每 10min 扫描 deadline_at < NOW() 的工单               │
└──────────────────────────────────────────────────────────────────┘
```

## 2、系统总体结构设计

```
┌──────────────────────────────────────────────────────────────┐
│                         前端 (static/)                         │
│               login.html / index.html / tickets.html           │
│                         ticket.html                            │
│                   (原生 HTML + CSS + JS)                        │
│                   fetch API → JWT Bearer                       │
└──────────────────────────┬───────────────────────────────────┘
                           │ HTTP :8080
┌──────────────────────────▼───────────────────────────────────┐
│                      Gin Router (router/)                      │
│  ┌──────────┐  ┌──────────────┐  ┌────────────────────────┐  │
│  │ /api/*   │  │ /static/*    │  │ / → 302 /static/login  │  │
│  │ 业务 API │  │ 静态文件服务  │  │ 根路径跳转              │  │
│  └──────────┘  └──────────────┘  └────────────────────────┘  │
└──────────────────────────┬───────────────────────────────────┘
                           │
        ┌──────────────────┼──────────────────┐
        ▼                  ▼                  ▼
┌──────────────┐  ┌──────────────┐  ┌──────────────┐
│  middleware/ │  │   handler/   │  │   handler/   │
│   auth.go    │  │   auth.go    │  │  ticket.go   │
│  JWT 校验    │  │   登录认证    │  │  工单CRUD     │
│  Bearer提取  │  │   bcrypt比对  │  │  状态流转     │
│  注入上下文   │  │   JWT签发    │  │  角色守卫     │
└──────────────┘  └──────────────┘  └──────────────┘
                           │
        ┌──────────────────┼──────────────────┐
        ▼                  ▼                  ▼
┌──────────────┐  ┌──────────────┐  ┌──────────────┐
│   handler/   │  │   handler/   │  │    main.go    │
│   user.go    │  │  report.go   │  │  seed + cron  │
│  当前用户信息 │  │  统计报表     │  │  初始化/定时   │
└──────────────┘  └──────────────┘  └──────────────┘
                           │
                           ▼
┌──────────────────────────────────────────────────────────────┐
│                        model/ (GORM)                           │
│              User / Department / Ticket / TicketLog            │
└──────────────────────────┬───────────────────────────────────┘
                           │
┌──────────────────────────▼───────────────────────────────────┐
│                     database/db.go (gorm.Open)                  │
│                        MySQL 8.0                               │
└──────────────────────────────────────────────────────────────┘
```

**目录分层职责：**

| 层 | 目录 | 职责 |
|---|------|------|
| 配置层 | `config/` | 加载 yaml + 环境变量覆盖，单例 Config |
| 数据层 | `database/` | GORM 连接初始化，暴露 `DB` 全局句柄 |
| 模型层 | `model/` | GORM Model 定义，对应数据库表结构 |
| 处理层 | `handler/` | HTTP 请求处理，参数校验，业务逻辑，角色守卫 |
| 中间件层 | `middleware/` | JWT 解析校验，用户信息注入 gin.Context |
| 路由层 | `router/` | 路由注册，分组管理（公开/鉴权），静态文件挂载 |
| 入口 | `main.go` | 初始化链：config → DB → AutoMigrate → seed → cron → router.Run |
| 前端 | `static/` | 4 个 HTML 页面，fetch 调用后端 API |
| 脚本 | `scripts/` | seed.go 测试数据生成 |

## 3、类图及接口设计

### 3.1 核心模型（GORM）

```
┌──────────────────────────┐
│          User            │
├──────────────────────────┤
│ ID          uint         │── primary key
│ Username    string       │── unique index
│ RealName    string       │
│ Password    string       │── bcrypt, json:"-"
│ Role        string       │── admin/approver/operator
│ DeptName    string       │
│ CreatedAt   time.Time    │
└──────────────────────────┘
        │
        │ CreatorID / HandlerID
        ▼
┌──────────────────────────┐       ┌──────────────────────────┐
│         Ticket           │       │        TicketLog         │
├──────────────────────────┤       ├──────────────────────────┤
│ ID          uint         │──┐    │ ID           uint        │
│ TicketNo    string       │  │    │ TicketID     uint        │── FK → Ticket.ID
│ Title       string       │  │    │ OperatorID   uint        │
│ Description string       │  │    │ OperatorName string      │
│ Type        string       │  │    │ Action       string      │── create/submit/approve/...
│ Priority    string       │  │    │ Comment      string      │
│ Status      string       │  └──→│ CreatedAt    time.Time   │
│ CreatorID   uint         │       └──────────────────────────┘
│ HandlerID   *uint        │
│ DeptName    string       │
│ Remark      string       │
│ DeadlineAt  *time.Time   │
│ IsTimeout   bool         │
│ CreatedAt   time.Time    │
│ UpdatedAt   time.Time    │
└──────────────────────────┘

┌──────────────────────────┐
│       Department         │
├──────────────────────────┤
│ ID          uint         │
│ Name        string       │
│ ParentID    *uint        │── 自引用三级(省/市/县)
│ CreatedAt   time.Time    │
└──────────────────────────┘
```

### 3.2 状态机设计

```go
// handler/ticket.go
var transitions = map[string]map[string]bool{
    "draft":       {"approving": true},
    "approving":   {"approved": true, "rejected": true},
    "approved":    {"in_progress": true, "rejected": true},
    "in_progress": {"resolved": true, "rejected": true},
    "resolved":    {"closed": true, "rejected": true},
    "rejected":    {"approving": true},    // 重新提交
    "closed":      {},                     // 终态
}

func canTransit(from, to string) bool {
    // reject 特例：可从任意非终态流转（closed/rejected 除外）
    if to == "rejected" && from != "closed" && from != "rejected" {
        return true
    }
    allowed, ok := transitions[from]
    return ok && allowed[to]
}
```

### 3.3 完整 API 列表

**公开接口（无需认证）：**

| 方法 | 路径 | 说明 | 请求/响应 |
|------|------|------|-----------|
| POST | `/api/login` | 账密登录 | req: `{username, password}` → res: `{token, expiresAt}` |
| GET | `/api/ping` | 健康检查 | res: `{message:"pong"}` |

**需认证接口（Bearer Token）：**

| 方法 | 路径 | 角色 | 说明 |
|------|------|------|------|
| GET | `/api/me` | 任意 | 当前用户信息 |
| POST | `/api/tickets` | 任意 | 创建工单 (draft) |
| GET | `/api/tickets` | 任意 | 列表 ?status&type&page&size |
| GET | `/api/tickets/:id` | 任意 | 详情 + 操作日志 |
| PUT | `/api/tickets/:id` | 任意 | 编辑 (仅 draft/rejected) |
| POST | `/api/tickets/:id/submit` | 任意 | 提交 → approving |
| POST | `/api/tickets/:id/approve` | approver | 通过 → approved |
| POST | `/api/tickets/:id/reject` | approver | 驳回 → rejected |
| POST | `/api/tickets/:id/start` | operator | 开始 → in_progress |
| POST | `/api/tickets/:id/resolve` | operator | 回单 → resolved |
| POST | `/api/tickets/:id/close` | 任意 | 关闭 → closed |
| POST | `/api/tickets/:id/transfer` | 任意 | 转交 handler |
| GET | `/api/tickets/my-todo` | 任意 | 我的待办 |
| GET | `/api/tickets/timeout-warning` | 任意 | 超时预警列表 |
| GET | `/api/reports/overview` | 任意 | 概览统计 |
| GET | `/api/reports/by-status` | 任意 | 状态分布 |
| GET | `/api/reports/daily` | 任意 | 每日趋势 ?days=7 |

**错误码规范：**

| HTTP 状态码 | 场景 |
|-------------|------|
| 200/201 | 成功 |
| 400 | 参数校验失败 / 状态流转非法 |
| 401 | 未认证 / Token 过期 / 格式错误 |
| 403 | 角色权限不足 |
| 404 | 资源不存在 |
| 500 | 服务端错误 |

**鉴权流程：**

```
Authorization: Bearer <JWT>
        │
        ▼
┌─────────────────┐
│ AuthMiddleware   │
│ 1. 提取 Header  │── 无 → 401
│ 2. 解析 Bearer  │── 格式错 → 401
│ 3. 验证签名     │── 无效 → 401
│ 4. 提取 Claims  │── 失败 → 401
│ 5. Set context  │── user_id, username, role
└─────────────────┘
        │
        ▼
   Handler 读取 c.GetUint("user_id") / c.GetString("role")
        │
        ▼
   角色守卫判断 (handler 层 if/else)
```

## 4、数据库设计

### 4.1 ER 图

```
┌──────────┐         ┌──────────────────┐         ┌──────────┐
│   User   │         │     Ticket       │         │TicketLog │
├──────────┤         ├──────────────────┤         ├──────────┤
│ id (PK)  │──┐      │ id (PK)          │         │ id (PK)  │
│ username │  │      │ ticket_no (UQ)   │      ┌─│ticket_id │
│ real_name│  │──┐   │ title            │      │ │operator_id
│ password │  │  │   │ description      │      │ │operator_n│
│ role     │  │  │   │ type             │      │ │action    │
│ dept_name│  │  │   │ priority         │      │ │comment   │
│ created_at│ │  │   │ status           │      │ │created_at│
└──────────┘  │  │   │ creator_id (FK)──┼──┐   │ └──────────┘
              │  │   │ handler_id (FK)──┼──┤   │
              │  │   │ dept_name        │  │   │
              │  │   │ remark           │  │   │
              │  │   │ deadline_at      │  │   │
              │  │   │ is_timeout       │  │   │
              │  │   │ created_at       │  │   │
              │  │   │ updated_at       │  │   │
              │  │   └──────────────────┘  │   │
              │  └─────────────────────────┘   │
              └────────────────────────────────┘

┌──────────────┐
│  Department  │
├──────────────┤
│ id (PK)      │
│ name         │
│ parent_id ───┼──→ Department.id (自引用，三级: 省/市/县)
│ created_at   │
└──────────────┘
```

### 4.2 表结构 DDL

```sql
-- users
CREATE TABLE users (
    id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username   VARCHAR(64)  NOT NULL UNIQUE,
    real_name  VARCHAR(64)  NOT NULL,
    password   VARCHAR(256) NOT NULL,
    role       VARCHAR(32)  NOT NULL DEFAULT 'operator',
    dept_name  VARCHAR(128),
    created_at DATETIME
);

-- departments
CREATE TABLE departments (
    id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(128) NOT NULL,
    parent_id  BIGINT UNSIGNED,
    created_at DATETIME,
    INDEX idx_parent_id (parent_id)
);

-- tickets
CREATE TABLE tickets (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    ticket_no   VARCHAR(32)  NOT NULL UNIQUE,
    title       VARCHAR(256) NOT NULL,
    description TEXT,
    type        VARCHAR(16)  NOT NULL,          -- fault / demand
    priority    VARCHAR(16)  NOT NULL DEFAULT 'medium', -- high/medium/low
    status      VARCHAR(32)  NOT NULL DEFAULT 'draft',
    creator_id  BIGINT UNSIGNED NOT NULL,
    handler_id  BIGINT UNSIGNED,
    dept_name   VARCHAR(128),
    remark      TEXT,
    deadline_at DATETIME,
    is_timeout  TINYINT(1)   DEFAULT 0,
    created_at  DATETIME,
    updated_at  DATETIME
);

-- ticket_logs
CREATE TABLE ticket_logs (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    ticket_id     BIGINT UNSIGNED NOT NULL,
    operator_id   BIGINT UNSIGNED NOT NULL,
    operator_name VARCHAR(64)  NOT NULL,
    action        VARCHAR(32)  NOT NULL,         -- create/submit/approve/...
    comment       TEXT,
    created_at    DATETIME,
    INDEX idx_ticket_id (ticket_id)
);
```

### 4.3 索引设计

| 表 | 索引 | 类型 | 说明 |
|----|------|------|------|
| users | `username` | UNIQUE | 登录查询 |
| tickets | `ticket_no` | UNIQUE | 工单编号唯一 |
| tickets | `(status)` | 隐式 | 列表过滤高频字段 |
| tickets | `(type)` | 隐式 | 列表过滤 |
| tickets | `(handler_id)` | 隐式 | 我的待办查询 |
| tickets | `(is_timeout, status)` | 隐式 | 超时扫描 |
| ticket_logs | `ticket_id` | INDEX | 工单日志关联查询 |
| departments | `parent_id` | INDEX | 部门树查询 |

### 4.4 工单状态枚举

| 状态 | 英文 | 说明 |
|------|------|------|
| 草稿 | `draft` | 新建未提交 |
| 待提交 | `submitting` | 保留状态 |
| 审批中 | `approving` | 等待审批人操作 |
| 已审批 | `approved` | 审批通过，待处理 |
| 处理中 | `in_progress` | 运维人员处理中 |
| 已解决 | `resolved` | 运维回单完成 |
| 已关闭 | `closed` | 终态 |
| 已驳回 | `rejected` | 审批驳回，可重新提交 |

### 4.5 操作日志 Action 枚举

| Action | 说明 | 触发接口 |
|--------|------|----------|
| `create` | 创建工单 | POST /api/tickets |
| `update` | 编辑工单 | PUT /api/tickets/:id |
| `submit` | 提交审批 | POST .../submit |
| `approve` | 审批通过 | POST .../approve |
| `reject` | 驳回 | POST .../reject |
| `start` | 开始处理 | POST .../start |
| `resolve` | 完成回单 | POST .../resolve |
| `close` | 关闭工单 | POST .../close |
| `transfer` | 转交 | POST .../transfer |

## 5、其他

### 5.1 部署架构

```
┌─────────────────────────────────────────────┐
│                  Docker Host                 │
│                                              │
│  ┌──────────────────┐  ┌──────────────────┐ │
│  │  ops-ticket-app  │  │ ops-ticket-mysql │ │
│  │    :8080 (HTTP)  │──│    :3306         │ │
│  │    Go 1.22       │  │    MySQL 8.0     │ │
│  │    Alpine Linux  │  │                  │ │
│  └──────────────────┘  └────────┬─────────┘ │
│                                 │            │
│                         ┌───────▼───────┐    │
│                         │  mysql_data   │    │
│                         │   (volume)    │    │
│                         └───────────────┘    │
└─────────────────────────────────────────────┘
```

### 5.2 配置项说明

| 配置项 | 默认值 | 环境变量 | 说明 |
|--------|--------|----------|------|
| `server.port` | 8080 | `SERVER_PORT` | 服务端口 |
| `database.host` | 127.0.0.1 | `DB_HOST` | 数据库地址 |
| `database.port` | 3306 | `DB_PORT` | 数据库端口 |
| `database.user` | root | `DB_USER` | 数据库用户 |
| `database.password` | root123 | `DB_PASS` | 数据库密码 |
| `database.dbname` | ops_ticket | `DB_NAME` | 数据库名 |
| `jwt.secret` | ops-ticket-secret-key-2024 | `JWT_SECRET` | JWT 签名密钥 |
| `jwt.expire_hours` | 24 | - | Token 有效期(小时) |

加载优先级：`默认值 → config.yaml → 环境变量覆盖`

### 5.3 安全设计

| 措施 | 实现 |
|------|------|
| 密码存储 | bcrypt 哈希，`json:"-"` 禁止序列化输出 |
| JWT 认证 | HS256 签名，24h 过期，Bearer 头传输 |
| 角色鉴权 | handler 层显式校验 role，非法返回 403 |
| SQL 注入防护 | GORM 参数化查询 |
| 静态文件 | 只读文件服务，无目录列表 |

### 5.4 定时任务

- **超时检测**：每 10 分钟执行 `scanTimeout()`，扫描 `deadline_at < NOW()` 且未完结的工单，标记 `is_timeout=true`
- **启动触发**：服务启动时立即执行一次扫描
- **日志**：`fmt.Printf("[cron] 更新超时工单 %d 条\n", affected)`

### 5.5 扩展预留

| 预留点 | 说明 |
|--------|------|
| Department.parent_id | 自引用三级部门（省/市/县），为后续组织架构扩展预留 |
| TicketLog | 完整操作轨迹，可扩展通知/消息推送 |
| JWT Claims | 已注入 user_id/username/role，可扩展部门权限 |
| 配置环境变量 | Docker 部署时无需 config.yaml，纯环境变量即可启动 |
