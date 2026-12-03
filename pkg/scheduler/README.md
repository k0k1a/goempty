# 定时任务

基于 `github.com/robfig/cron/v3` 的进程内调度器，负责注册、启动和停止定时任务。各进程独立触发，执行前通过共享锁协调。模板应用使用 Redis 锁。

```go
// locker 由调用方装配，实现 scheduler.Locker。
s, err := scheduler.New(scheduler.Config{
    Locker:  locker,
    LockTTL: 15 * time.Second,
})
if err != nil {
    return err
}
// cleanupJob implements scheduler.Task.
if err := s.Register(cleanupJob); err != nil {
    return err
}
if err := s.Start(ctx); err != nil {
    return err
}
// 应用关闭时，使用独立于运行 context 的关闭超时。
<-ctx.Done()
stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
defer cancel()
return s.Stop(stopCtx)
```

## 构造与注册

- `New` 要求传入 `Locker` 和至少 1 毫秒的 `LockTTL`。`Timezone` 留空时使用构造时的 `time.Local`，也可显式指定，例如 `"UTC"`。模板入口将本地时区设为 `Asia/Shanghai`，二进制内置时区数据。`New` 不启动 goroutine。
- `Register` 仅在启动前可用。任务必须实现 `scheduler.Task`。任务名称非空、无首尾空白且唯一，超时不可为负数。非法表达式注册失败，不占用任务名。
- 使用标准五字段表达式：`分 时 日 月 周`，例如 `0 2 * * *`；也支持 `@daily`、`@every 10m`，不接受六字段秒级表达式。`@every` 最小调度精度为秒，首次执行等待下一触发点，启动时不立即执行。
## 抢锁与执行

1. 同一进程内，同一任务仍在运行时跳过本次触发。名字不同的任务可并行。
2. Scheduler 在抢锁前生成 UUID v4，将其作为 `trace_id` 写入 Context。ID 生成失败时记录任务名和错误并跳过。
3. Scheduler 使用由 `Start` 派生的运行 Context，按任务名尝试获取锁。锁被持有时直接跳过，抢锁出错时记录错误并跳过。跳过的触发不排队、不补跑。
4. 取得锁后，`Timeout()` 为正值时才给 `Run` 增加执行期限。为零时沿用父 Context 的截止时间和取消信号。`Run` 必须向下传递 Context 并响应取消。超时不会强制结束 goroutine。

租约取 `max(LockTTL, task.Timeout())`。Redis 锁在 TTL 到期时释放，任务提前返回也保留锁至到期。任务须在到期前停止访问受保护资源。

`pkg/log` 为使用运行 Context 的日志附加 `trace_id`。Scheduler 记录任务执行、抢锁失败和跳过事件时附加 `task_name`。执行日志包含成功耗时、执行错误或 panic 堆栈。调度器恢复 panic 后继续调度，任务自行启动的 goroutine 不在恢复和等待范围内。

## 启停

- 重复 Start 不重复启动；必须调用 Stop 完成调度器清理，单独取消运行 context 不替代 Stop。Stop 可以在启动前调用；停止后不能重启或注册。
- Stop 先停止调度、取消运行 context，再等待已有任务退出。关闭 context 只限制等待时间；超时返回可通过 `errors.Is` 识别的 context 错误，再次 Stop 可继续等待。停止超时后任务可能仍在运行，应避免任务忽略取消后继续访问已释放的依赖。

App 在 `internal/app/jobs.go` 中构造并注册业务任务。业务任务在 `internal/job` 实现 `Name()`、`Spec()`、`Timeout()` 和 `Run(ctx)`。新增依赖时更新 Wire 声明并运行 `make wire`。
