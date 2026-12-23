# AGENTS.md

本文件规定项目的阅读入口、开发约束与验证流程。

## 阅读入口

先读本文件。开发或审查 Go 代码时，先读 [Go 开发规范](docs/golang.md)。再按任务选读下表对应章节。跨主题任务同时阅读相关章节，默认不通读全部文档或遍历整个仓库。涉及已有业务时，按需查阅相关需求文档、接口约定和业务规则，结合实际调用路径核实当前行为。

| 任务涉及 | 阅读章节 |
| --- | --- |
| 新增业务、调整分层或依赖 | [分层与依赖](docs/architecture.md#分层与依赖) |
| 业务类型及依赖命名 | [各层命名规范](docs/architecture.md#各层命名规范) |
| 输入、结果、数据库对象及跨层复用 | [对象与复用](docs/architecture.md#对象与复用) |
| 校验职责与调用契约 | [校验与调用契约](docs/conventions.md#校验与调用契约) |
| Context 传递、取消与超时 | [Context](docs/golang.md#context) |
| HTTP 入口 | [HTTP](docs/architecture.md#http) |
| HTTP 接口变更、请求响应结构、Swagger 注释或 Apifox 同步 | [HTTP 接口文档](docs/conventions.md#http-接口文档)、[Swagger 文档生成](README.md#swagger-文档生成) |
| MQ 入口 | [消息消费与发布](docs/architecture.md#消息消费与发布) |
| Kafka 消费与重试 | [Kafka 消费](docs/conventions.md#kafka-消费) |
| 进程内事件或直接提交异步任务 | [入口与装配](docs/architecture.md#进程内异步任务与事件)、[提交与执行约定](docs/conventions.md#进程内异步任务与事件) |
| 原子操作、事务或并发更新 | [事务职责](docs/architecture.md#事务职责) |
| 技术选型、依赖或版本 | [组件选型](docs/conventions.md#组件选型)、[版本约定](docs/conventions.md#版本约定) |
| 类型转换或集合操作 | [组件选型](docs/conventions.md#组件选型) |
| 业务错误及 HTTP 响应 | [文件放置](docs/architecture.md#错误与响应适配)、[错误处理约定](docs/conventions.md#错误处理约定) |
| 列表与分页 | [公共分页](docs/conventions.md#公共分页) |
| 外部 HTTP 调用 | [客户端放置与依赖](docs/architecture.md#外部-http-客户端)、[调用约定](docs/conventions.md#外部-http-调用) |
| 配置来源或热加载 | [配置](docs/conventions.md#配置) |
| 日志初始化、共享实例注入或独立实例清理 | [组件选型中的日志约定](docs/conventions.md#组件选型) |
| 业务错误、操作或调试日志 | [业务日志](docs/conventions.md#业务日志) |
| 组件启动、关闭或资源释放 | [生命周期](docs/conventions.md#生命周期) |
| MongoDB 建模或原子更新 | [事务职责](docs/architecture.md#事务职责)、[MongoDB 原子性](docs/conventions.md#mongodb-原子性) |
| 数据库结构变更或迁移脚本 | [数据库变更](docs/conventions.md#数据库变更) |
| 新增或调整 Redis 键 | [Redis 键](docs/conventions.md#redis-键) |
| 分布式限流 | [装配与依赖](docs/architecture.md#分布式限流)、[规则与故障处理](docs/conventions.md#分布式限流) |
| 缓存 | [缓存接入](docs/architecture.md#缓存接入)、[缓存使用规范](docs/conventions.md#缓存使用规范) |
| 定时任务与分布式锁 | 新增任务或调整 Redis Locker 装配，读 [任务入口与装配](docs/architecture.md#定时任务)。调整租约、超时或跳过行为，读 [调度约定](docs/conventions.md#定时任务) |
| 文件定位或测试放置 | [目录结构](docs/architecture.md#目录结构)、[测试放置](docs/architecture.md#测试放置) |

## 文档职责

- `AGENTS.md` — 阅读入口、硬性约束、变更与验证流程。
- `CLAUDE.md` — Claude Code 入口，仅导入 `AGENTS.md`，不承载独立规则。
- `docs/golang.md` — Go 通用开发规范。
- `docs/architecture.md` — 目录、分层依赖与事务边界。
- `docs/conventions.md` — 技术选型、项目约定与组件使用规则。
- 根 `README.md` — 面向开发者的项目概览、环境准备、配置、启动、构建、部署、验证和开发导航。不记录业务接口说明、业务流程、实现方案及示例代码的具体行为。

长期文档只记录职责范围内的规则和必要说明，不记录单次需求的方案、计划或实施过程。

## 文档维护

- 用户可在组件改动落地后发起文档影响检查，也可独立发起文档质量检查。仓库提供 `$goempty-doc-impact` 时，使用该 skill 执行检查。
- 检查默认只读。需要更新时，说明文件、章节、理由和拟改要点，按明确授权的范围执行。修改后，以当前代码核实说明，并检查任务能否从本文件定位到必要章节、选读后能否获得足够的规则。

## 实施约束

- 新增和修改代码遵循当前项目规范。参考历史实现时，保留已确认的业务行为和调用契约，不机械沿用不符合当前规范的写法。
- 业务入口调用 Service，Service 依赖 Repo 接口。完整原子操作及事务由 Repo 封装。 [分层与依赖](docs/architecture.md#分层与依赖) · [事务职责](docs/architecture.md#事务职责)
- 校验按职责与调用契约分配。保留业务约束和真实可达的异常处理，不重复检查在当前使用点仍有明确保证的条件，不为假想的调用误用添加防御分支。 [校验与调用契约](docs/conventions.md#校验与调用契约)
- 沿调用链传递已有 Context，按执行职责响应取消，不逐层例行检查 `ctx.Err()`。 [Context](docs/golang.md#context)
- 业务实体的判断和状态转换，若仅依赖自身字段和显式参数，优先封装为实体方法。适用边界见 [对象与复用](docs/architecture.md#对象与复用)。
- `internal/app` 负责装配本项目启用的入口和运行组件。应用启动前完成路由、任务和订阅的注册，由 App 统一管理启停。 [生命周期](docs/conventions.md#生命周期)
- 启用定时任务时，`internal/app` 为 Scheduler 装配基于共享 Redis 客户端的分布式锁。Scheduler 统一按任务名加锁。 [任务入口与装配](docs/architecture.md#定时任务) · [调度约定](docs/conventions.md#定时任务)
- 按目录职责放置对象和错误。跨层传递时不增加仅逐字段复制的对象。 [对象与复用](docs/architecture.md#对象与复用) · [错误与响应适配](docs/architecture.md#错误与响应适配)
- 业务组件及依赖使用职责后缀。 [各层命名规范](docs/architecture.md#各层命名规范)
- 按需创建目录和接入组件，不添加占位能力，不预设或擅自新增认证方案。
- 不手工修改 `internal/app/wire_gen.go`。Wire 声明变化后运行 `make wire`，并检查生成差异。 [构建与测试](README.md#构建与测试)

## 验证

代码变更后优先检查受影响包的编译、测试及依赖方向，再按改动范围执行测试、vet 和构建。命令、真实服务测试的环境变量与隔离要求见 [构建与测试](README.md#构建与测试)。仅修改文档时检查链接和规范一致性，无需运行业务测试。
