# syntax=docker/dockerfile:1
# Один образ на оба сервиса: в нём бинарники /cat-facts и /vet-clinic, какой запустить,
# задаёт entrypoint в docker-compose.yml. Устроен так же, как ../../app/Dockerfile:
# кросс-компиляция Go и distroless-образ без shell.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/ /
USER 65532:65532
EXPOSE 8080
