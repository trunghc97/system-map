FROM golang:1.25-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -mod=vendor -trimpath -ldflags="-s -w" -o /system-map .
FROM gcr.io/distroless/static:nonroot
COPY --from=build /system-map /system-map
VOLUME /data
ENTRYPOINT ["/system-map", "hub", "-config", "/etc/system-map/config.yaml"]
