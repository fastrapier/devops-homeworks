# syntax=docker/dockerfile:1

# Сборка идёт на платформе сборщика ($BUILDPLATFORM), а Go кросс-компилирует
# бинарь под целевую ($TARGETOS/$TARGETARCH) — так arm64 и amd64 собираются быстро, без эмуляции.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
# Кэш модулей и сборки переживает пересборки: правка .go-файла не перекачивает
# и не перекомпилирует все зависимости заново.
RUN --mount=type=cache,target=/go/pkg/mod go mod download
# Что попадает в контекст сборки, решает .dockerignore (только go.mod, go.sum и *.go без тестов).
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/cats-api .

# Итоговый образ: только статический бинарь, без shell и пакетного менеджера,
# процесс работает от непривилегированного пользователя nonroot (uid 65532).
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/cats-api /cats-api
# Числовой uid, а не имя: так k8s может проверить runAsNonRoot без явного runAsUser.
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/cats-api"]
