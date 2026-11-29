# 外部 HTTP 客户端示例

此包使用 `github.com/go-resty/resty/v2` 演示主动调用独立上游，与本应用的 HelloRepo 无关；配置已接入应用 Config，未接入 Wire 或默认启动链，不需要真实外部服务。

在 `configs/{APP_NAME}_{ENV}.yaml` 中按业务名配置 BaseURL 和超时，不填写具体接口 path；配置类型定义在本包 `config.go`，由应用 Config 引用：

```yaml
hello:
  baseurl: "https://example.com/api"
  timeout: 5s
```

应用加载配置后，使用启动配置创建客户端：

```go
client, err := hello.New(cfg.Hello)
if err != nil {
    return err
}
result, err := client.Hello(ctx)
```

实际集成时通过 Wire 创建一次客户端并以 `hello.Repository` 接口注入消费者。使用已有请求或任务 Context，不在 Service 内创建根 Context。配置热加载不重建客户端，BaseURL 和超时修改后需重启。

`Hello` 方法在代码中定义 `/hello` path，与 BaseURL 拼接后向 `/api/hello` 发起 GET，预期返回 `{"message":"hello"}`，不含公共响应外壳；不能直接用本应用的 `/goempty/v1/hello` 代替这个上游。接口参数和响应类型统一放在同包 `model.go`；当前 GET 没有请求参数，只定义上游专用的 `HelloResponse`，不复用本应用的业务响应。实际项目按上游协议调整路径和结构。

构造时直接使用配置中的 BaseURL，不校验其格式。Timeout 默认 5 秒，负值非法。复用 Resty 客户端及其连接池；每次请求传递 Context，`Accept` 等接口相关请求头在具体接口方法中设置，不作为客户端全局默认值。由 Resty 读取并关闭响应体，将响应大小限制为 1 MiB，方法内检查 2xx 状态、解析 JSON 和校验必要字段。上游错误响应体不进入错误消息，不配置自动重试。

此示例不增加通用 HTTP 框架。鉴权、业务状态码、重试和专用连接池按实际协议增加；凭据不要放入 URL、日志或公开错误。测试使用本地 httptest 服务覆盖路径拼接、成功、异常响应、超时与取消。
