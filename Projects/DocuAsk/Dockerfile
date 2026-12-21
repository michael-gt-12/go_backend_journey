# ---- Build stage ----
FROM golang:1.26-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/docuask ./Delivery

# ---- Final stage ----
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S app && adduser -S -G app app
WORKDIR /app

COPY --from=build /out/docuask /usr/local/bin/docuask
COPY --from=build /src/migrations ./migrations
COPY --from=build /src/prompts ./prompts
COPY --from=build /src/web ./web

RUN mkdir -p /app/uploads && chown -R app:app /app/uploads

USER app
EXPOSE 8080
ENTRYPOINT ["docuask"]
