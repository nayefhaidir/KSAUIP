FROM golang:1.24-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
COPY backend/vendor ./vendor
COPY backend/main.go ./
RUN CGO_ENABLED=0 go build -mod=vendor -trimpath -ldflags="-s -w" -o /api .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
WORKDIR /app
RUN mkdir -p /data && chown nobody:nobody /data
COPY --from=build /api /api
COPY source-data.json /app/source-data.json
ENV SEED_FILE=/app/source-data.json API_ADDR=:8080
EXPOSE 8080
USER nobody:nobody
ENTRYPOINT ["/api"]
