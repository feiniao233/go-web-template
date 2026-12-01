# go-web-template

可裁剪的 Go Web 服务脚手架：Gin、GORM、PostgreSQL/MySQL、ClickHouse/TDengine、Redis、MQTT、Redis Stream、可选前端嵌入、显式 SQL 迁移和优雅退出。脚手架仓库保留全部适配器，创建项目时只留下所选实现。

## 创建项目

复制脚手架后，在新项目目录执行一次初始化：

```sh
go run ./cmd/scaffold \
  -module github.com/example/device-service \
  -name device-service \
  -database mysql \
  -telemetry clickhouse \
  -redis=true \
  -mqtt=true \
  -redis-stream=true \
  -frontend=ui-sdk
```

支持的选择：

```text
-database  postgres | mysql | none
-telemetry clickhouse | tdengine | none
-redis     true | false
-mqtt      true | false
-redis-stream true | false（要求 -redis=true）
-frontend  ui-sdk | embed | none
```

初始化器会先打印裁剪清单；可加 `-dry-run` 只预览。正式执行会在临时副本中替换 module、生成装配和 Compose、裁剪组件并运行 `gofmt`、`go mod tidy` 和 `go test ./...`，通过后再应用结果。选择 `-database=none` 时会一起裁掉 Notes 示例、Swagger 中的笔记接口和 GORM。它不会初始化 Git 或提交代码。

新项目的 README 按所选组件从 `cmd/scaffold/readme.md.tmpl` 生成，包含对应的运行参数、目录、迁移命令和完整使用示例。初始化时会覆盖复制来的 README；项目说明可在初始化完成后补充。`-dry-run` 不会修改 README。

本地可以用 `bash scripts/verify-scaffold.sh <postgres|mysql-ui|none>` 复现 CI 的生成检查。

## 运行

要求 Go 1.27。未初始化的模板默认使用 PostgreSQL 和可选 Redis；生成项目会要求已选择的业务库和采集库提供 DSN，并把它们注册到 `/ready`。

```sh
make run
curl http://localhost:8080/health
curl 'http://localhost:8080/api/v1/notes?page=1&page_size=20'
```

启用 PostgreSQL：

```sh
docker compose up -d
export DATABASE_DSN='postgres://postgres:postgres@localhost:5432/app?sslmode=disable'
export REDIS_URL='redis://localhost:6379/0'
make run
```

YAML 配置按 `http`、`database`、`telemetry`、`redis`、`mqtt`、`cors` 和 `log` 两级分组，参考 `config.example.yaml`。环境变量仍使用 `HTTP_ADDR`、`DATABASE_DSN` 这类扁平名称。

`config.yaml` 是主配置源，进程环境变量用于部署覆盖。优先级为：进程环境变量 > `config.yaml` > 代码内安全默认值。程序不读取 `.env` 文件。

部署时可显式指定文件路径：

```sh
server -config /etc/my-service/config.yaml
```

也可以使用 `CONFIG_FILE` 设置默认路径。所有 YAML 配置均可通过对应的系统环境变量覆盖；流式接口可将 `HTTP_WRITE_TIMEOUT` 设为 `0s`。

如需区分开发和交付环境，可维护外部的 `configs/dev.yaml`、`configs/release.yaml`，启动时通过 `-config` 明确选择。脚手架不把环境配置嵌入二进制：程序本身已有安全默认值，地址、账号和密钥继续外置，避免修改配置必须重新构建以及敏感值进入二进制。

日志默认以 JSON 输出到 stdout；设置 `LOG_FILE` 后会同时写入 stdout 和自动轮转的日志文件。调用方传入的合法 `X-Request-ID` 会被保留并写入请求上下文，否则服务生成 UUID；业务代码可通过 `requestid.FromContext(ctx)` 读取。

`HTTP_CRUD_TIMEOUT`（YAML 中的 `http.crud_timeout`）为普通业务路由设置处理期限，默认 `5s`，须大于零。等数据库连接和执行 SQL 共用这段时间，笔记接口超时返回 HTTP 503。健康检查和 Swagger 使用各自的路由。

`HTTP_PREFIX` 默认 `/api/v1`，只作用于业务路由；`/health`、`/ready`、`/version` 始终位于根路径。CORS 默认允许所有来源且不携带凭据；生产环境如开启凭据，必须配置明确来源。数据库连接池和 GORM 慢查询日志可通过 `DB_*` 环境变量调整。

## 目录结构

```text
cmd/server                 进程入口与信号处理
internal/bootstrap         手工依赖装配、启动、关闭和资源清理
internal/config            系统环境变量与 YAML 配置
internal/httpapi           Gin 总路由
internal/httpapi/middleware 通用 HTTP 中间件
internal/httpapi/response  统一响应
internal/httpapi/system    健康检查与版本接口
internal/httpapi/note      Notes Handler 与路由
internal/note              Notes 的模型和数据访问
internal/platform/database GORM 公共层及 PostgreSQL/MySQL Adapter
internal/platform/clickhouse ClickHouse Native Client
internal/platform/tdengine TDengine WebSocket Client
internal/platform/redis    可选 Redis 客户端，可用于缓存和 Redis Stream
internal/platform/mqtt     MQTT 3.1.1 客户端、重连、发布和订阅
internal/platform/redisstream Redis Stream Consumer Group 消费器
internal/platform/logging  JSON 日志和文件轮转
internal/integration       MQTT 等外部集成的启动、就绪检查和关闭
internal/httpapi/frontend  可选的前端静态资源和 SPA fallback
internal/requestid         Request ID 上下文传递
internal/worker            后台 Worker 启动、异常联动和优雅停止
migrations/postgres        PostgreSQL 显式 SQL 迁移
migrations/mysql           MySQL 显式 SQL 迁移
migrations/clickhouse      ClickHouse 独立迁移目录
migrations/tdengine        TDengine 独立迁移目录
```

## 添加业务模块

先阅读 [AGENTS.md](AGENTS.md) 和 [架构约定](docs/architecture.md)。Note CRUD 示例采用 Handler → Repository；复杂业务采用 Handler → Service → Repository。

1. 在 `internal/<业务名>` 添加模型和具体 Repository；只有业务规则、事务编排或跨资源协调需要 Service。
2. 在 `internal/httpapi/<业务名>` 添加该模块的 Handler 和路由注册。
3. 在 `internal/bootstrap` 手工创建 Repository、按需创建 Service，并通过 `httpapi.Dependencies.RegisterAPI` 注册业务路由。
4. 关系库表变更放入对应的 `migrations/<数据库>`，不要使用 `AutoMigrate`。
5. ClickHouse/TDengine 查询集中放在业务 Adapter 的 `queries/*.sql`，Handler 和 Service 不写 SQL。

MQTT 订阅、Redis Stream Consumer 等常驻任务通过 bootstrap 中的 `workers.Add("名称", func(ctx context.Context) error { ... })` 注册。可恢复错误应在 Worker 内限次退避重试，耗尽后按明确策略记录、隔离或返回；任一 Worker 返回错误会停止 HTTP 服务并取消其他 Worker；进程退出时 Worker 必须响应 `ctx.Done()`。

## API

Swagger 文档默认关闭。用 `HTTP_SWAGGER_ENABLED=true make run` 启用，也可以在 `config.yaml` 中设置 `http.swagger_enabled: true`。按默认监听地址启动后，打开 `http://localhost:8080/swagger/index.html` 即可查看和调试接口。工具可直接读取 `/swagger/doc.json`，其中的业务路径会跟随 `HTTP_PREFIX`。

修改 Handler 的 Swaggo 注释后，运行 `make swagger` 更新 `internal/httpapi/swagger/swagger.json`，再重新构建或启动服务。生成工具版本由 `go.mod` 固定。 新业务模型放在其他目录时，把该目录加入 Makefile 中 `swag init` 的 `-d` 列表。

```text
GET    /health
GET    /ready
GET    /version
GET    /api/v1/notes?page=1&page_size=20
POST   /api/v1/notes       {"title":"hello","content":"world"}
GET    /api/v1/notes/{id}
PUT    /api/v1/notes/{id}  {"title":"hello","content":"updated"}
DELETE /api/v1/notes/{id}
```

普通成功响应的 body `code` 与真实 HTTP 状态一致，例如 HTTP 200 返回 `{"code":200,"msg":"ok","data":...}`，HTTP 201 返回 `{"code":201,"msg":"created","data":...}`；分页响应额外包含 `total`、`page`、`page_size`。错误响应同样使用真实 HTTP 状态，body 为 `{"code":状态码,"msg":"...","data":null}`。删除返回 HTTP 200。`page_size` 默认 20，最大 100。

## 检查

```sh
make test
make build
make release VERSION=1.0.0 COMMIT=abc123
go run ./cmd/migrate -command up
go run ./cmd/migrate -command down -steps 1
go run ./cmd/migrate -command version
```

`make run`、`make build`、`make release` 和 `make image` 默认从 Git 取版本和提交号，并写入 UTC 构建时间。可以用 `VERSION`、`COMMIT`、`BUILD_TIME` 显式覆盖。没有提交时版本为 `dev`，提交号为 `unknown`。`make release` 默认生成 Linux amd64 的 `dist/server` 和 `dist/server.sha256`，可用 `RELEASE_GOOS`、`RELEASE_GOARCH` 覆盖。`MIGRATE_ON_START` 控制服务启动时是否执行所选关系库迁移。

ClickHouse 运行时使用官方 Native Client；TDengine 只使用 WebSocket Driver。采集表结构依赖具体项目的数据模型，因此脚手架只提供独立迁移目录，不预置通用遥测表。

选择 MQTT 后，服务启动时连接 Broker、掉线后自动重连并用原主题、QoS 和回调恢复已成功注册的订阅。只有连接已建立且这些订阅全部获 Broker 确认，MQTT 就绪检查才通过。每次重连最多尝试恢复 3 次，仍失败的主题可通过 `Subscribe` 手动重试，也会在下次重连时再次恢复；业务模块在 `internal/bootstrap` 中通过 `integrations.MQTT.Subscribe` 注册主题。协议解析和消息处理放在业务入口包中，bootstrap 只负责注册。队列容量、满载行为、确认时机、重试和退出策略见 [架构约定](docs/architecture.md#消息处理)。内存入队不代表业务处理成功。

选择 Redis Stream 后会保留 Consumer Group 消费器。处理成功后才 ACK；普通 Handler 错误不 ACK，消息保留在当前 consumer 的 PEL 中。通过 `WithRetry(retryIdle, maxDeliveries, dlqStream)` 可以启用运行时重试：只重试 idle 时间达到 `retryIdle` 的当前 consumer pending 消息，并在投递次数达到 `maxDeliveries` 后先写入 DLQ、再 ACK 原消息。`dlqStream` 为空时默认使用 `<stream>:dlq`。对于数据格式错误、缺少必填字段等重试也不会恢复的消息，可返回 `redisstream.Reject(err)` 直接进入 DLQ。Redis 读写、Claim、ACK 或 DLQ 写入等基础设施错误仍会让 Consumer 返回错误，由 Worker 的 fail-fast 机制停止服务。该实现面向当前固定 consumer 的单机部署，不使用 `XAUTOCLAIM` 接管其他 consumer 的 pending；Handler 应按消息可能重复投递设计为幂等。

示例：

```go
consumer, err := redisstream.New(
    redisClient,
    "device-events",
    "device-workers",
    "default_consumer",
    500*time.Millisecond,
    100,
    redisstream.WithRetry(30*time.Second, 5, ""),
)
if err != nil {
    return err
}

workers.Add("device-events", func(ctx context.Context) error {
    return consumer.Run(ctx, func(ctx context.Context, message redis.XMessage) error {
        if _, ok := message.Values["data"]; !ok {
            return redisstream.Reject(errors.New("data is required"))
        }
        return handleDeviceEvent(ctx, message)
    })
})
```

## 前端

选择 `-frontend=ui-sdk` 会保留 `web/` 内的 Vue 3、TypeScript、Vite 和 UI SDK 源码。启用关系库的项目有笔记增删改查、分页和服务状态页。选择 `-database=none` 时，首页展示就绪状态和构建信息。

生成项目后，使用 Node.js 22.12+ 安装依赖。开发时分别运行 `go run ./cmd/server` 和 `npm --prefix web ci && npm --prefix web run dev`，打开 `http://localhost:5173/`。Vite 将请求代理到 `http://127.0.0.1:8080`，可用 `WEB_BACKEND_URL` 调整目标。业务路径跟随 Go 的 `HTTP_PREFIX`。

`make run`、`make build`、`make release` 和 Docker 构建会先编译并嵌入前端。生成的 Go 二进制直接从根路径提供页面。

已有静态前端的项目可以选择 `-frontend=embed`，将构建产物放到 `internal/httpapi/frontend/dist`。未知的非 API 路由会回退到 `index.html`。

## 容器运行

默认 Compose 只启动 PostgreSQL 和 Redis：

```sh
docker compose up -d
```

带应用一起构建和启动：

```sh
make compose-build
docker compose --profile app up -d --no-build
```

应用镜像使用非 root 用户运行。离线环境可先导出构建后的镜像，部署时不需要 Go 工具链。
