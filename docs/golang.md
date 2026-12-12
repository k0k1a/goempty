# Go 开发规范

## 命名

- 方法接收者（receiver）使用简短且有辨识度的名称，同一类型保持一致。

## Context

- 通过参数显式传递 Context，通常将 `ctx context.Context` 作为第一个参数。
- 沿调用链传递已有 Context，按需派生子 Context，优先使用支持 Context 的下游接口。
- 按执行职责和调用契约响应取消，不在各层入口或调用前后例行检查 `ctx.Err()`。
- 创建可取消的 Context 时，负责在相关工作结束后调用 `cancel` 释放资源。
- Context Value 仅用于传递请求范围内的元数据，不用于传递业务参数或可选参数。
