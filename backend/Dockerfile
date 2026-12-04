FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

# distroless/static já traz certificados de CA; o fuso horário vem embutido via time/tzdata
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /server /server
ENV GIN_MODE=release PORT=8080
EXPOSE 8080
ENTRYPOINT ["/server"]
