FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /uptime ./cmd/uptime

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /uptime /uptime
EXPOSE 8080
ENTRYPOINT [ "/uptime" ]