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