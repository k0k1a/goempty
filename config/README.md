# 应用配置

`config` 包使用 Viper 加载启动配置，返回普通 Go 结构体。`Config.MySQL` 复用 `pkg/db.Config`，`Config.Postgres` 复用 `pkg/postgres.Config`，`Config.Redis` 复用 `pkg/redis.Config`，`Config.MongoDB` 复用 `pkg/mongodb.Config`，提供连接和连接池参数。`Config.HTTP` 和 `Config.ShutdownTimeout` 使用 `mapstructure:"-"` 排除 YAML 解码，由 `main` 在加载后的启动副本中设置，随后将完整的 `config.Config` 直接传给 `app.Initialize(ctx, cfg)`。HTTP 超时和关闭超时固定设置，端口独立读取 `PORT`。

## 选择环境文件

配置文件放在项目根目录 `configs/`，通过环境变量选择 `configs/{APP_NAME}_{ENV}.yaml`：

| 环境变量 | 用途 | 未设置或为空时 |
| --- | --- | --- |
| `APP_NAME` | 服务名称 | `app` |
| `ENV` | 运行环境 | `dev` |

仓库跟踪 [应用配置模板](../configs/app_tpl.yaml)，环境副本由 Git 忽略。在各自的工作目录中复制模板并填写连接信息：

| 环境 | 首次创建配置的命令 |
| --- | --- |
| 开发 | `cp -n configs/app_tpl.yaml configs/app_dev.yaml` |
| 测试 | `cp -n configs/app_tpl.yaml configs/app_test.yaml` |
| 生产 | `cp -n configs/app_tpl.yaml configs/app_prod.yaml` |

PowerShell 可使用 `Copy-Item` 复制到所选环境的文件名，复制前先确认目标文件不存在。已有副本继续使用，模板新增字段时按需同步。

默认在项目根目录执行 `go run ./cmd/app`，读取 `configs/app_dev.yaml`。PowerShell 切换到生产环境的示例：

```powershell
$env:APP_NAME = "app"
$env:ENV = "prod"
$env:PORT = "9090"
go run ./cmd/app
```

以上选择 `configs/app_prod.yaml`。先填写该文件中的 MySQL、PostgreSQL、Redis、MongoDB 和 Kafka 配置并确保服务可用，初始化成功后监听 `:9090`。编译后可使用同样的环境变量启动 `.\app.exe`。

配置路径以进程启动时的工作目录为基准，部署时将 `configs/` 放在该目录。`APP_NAME`、`ENV` 在 `pkg/env` 包初始化时读取并保存在私有变量中，通过 `AppName()`、`Env()` 供应用配置与默认日志共用；运行时修改环境变量不会改变已读取的值，由开发与部署人员设置，直接用于拼接文件名，不额外校验名称格式。不再提供 `-config` 参数。

目标文件必须存在且可读；文件不存在、YAML 格式错误、未知字段或配置值非法时直接启动失败，不回退到其他环境。各环境文件独立维护，不合并：

```text
configs/app_dev.yaml
configs/app_test.yaml
configs/app_prod.yaml
```

## 端口与固定 HTTP 配置

入口只通过 `PORT` 决定监听端口，未设置时默认 `8080`。显式设置为空、非整数或超出 `1～65535` 时启动失败。监听地址为 `:端口`，监听所有网络接口。

HTTP 超时在 `cmd/app/main.go` 中固定设置：ReadHeaderTimeout 为 5 秒，ReadTimeout 和 WriteTimeout 为 15 秒，IdleTimeout 为 60 秒。YAML 不提供 `http` 配置，`GOEMPTY_HTTP_*` 环境变量不再生效。

## MySQL 与固定关闭超时

本地默认读取 `configs/app_dev.yaml`：

```yaml
mysql:
  dsn: "goempty:CHANGE_ME@tcp(127.0.0.1:3306)/goempty?charset=utf8mb4&parseTime=true&loc=Local&timeout=5s&readTimeout=5s&writeTimeout=5s"
  max_open_conns: 10
  max_idle_conns: 5
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
```

先准备本地 MySQL、`goempty` 数据库和账号，将 `CHANGE_ME` 替换为本地密码。程序不安装 MySQL，也不创建数据库或表。本地 YAML 可保存本地凭据，不保存线上配置；不读取 `GOEMPTY_MYSQL_DSN`。`loc=Local` 使用应用进程的本地时区，`cmd/app` 入口统一设置为 `Asia/Shanghai`；此项只影响驱动的时间处理，不修改 MySQL 服务端或会话时区。

模板中的数据库连接值是本地示例。部署到测试或生产环境前，在对应副本中填写该环境的 `mysql`、`postgres`、`redis` 和 `mongodb` 配置。

DSN 必须包含数据库名、`parseTime=true`，并设置正值 `timeout`、`readTimeout`、`writeTimeout`。初始化复用 `pkg/db.New`，context 在初始化前检查并用于启动 Ping；连接与 Ping 的网络操作仍由 DSN 超时约束，不额外设置初始化总超时。连接池要求最大连接数大于零、空闲连接数在零至最大连接数之间、连接有效期非负。

关闭超时在 `cmd/app/main.go` 中固定为 10 秒，YAML 不提供 `shutdown_timeout` 字段，也不绑定 `GOEMPTY_SHUTDOWN_TIMEOUT` 环境变量。当前仍要求选中的配置文件存在。

## PostgreSQL

模板提供以下本地示例：

```yaml
postgres:
  dsn: "postgres://goempty:CHANGE_ME@127.0.0.1:5432/goempty?sslmode=disable&connect_timeout=5"
  max_open_conns: 10
  max_idle_conns: 5
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
```

先准备本地 PostgreSQL、`goempty` 数据库和账号，将 `CHANGE_ME` 替换为本地密码；程序不安装 PostgreSQL，也不创建数据库或表。DSN 必须包含数据库名和正值 `connect_timeout`：入口的启动 Context 没有固定超时，缺少该参数时目标不可达可能长时间挂起。`connect_timeout` 只约束启动连接，运行期查询超时由调用方 Context 约束，这与 MySQL DSN 的读写超时规则不同。

初始化复用 `pkg/postgres.New`，context 在初始化前检查并用于启动 Ping；连接失败时关闭连接池并中止启动。DSN 解析或连接失败的错误不包含 DSN 内容。连接池要求与 MySQL 相同：最大连接数大于零、空闲连接数在零至最大连接数之间、连接有效期非负。

PostgreSQL 与 MySQL 相互独立，可以同时接入或只保留其一；两者均接入时启动和生命周期测试同时要求两个服务可用。未选择 PostgreSQL 的项目连同 `Config.Postgres`、`postgres` 配置段、`newPostgres` 和 App 字段一并裁剪。

## Redis

开发环境使用以下本地示例，按本机服务调整地址与认证信息：

```yaml
redis:
  addr: "127.0.0.1:6379"
  username: ""
  password: ""
  db: 0
  pool_size: 10
  min_idle_conns: 2
  dial_timeout: 5s
  read_timeout: 3s
  write_timeout: 3s
  pool_timeout: 4s
```

只支持单机 Redis；地址为 `host:port`，DB 非负，连接池大小和超时非负，显式设置 pool_size 时 min_idle_conns 不得超过它。连接池与超时零值使用 go-redis 默认值。空 username/password 用于本地无认证服务；需要认证时填写实际信息，不提交生产凭据。配置只从 YAML 读取，不绑定环境变量覆盖。

应用通过 `pkg/redis.New` 创建一个共享客户端并执行 PING；Redis 不可用时启动失败。业务消费者后续通过构造函数接收客户端。退出时先等待 HTTP 和任务关闭，再依次释放 MongoDB、Redis、PostgreSQL、MySQL 连接池，并关闭 Kafka 生产者。文件重载不会重建 Redis 客户端，修改连接配置后需重启。

## MongoDB

模板使用本机 MongoDB 地址，启动时需要能连接到环境副本指定的 MongoDB。模板示例：

```yaml
mongodb:
  uri: "mongodb://127.0.0.1:27017"
  max_pool_size: 10
  min_pool_size: 1
  max_conn_idle_time: 5m
  connect_timeout: 5s
  server_selection_timeout: 5s
  timeout: 5s
```

按需在 URI 中设置认证、TLS、副本集等参数，不提交真实生产凭据。只从 YAML 读取，不提供环境变量覆盖。正值字段覆盖 URI 对应参数，零值保留 URI 或驱动默认值；时长非负，最小连接数不能超过有效最大值。完整参数边界见 [MongoDB](../pkg/mongodb/README.md)。

应用通过 `pkg/mongodb.New` 创建共享客户端并 Ping；失败则启动失败，并由 Wire 清理此前创建的 PostgreSQL、MySQL、Redis 连接。App 在 HTTP 和任务关闭后依次释放 MongoDB、Redis、PostgreSQL、MySQL。MongoDB 清理使用独立 Context，超时取 `ShutdownTimeout`（入口为 10 秒），不继承启动 Context 的取消状态；这是 HTTP 和任务排空之后额外的清理时限，不保证整个退出过程在 10 秒内结束。初始化 Ping 受调用方 Context 及驱动超时约束，但 SRV DNS 解析及 TLS 文件读取不承诺受该 Context 限制。

MongoDB 连接配置变更需重启，不自动创建业务集合或索引；`/goempty/v1/hello`、`/goempty/v1/healthz`、`/goempty/v1/readyz` 不读写或探测 MongoDB。

## Kafka

`kafka` 段是生产者配置，运行应用前必须填写；`brokers` 为空时启动失败。`topic_mapping` 把代码中的逻辑 topic 映射为实际 topic，缺失时回退为逻辑名。

```yaml
kafka:
  brokers:
    - "127.0.0.1:9092"
  topic_mapping:
    social-forum: social-forum-dev
    hello: hello-dev
```

`kafka_consumer` 是独立的消费者配置，内容为单个 `ConsumerConfig`；为空对象时不创建消费者。生产者和消费者互不依赖，各自读取自己的 broker 与映射。连接参数和 topic 映射在构造期读取，修改后需重启；配置错误由 Kafka 在运行期报告。详见 [Kafka](../pkg/kafka/README.md)。

## 动态加载

入口启动时调用一次 `Load()`，首次加载失败时启动失败。随后通过 Viper 的 `WatchConfig()` 和 `OnConfigChange()` 监听选中的文件。Viper 尝试重新读取文件后执行回调，回调直接调用同一实例的 `v.UnmarshalExact()`；反序列化成功后整体替换内存配置，失败则记录错误并保留旧值，不重启应用。

`Load()` 和重载回调只负责读取与反序列化，不调用 MySQL/PostgreSQL/Redis/MongoDB 配置的 `Validate()`；连接参数的语义校验在启动组装依赖时执行。重载成功不代表新的连接参数有效或已应用到现有连接池。

业务通过 `config.Get()` 获取最新成功反序列化的文件配置快照，其中 HTTP 和关闭超时保持零值，不包含 `main` 对启动副本的赋值。`Load()` 的返回值只是启动时的快照，已有变量不会自动变化。每次请求或任务开始时读取一次即可。读写通过读写锁保护；以后增加 map、slice 等引用字段时，调用方不得修改快照中的内容。

Viper 重新读取失败时仍可能触发回调，此时反序列化的可能是上一次成功读取的内容，回调成功不代表本次磁盘文件读取成功。文件读取错误由 Viper 自身记录。

监听路径在启动时固定，运行期间不通过 `APP_NAME`、`ENV` 切换文件。使用 Viper 自带的进程级监听，不提供单独停止接口；文件删除后的监听行为遵循 Viper，本方案面向已有文件的修改和替换。HTTP、PORT 和关闭超时保持上述行为。

数据库连接只使用启动快照。文件重载不会重建连接池，修改 DSN 或连接池参数后必须重启应用。`app_test.yaml` 是测试环境运行配置，加载单元测试主要使用临时目录与文件。

## 异步任务池

`Config.Async` 复用 `pkg/async.Config`，三个环境文件均提供以下设置：

```yaml
async:
  concurrency: 4
  max_blocking_tasks: 1000
  timeout: 30s
```

零值采用默认 4 个 Worker、最多 1000 个阻塞提交者、30 秒执行超时；负数配置或超过 int32 的并发数会在应用初始化时被拒绝。配置热加载只更新快照，不重建任务池，修改后需重启。事件分发和直接提交任务共用此池，任务超时对整个事件生效，不限制提交等待时间。详见[任务池](../pkg/async/README.md)。
