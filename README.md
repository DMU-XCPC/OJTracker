# OJTracker

OJTracker 是一款使用 Go 开发的算法竞赛账号管理与追踪服务。通过统一用户 ID 关联多个平台账号，提供竞赛资料与评分查询，并支持定时更新和按需刷新。目前支持 Codeforces 和 AtCoder。

## 功能

- **用户管理** — 创建、查询、改名和删除用户，为每位用户分配唯一 ID。
- **账号关联** — 为用户绑定、替换或解绑各平台账号。
- **资料查询** — 通过 REST API 查询用户的全部平台资料，或读取指定平台的最近成功快照。
- **题目完成状态** — 自动同步并查询用户在 Codeforces 和 AtCoder 上的题目完成状态（已通过、尝试中、未尝试），支持列表筛选、批量查询和单题查询。
- **自动更新** — 按全局配置定时更新所有用户的账号资料与题目完成状态，也可主动刷新指定用户。
- **数据持久化** — 使用 GORM 与内嵌 SQLite 保存用户、绑定关系和快照。更新失败时保留最近成功的数据，并记录错误。

## 文档

- [API 调用指南](docs/API.md)
- [Codeforces 示例](docs/platforms/codeforces.md)
- [AtCoder 示例](docs/platforms/atcoder.md)
- [SQLite 表结构](docs/database.md)

## 许可

项目采用 [MIT License](LICENSE)。
