FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24 AS build

WORKDIR /src

ENV GOPROXY=https://goproxy.cn

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/app

FROM gcr.io/distroless/static-debian13:nonroot

WORKDIR /app

ENV APP_NAME=app \
    ENV=prod \
    PORT=8080 \
    LEVEL=info

COPY --from=build /out/app /app/app

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/app"]
