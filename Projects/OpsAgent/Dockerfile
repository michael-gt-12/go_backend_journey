# ---- Build stage ----
FROM golang:1.26-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/opsagent ./Delivery

# ---- Final stage ----
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S app && adduser -S -G app app
WORKDIR /app

COPY --from=build /out/opsagent /usr/local/bin/opsagent
COPY --from=build /src/migrations ./migrations
COPY --from=build /src/prompts ./prompts

USER app
EXPOSE 8080
ENTRYPOINT ["opsagent"]
