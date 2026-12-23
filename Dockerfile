# syntax=docker/dockerfile:1

FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS build
ARG GITDRIFT_CLIENT_ID=""
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X gitdrift/internal/auth.DefaultClientID=${GITDRIFT_CLIENT_ID}" \
    -o /out/gitdrift ./cmd/gitdrift

FROM alpine:3.22
RUN apk add --no-cache ca-certificates git \
    && adduser -D -u 1000 gitdrift \
    && mkdir -p /data /repos \
    && chown gitdrift:gitdrift /data
COPY --from=build /out/gitdrift /usr/local/bin/gitdrift
USER gitdrift
ENV GITDRIFT_ADDR=0.0.0.0:7464 \
    GITDRIFT_DATA_DIR=/data \
    GITDRIFT_SCAN_DIRS=/repos
VOLUME /data
EXPOSE 7464
ENTRYPOINT ["gitdrift"]
CMD ["serve"]
