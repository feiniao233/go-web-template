# 开发约定

修改业务前阅读 `docs/architecture.md`，检查同类模块及当前启用的组件。不要重新引入已裁剪的依赖。

- 简单 CRUD 可以 Handler → Repository，不要创建只有转发方法的 Service。
- 有业务规则、事务协调或跨资源流程时采用 Handler → Service → Repository。HTTP 负责绑定、格式校验、状态码；可复用的业务规则放 Service。
- GORM、SQL 和数据库驱动操作放 Repository 或业务持久化 Adapter。Service 不访问 `repository.db`，不接收或返回原始数据库连接；事务由持久化层封装，不把事务句柄泄漏给 Handler。
- `internal/platform` 只封装基础设施，不依赖业务、HTTP 或组装层。bootstrap 只负责创建依赖、注册路由/订阅/Worker、启动和关闭，不写业务查询或消息处理。
- 批量查询必须限定范围、分页并评估查询次数；禁止在列表循环中逐项补查形成 N+1。数据库变更使用显式迁移。
- 后台任务继承启动时的 context，响应取消。可恢复错误在任务内按有上限的重试策略处理；返回错误会停止整个服务。
- 消息入口必须明确有界队列、满载处理、幂等、确认时机、失败处理和退出策略；内存入队不等于持久化成功。具体约束见架构文档。
- Service 不导入 Gin、`net/http` 或 HTTP 入口包；只传递标准 `context.Context` 和业务值。业务包不反向依赖 `bootstrap`、`httpapi`、`storage`、`integration`，依赖由构造函数注入。
- 生产代码禁止 `AutoMigrate` 和 `context.TODO()`。`context.Background()` 只用于有明确理由的根 context 或独立清理流程，前一行必须写 `//arch:allow-background <具体原因>`；清理流程还必须设置超时，不得给普通后台任务添加例外绕过取消。
- 保留架构检查。修改 Go 后执行 `go test ./...`、`go vet ./...`；修改构建入口时同时执行 `go build ./cmd/server`。只修改文档时检查内容与差异。
- 架构检查是有限的静态规则，不能替代审查；不要通过改名、别名或增加透传方法绕过检查。新增合法基础设施边界时同步修改规则、测试和文档。

Git 提交使用 `<类型>(<范围>): <中文动词开头的描述>`，标题不超过 50 个字且不加句号；类型限 feat、fix、docs、style、refactor、perf、test、chore。仅在用户要求时提交。
