FROM node:22-alpine AS frontend-build
WORKDIR /frontend
COPY frontend/package*.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.26-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/cheezygg ./cmd/cheezygg

FROM alpine:3.22
RUN adduser -D -H -u 10001 app && mkdir -p /app/frontend
USER app
COPY --from=go-build /out/cheezygg /cheezygg
COPY --from=frontend-build /frontend/dist /app/frontend
EXPOSE 8080
ENTRYPOINT ["/cheezygg"]
