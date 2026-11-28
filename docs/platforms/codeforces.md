# Codeforces API 示例

先创建服务用户，并在当前 shell 设置 `base` 和 `id`。下列账号与评分快照均为示例。[创建用户与通用错误说明](../API.md)

## 绑定账号

将 Codeforces 用户名作为 `handle` 传入。

```sh
curl -i -X PUT "$base/users/$id/accounts/codeforces" \
  -H 'Content-Type: application/json' -d '{"handle":"cf_demo"}'
```

成功返回 `204 No Content`，响应体为空。账号的可用性在刷新时确认。

## 刷新该用户的所有绑定

```sh
curl -i -X POST "$base/users/$id/refresh"
```

请求体为空。服务等待所有已绑定平台完成本轮尝试，然后返回结果。全部成功时为 `200 OK`。

```json
{"errors":{}}
```

## 查询Codeforces快照

```sh
curl -i "$base/users/$id/accounts/codeforces"
```

GET 请求体为空。成功响应为 `200 OK`。

```json
{
  "platform": "codeforces",
  "handle": "cf_demo",
  "profile": {
    "handle": "cf_demo",
    "email": null,
    "vkId": null,
    "openId": null,
    "firstName": null,
    "lastName": null,
    "country": null,
    "city": null,
    "organization": null,
    "contribution": 3,
    "rank": "expert",
    "rating": 1720,
    "maxRank": "expert",
    "maxRating": 1830,
    "lastOnlineTimeSeconds": 1735689600,
    "registrationTimeSeconds": 1672531200,
    "friendOfCount": 12,
    "avatar": "https://example.org/avatar.png",
    "titlePhoto": "https://example.org/title.png"
  },
  "updated_at": "2025-01-02T01:02:03Z",
  "last_error": null
}
```

profile 来自 Codeforces 的 user.info。rank 和 maxRank 是当前和历史最高称号。两个以 TimeSeconds 结尾的字段使用 Unix 秒。个人资料和评级中的可选字段可为 null。

## 查询题目完成状态

题目完成状态来自 Codeforces 的 `user.status`，题目编号规范化为 `<contestId><index>`（例如 `1900A`、`4A`；无 `contestId` 时使用 `<problemsetName>:<index>`）。

查询全部已提交题目的完成状态（支持 `?status=solved`、`?status=attempted` 或 `?ids=1900A,1900B`）：

```sh
curl -i "$base/users/$id/accounts/codeforces/problems?ids=1900A,1900B"
```

成功响应为 `200 OK`：

```json
{
  "platform": "codeforces",
  "handle": "cf_demo",
  "solved_count": 1,
  "attempted_count": 0,
  "problems": [
    {
      "problem_id": "1900A",
      "status": "solved",
      "attempts": 2,
      "last_verdict": "OK",
      "solved_at": "2024-11-16T12:00:00Z",
      "last_submitted_at": "2024-11-16T12:00:00Z"
    },
    {
      "problem_id": "1900B",
      "status": "unattempted",
      "attempts": 0,
      "last_verdict": null,
      "solved_at": null,
      "last_submitted_at": null
    }
  ],
  "updated_at": "2025-01-02T01:02:04Z",
  "last_error": null
}
```

查询单道题目的完成状态：

```sh
curl -i "$base/users/$id/accounts/codeforces/problems/1900A"
```

成功响应为 `200 OK`：

```json
{
  "platform": "codeforces",
  "handle": "cf_demo",
  "problem": {
    "problem_id": "1900A",
    "status": "solved",
    "attempts": 2,
    "last_verdict": "OK",
    "solved_at": "2024-11-16T12:00:00Z",
    "last_submitted_at": "2024-11-16T12:00:00Z"
  },
  "updated_at": "2025-01-02T01:02:04Z",
  "last_error": null
}
```

## 解绑账号

```sh
curl -i -X DELETE "$base/users/$id/accounts/codeforces"
```

请求体为空。成功返回 `204 No Content`，响应体为空。再次查询该绑定会返回 `404` 和 `{"error":"platform_not_bound"}`。
