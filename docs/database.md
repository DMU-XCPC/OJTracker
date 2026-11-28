# SQLite 表结构

OJTracker 使用 SQLite 持久化数据，通过 GORM 读写。服务启动时执行内嵌 SQL，创建表并转换旧版快照。数据库路径由 service.cfg 中的 database 指定，相对路径以进程启动目录为基准。[建表与迁移脚本](../internal/sqlite/schema.sql)

## users

保存服务内的用户标识和显示名称。

| 字段 | SQLite 类型 | 约束 | 含义 |
|---|---|---|---|
| id | TEXT | PRIMARY KEY、NOT NULL | 服务生成的 128 位随机标识，以 32 位十六进制字符串表示 |
| name | TEXT | NOT NULL | 用户显示名称，允许重名，可修改 |

API 会去除名称首尾空白，要求名称非空且不超过 256 字节。改名后用户 ID 保持稳定。

## accounts

保存用户的平台账号绑定及最近一次成功更新的快照。

| 字段 | SQLite 类型 | 约束 | 含义 |
|---|---|---|---|
| user_id | TEXT | NOT NULL、外键 users.id | 绑定所属用户 |
| platform | TEXT | NOT NULL | 平台标识，目前支持 codeforces、atcoder |
| handle | TEXT | NOT NULL | 对应平台的账号名 |
| revision | TEXT | NOT NULL | 绑定版本，用于校验异步抓取结果的写入目标 |
| profile | TEXT | 可空、JSON 有效性校验 | 平台专属快照 |
| updated_at | TEXT | 可空 | 最近一次成功更新时间，采用 UTC RFC3339Nano 格式 |
| last_error | TEXT | 可空 | 最近一次更新的错误信息 |

user_id 与 platform 构成复合主键，因此每位用户在每个平台最多绑定一个账号。外键配置为 ON DELETE CASCADE，删除用户时会级联删除其绑定和快照。

profile 的约束为 `CHECK(profile IS NULL OR json_valid(profile))`。数据库校验 JSON 格式，具体字段由各平台适配器定义。字段说明和响应示例见 [Codeforces 文档](platforms/codeforces.md) 与 [AtCoder 文档](platforms/atcoder.md)。

## problem_statuses

保存用户在各平台上已提交题目的完成状态快照。

| 字段 | SQLite 类型 | 约束 | 含义 |
|---|---|---|---|
| user_id | TEXT | NOT NULL、复合外键 accounts(user_id, platform) | 所属用户 |
| platform | TEXT | NOT NULL、复合外键 accounts(user_id, platform) | 平台标识（codeforces、atcoder） |
| problem_id | TEXT | NOT NULL | 规范化后的平台题目编号（如 `1900A`、`abc380_a`） |
| status | TEXT | NOT NULL、`CHECK(status IN ('solved','attempted'))` | 题目状态：`solved`（已通过）或 `attempted`（有提交但未通过） |
| attempts | INTEGER | NOT NULL | 该题累计提交次数 |
| last_verdict | TEXT | 可空 | 最近一次提交的评测结果（如 `OK`、`WRONG_ANSWER`、`AC`、`WA`） |
| solved_at | TEXT | 可空 | 首次通过时间，采用 UTC RFC3339 格式 |
| last_submitted_at | TEXT | 可空 | 最近一次提交时间，采用 UTC RFC3339 格式 |

`(user_id, platform, problem_id)` 为复合主键。外键配置为 `ON DELETE CASCADE`，解绑账号或删除用户时自动清理；更换绑定账号时由事务同步清空旧缓存。

## problem_syncs

记录各绑定最近一次题目完成状态的同步时间与错误信息。

| 字段 | SQLite 类型 | 约束 | 含义 |
|---|---|---|---|
| user_id | TEXT | NOT NULL、复合外键 accounts(user_id, platform) | 所属用户 |
| platform | TEXT | NOT NULL、复合外键 accounts(user_id, platform) | 平台标识 |
| updated_at | TEXT | 可空 | 最近一次成功同步时间，采用 UTC RFC3339Nano 格式 |
| last_error | TEXT | 可空 | 最近一次同步的错误信息 |

同步失败时保留已有 `problem_statuses` 与 `updated_at`，仅更新 `last_error`。
