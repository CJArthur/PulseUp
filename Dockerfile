FROM node:24-alpine AS ui
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY vite.config.js ./
COPY frontend/ frontend/
RUN VITE_DEMO=false npm run build

FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY backend/ backend/
COPY --from=ui /src/backend/internal/server/web/dist/ backend/internal/server/web/dist/
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /pulseup ./backend/cmd

FROM alpine:3.23
WORKDIR /app
COPY --from=builder /pulseup /app/pulseup
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/app/pulseup"]
