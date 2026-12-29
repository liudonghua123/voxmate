# Build stage: server + web console
FROM node:22-alpine AS web
WORKDIR /app/web
COPY web/package.json web/package-lock.json* ./
RUN npm install --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.24-alpine AS server
WORKDIR /app/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -o /voxmate ./cmd/server

FROM alpine:3.20
WORKDIR /srv
RUN apk add --no-cache ca-certificates
COPY --from=server /voxmate /srv/voxmate
COPY --from=web /app/web/dist /srv/web
ENV VOXMATE_ADDR=:8080 VOXMATE_DB=/srv/data/voxmate.db VOXMATE_DATA_DIR=/srv/data
VOLUME /srv/data
EXPOSE 8080
# The Go server serves the built console at / when web/dist exists (see
# "web static serving" note in README). For dev you can also run vite
# separately with its /api proxy.
CMD ["/srv/voxmate"]
