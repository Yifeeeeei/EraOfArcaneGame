FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /arcane .
FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir /data && chown nobody /data
COPY --from=build /arcane /usr/local/bin/arcane
COPY --from=build /src/bot/coach/LICENSE /usr/share/licenses/ArcaneCoach-open/LICENSE
USER nobody
ENV ARCANE_CLOUD=1
ENTRYPOINT ["arcane","-adventure-dir=/data","-test-rooms=false","-duel-limit=0","-room-log-limit=0"]
