# ---- Build stage ----
FROM golang:1.26.11-alpine AS build
WORKDIR /src

# Dependencies first: this layer is cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

# Then the source, and a static binary.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/taskmanager ./Delivery

# ---- Final stage ----
FROM alpine:3.22
# Non-root user: if the app is compromised it has no root privileges.
RUN addgroup -S app && adduser -S -G app app
COPY --from=build /out/taskmanager /usr/local/bin/taskmanager
USER app
EXPOSE 8080
# Exec form: the Go process is PID 1 and receives SIGTERM directly.
ENTRYPOINT ["taskmanager"]